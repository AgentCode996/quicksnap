package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// Only synthetic images and a hidden test-owned window. No desktop/window
// capture, keyboard hooks, user files, actual scrolling or private pixels.
func TestScrollControllerSyntheticRendering(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if scrollHandle != 0 || busy {
		t.Fatal("scroll controller test requires idle process")
	}
	instance = call(k, "GetModuleHandleW", 0)
	name, _ := syscall.UTF16PtrFromString("QuickSnap.ScrollSynthetic")
	cl := wc{Size: uint32(unsafe.Sizeof(wc{})), Proc: scrollProc, Instance: instance, Cursor: call(u, "LoadCursorW", 0, 32512), Class: name}
	if call(u, "RegisterClassExW", ptr(&cl)) == 0 {
		t.Fatal("cannot register synthetic controller")
	}
	defer call(u, "UnregisterClassW", ptr(name), instance)
	scrollHandle = window("QuickSnap.ScrollSynthetic", "Synthetic Scroll Fixture", 0x00CA0000, 0, 100, 100, 640, 580)
	if scrollHandle == 0 {
		t.Fatal("cannot create synthetic controller")
	}
	hfont = call(g, "CreateFontW", i(-18), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, w("Microsoft YaHei UI"))
	defer func() {
		scrollClear()
		if hfont != 0 {
			call(g, "DeleteObject", hfont)
			hfont = 0
		}
	}()
	busy = true
	full := scrollRows(320, 350)
	scrollSource = scrollCapture(full, 0, 210)
	scrollROI = image.Rect(12, 10, 305, 200)
	scrollStatus = "合成示例 · 拖动只框选内容。"
	area := client(scrollHandle)
	surface, e := newSurface(0, area.Dx(), area.Dy())
	if e != nil {
		t.Fatal(e)
	}
	defer surface.close()
	scrollDraw(surface.dc)
	if scrollPreview.Empty() {
		t.Fatal("preview missing")
	}
	result, e := surface.rgba()
	if e != nil || uniformImage(result) {
		t.Fatalf("preview failed: %v", e)
	}
	opt := os.Getenv("QUICKSNAP_SCROLL_FIXTURE_DIR")
	if opt != "" {
		if !filepath.IsAbs(opt) || filepath.Clean(opt) == filepath.VolumeName(opt)+string(filepath.Separator) {
			t.Fatal("must provide dedicated absolute fixture directory")
		}
		info, e := os.Lstat(opt)
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			t.Fatal("fixture directory invalid")
		}
		entries, e := os.ReadDir(opt)
		if e != nil || len(entries) != 0 {
			t.Fatal("fixture directory must already exist and be empty")
		}
		save := func(name string, im image.Image) {
			f, e := os.OpenFile(filepath.Join(opt, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if e != nil {
				t.Fatal(e)
			}
			e = png.Encode(f, im)
			ce := f.Close()
			if e != nil || ce != nil {
				t.Fatal(e, ce)
			}
		}
		save("scroll-roi-synthetic-client.png", result)
	}
	activeScroll, e = scrollStart(scrollSource, scrollROI, scrollDefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	scrollSource = nil
	if _, e = activeScroll.scrollAppend(scrollCapture(full, 70, 210)); e != nil {
		t.Fatal(e)
	}
	scrollStatus = "合成示例 · 已追加，可完成并编辑。"
	scrollDraw(surface.dc)
	result, e = surface.rgba()
	if e != nil || uniformImage(result) {
		t.Fatal("composite preview failed", e)
	}
	if activeScroll.scrollFrames() != 2 || activeScroll.scrollHeight() != 260 {
		t.Fatal("unexpected assembled state")
	}
	if opt != "" {
		f, e := os.OpenFile(filepath.Join(opt, "scroll-composite-synthetic-client.png"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			t.Fatal(e)
		}
		e = png.Encode(f, result)
		ce := f.Close()
		if e != nil || ce != nil {
			t.Fatal(e, ce)
		}
	}
	scrollClear()
	if scrollHandle != 0 || activeScroll != nil || scrollSource != nil || busy || scrollKeyRegistered {
		t.Fatal("scroll retained session state")
	}
}
