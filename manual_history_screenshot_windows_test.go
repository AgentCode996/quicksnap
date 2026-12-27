package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

func TestManualHistoryScreenshot(t *testing.T) {
	out := os.Getenv("QUICKSNAP_HISTORY_FIXTURE_DIR")
	if out == "" {
		t.Skip("manual history screenshot fixture is opt-in")
	}
	if !filepath.IsAbs(out) || filepath.Clean(out) == filepath.VolumeName(out)+string(filepath.Separator) {
		t.Fatal("expected designated non-root absolute screenshot output")
	}
	if e := safeHistoryDir(out); e != nil {
		t.Fatal(e)
	}
	entries, e := os.ReadDir(out)
	if e != nil || len(entries) != 0 {
		t.Fatal("screenshot output must exist and be empty")
	}
	// This fixture has its own test-owned store. No app config, real
	// LocalAppData, account, clipboard, hotkey, tray, or recording is touched.
	store := historyStore{t.TempDir()}
	if e = store.setEnabled(true); e != nil {
		t.Fatal(e)
	}
	for j := 0; j < 3; j++ {
		src := image.NewRGBA(image.Rect(0, 0, 480, 240))
		for y := 0; y < 240; y++ {
			for x := 0; x < 480; x++ {
				src.SetRGBA(x, y, color.RGBA{uint8(31 + j*40), uint8(x % 255), uint8(y % 255), 255})
			}
		}
		im := canonicalImage(src, []Mark{{Kind: "redact", Points: []image.Point{image.Pt(10, 10), image.Pt(150, 100)}}})
		if saved, e := store.appendImage(im, time.Now().Add(-time.Duration(j)*time.Minute)); e != nil || !saved {
			t.Fatalf("synthetic history sample: %v %v", saved, e)
		}
	}
	ready := make(chan uintptr, 1)
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)
		instance = call(k, "GetModuleHandleW", 0)
		if u.NewProc("SetThreadDpiAwarenessContext").Find() == nil {
			call(u, "SetThreadDpiAwarenessContext", ^uintptr(3))
		}
		hfont = call(g, "CreateFontW", i(-18), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, w("Microsoft YaHei UI"))
		defer func() {
			if hfont != 0 {
				call(g, "DeleteObject", hfont)
			}
		}()
		openHistoryDialogForStore(store, "隔离合成测试目录（不显示真实路径）")
		h := historyDialogHandle
		if h != 0 {
			call(u, "SendMessageW", historyList, 0x0186, 0, 0) // select first synthetic row
			call(u, "RedrawWindow", h, 0, 0, 0x181)
			call(syscall.NewLazyDLL("dwmapi.dll"), "DwmFlush")
		}
		ready <- h
		if h == 0 {
			return
		}
		var m message
		for call(u, "IsWindow", h) != 0 && int32(call(u, "GetMessageW", ptr(&m), 0, 0, 0)) > 0 {
			call(u, "TranslateMessage", ptr(&m))
			call(u, "DispatchMessageW", ptr(&m))
		}
	}()
	var h uintptr
	select {
	case h = <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("history window failed to initialize")
	}
	if h == 0 {
		t.Fatal("actual history window not created")
	}
	defer func() {
		call(u, "PostMessageW", h, 0x0010, 0, 0)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("history fixture did not close")
		}
	}()
	target, e := getCaptureWindowTarget(h)
	if e != nil {
		t.Fatal(e)
	}
	im, e := captureWindowWithTimeout(target, true, 3*time.Second)
	if e != nil {
		t.Fatalf("actual history window capture not available: %v", e)
	}
	file, e := os.OpenFile(filepath.Join(out, "08-history.png"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	e = png.Encode(file, im)
	ce := file.Close()
	if e != nil || ce != nil {
		t.Fatalf("write PNG: %v %v", e, ce)
	}
}
