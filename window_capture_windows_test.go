package main

import (
	"image"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func paintSyntheticWindow(h, dc uintptr) {
	r := client(h)
	fill(dc, r, rgb(40, 130, 50))
	fill(dc, image.Rect(0, 0, r.Dx()/2, r.Dy()), rgb(210, 30, 80))
}

var syntheticWindowProc = syscall.NewCallback(func(h uintptr, m uint32, wp, lp uintptr) uintptr {
	switch m {
	case 0x0317, 0x0318: // WM_PRINT, WM_PRINTCLIENT
		paintSyntheticWindow(h, wp)
		return 0
	case 0x000F: // real WM_PAINT: render the visible backing window, not just WM_PRINT
		var ps paint
		dc := call(u, "BeginPaint", h, ptr(&ps))
		paintSyntheticWindow(h, dc)
		call(u, "EndPaint", h, ptr(&ps))
		return 0
	case 0x0005: // resized backing surface must be painted again
		call(u, "InvalidateRect", h, 0, 0)
		return 0
	case 0x0014:
		return 1
	case 0x0010:
		call(u, "DestroyWindow", h)
		return 0
	case 0x0002:
		call(u, "PostQuitMessage", 0)
		return 0
	}
	return call(u, "DefWindowProcW", h, uintptr(m), wp, lp)
})

func TestNativeWindowCaptureSynthetic(t *testing.T) {
	// An isolated synthetic application window. Never enumerate or capture
	// any actual desktop/user window in CI.
	ready := make(chan uintptr, 1)
	completed := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(completed)
		className, _ := syscall.UTF16PtrFromString("QuickSnap.SyntheticWindowCapture.Test")
		mod := call(k, "GetModuleHandleW", 0)
		cls := wc{Size: uint32(unsafe.Sizeof(wc{})), Proc: syntheticWindowProc, Instance: mod, Class: className}
		if call(u, "RegisterClassExW", ptr(&cls)) == 0 {
			ready <- 0
			return
		}
		h := call(u, "CreateWindowExW", 0, w("QuickSnap.SyntheticWindowCapture.Test"), w("Synthetic capture regression"), 0x80000000, 10, 10, 80, 50, 0, 0, mod, 0)
		if h == 0 {
			ready <- 0
			return
		}
		call(u, "ShowWindow", h, 4)
		call(u, "RedrawWindow", h, 0, 0, 0x101)
		call(syscall.NewLazyDLL("dwmapi.dll"), "DwmFlush")
		ready <- h
		var m message
		for int32(call(u, "GetMessageW", ptr(&m), 0, 0, 0)) > 0 {
			call(u, "TranslateMessage", ptr(&m))
			call(u, "DispatchMessageW", ptr(&m))
		}
	}()
	h := <-ready
	if h == 0 {
		t.Skip("Windows runner does not offer an interactive window station")
	}
	defer func() {
		call(u, "PostMessageW", h, 0x0010, 0, 0)
		select {
		case <-completed:
		case <-time.After(2 * time.Second):
		}
	}()
	target, e := getCaptureWindowTarget(h)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = windowTargetBounds(target); e == nil {
		t.Fatal("own app should not be listed for capture")
	}
	if _, e = targetBounds(target, true); e != nil {
		t.Skipf("synthetic window not capturable on runner: %v", e)
	}
	im, e := captureWindowWithTimeout(target, true, 2*time.Second)
	if e != nil {
		t.Fatalf("PrintWindow synthetic capture: %v", e)
	}
	if im.Bounds().Size() != image.Pt(80, 50) {
		t.Fatalf("wrong size %v", im.Bounds())
	}
	if c := im.RGBAAt(10, 10); c.R != 210 || c.G != 30 || c.B != 80 {
		t.Fatalf("wrong left sample: %v", c)
	}
	if c := im.RGBAAt(65, 10); c.R != 40 || c.G != 130 || c.B != 50 {
		t.Fatalf("wrong right sample: %v", c)
	}

	// Move and resize the synthetic window on its own desktop. Capture the
	// exact same HWND, then verify new dimensions and unchanged paint pattern.
	if call(u, "SetWindowPos", h, 0, 32, 24, 100, 60, 0x0014) == 0 {
		t.Fatal("cannot move/resize synthetic window")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		r, e := targetBounds(target, true)
		if e == nil && r == image.Rect(32, 24, 132, 84) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("window resize did not take effect: %v %v", r, e)
		}
		time.Sleep(10 * time.Millisecond)
	}
	call(u, "RedrawWindow", h, 0, 0, 0x101)
	call(syscall.NewLazyDLL("dwmapi.dll"), "DwmFlush")
	resized, e := captureWindowWithTimeout(target, true, 2*time.Second)
	if e != nil {
		t.Fatalf("capture resized window: %v", e)
	}
	if resized.Bounds().Size() != image.Pt(100, 60) {
		t.Fatalf("resize capture dimensions: %v", resized.Bounds())
	}
	if c := resized.RGBAAt(80, 10); c.R != 40 || c.G != 130 || c.B != 50 {
		t.Fatalf("resize capture wrong sample: %v", c)
	}

	// Explicitly use synthetic ownership to exercise protected-target rejection
	// if Windows supports setting the display affinity on this test desktop.
	if call(u, "SetWindowDisplayAffinity", h, 1) != 0 {
		if _, e = targetBounds(target, true); e == nil {
			t.Fatal("capture protection was ignored")
		}
		call(u, "SetWindowDisplayAffinity", h, 0)
	}
	call(u, "ShowWindow", h, 6)
	if _, e = targetBounds(target, true); e == nil {
		t.Fatal("minimized target should be rejected")
	}
	call(u, "PostMessageW", h, 0x0010, 0, 0)
	select {
	case <-completed:
	case <-time.After(2 * time.Second):
		t.Fatal("synthetic window did not close")
	}
	if _, e = targetBounds(target, true); e == nil {
		t.Fatal("closed target should be rejected")
	}
}
