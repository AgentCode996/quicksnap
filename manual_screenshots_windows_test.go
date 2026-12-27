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

// Opt-in fixture; does not run in ordinary CI. Only windows built by this
// process are captured, never a screen region, external window or user config.
func TestManualScreenshots(t *testing.T) {
	dir := os.Getenv("QUICKSNAP_MANUAL_SCREENSHOT_DIR")
	if dir == "" {
		t.Skip("manual screenshot fixture is opt-in")
	}
	if !filepath.IsAbs(dir) || filepath.Clean(dir) == filepath.VolumeName(dir)+string(filepath.Separator) {
		t.Fatal("manual screenshot output must be a designated absolute non-root directory")
	}
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 0 {
		t.Fatal("manual screenshot directory must already exist and be empty")
	}
	if info, e := os.Lstat(dir); e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("output must be a regular directory")
	}
	tasks := make(chan func())
	ready := make(chan bool, 1)
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)
		instance = call(k, "GetModuleHandleW", 0)
		if u.NewProc("SetThreadDpiAwarenessContext").Find() == nil {
			call(u, "SetThreadDpiAwarenessContext", ^uintptr(3))
		}
		for _, name := range []string{mainClass, editClass} {
			register(name)
		}
		hfont = call(g, "CreateFontW", i(-18), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, w("Microsoft YaHei UI"))
		titleFont = call(g, "CreateFontW", i(-30), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 5, 0, w("Microsoft YaHei UI"))
		// In-memory defaults only. No config file, startup entry, hotkey,
		// mutex, tray icon, user account, or update source is accessed.
		cfg = defaults()
		dark = false
		recordingPrefs = defaultRecordingPreferences()
		hwnd = window(mainClass, "QuickSnap 轻截 · 使用手册演示", 0x00CA0000, 0, 100, 35, 500, 665)
		ready <- hwnd != 0
		if hwnd == 0 {
			return
		}
		defer func() {
			closeRecordingSettings()
			if editor != 0 {
				closeEditor()
			}
			h := hwnd
			hwnd = 0
			call(u, "DestroyWindow", h)
			if hfont != 0 {
				call(g, "DeleteObject", hfont)
			}
			if titleFont != 0 {
				call(g, "DeleteObject", titleFont)
			}
		}()
		call(u, "ShowWindow", hwnd, 5)
		for {
			select {
			case task, ok := <-tasks:
				if !ok {
					return
				}
				task()
			default:
				var m message
				for call(u, "PeekMessageW", ptr(&m), 0, 0, 0, 1) != 0 {
					if m.Message == 0x0012 {
						return
					}
					call(u, "TranslateMessage", ptr(&m))
					call(u, "DispatchMessageW", ptr(&m))
				}
				time.Sleep(time.Millisecond)
			}
		}
	}()
	defer func() {
		close(tasks)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("fixture did not close")
		}
	}()
	if !<-ready {
		t.Fatal("could not create actual main window")
	}
	execUI := func(fn func()) { d := make(chan struct{}); tasks <- func() { fn(); close(d) }; <-d }
	saveWindow := func(h uintptr, file string) {
		t.Helper()
		if h == 0 {
			t.Fatalf("no window for %s", file)
		}
		execUI(func() {
			call(u, "RedrawWindow", h, 0, 0, 0x181) // include child controls
			call(syscall.NewLazyDLL("dwmapi.dll"), "DwmFlush")
		})
		target, e := getCaptureWindowTarget(h)
		if e != nil {
			t.Fatal(e)
		}
		im, e := captureWindowWithTimeout(target, true, 3*time.Second)
		if e != nil {
			t.Fatalf("%s: actual window capture unavailable: %v", file, e)
		}
		f, e := os.OpenFile(filepath.Join(dir, file), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal(e)
		}
		e = png.Encode(f, im)
		ce := f.Close()
		if e != nil || ce != nil {
			t.Fatalf("write PNG: %v %v", e, ce)
		}
	}
	saveWindow(hwnd, "01-main-light.png")
	execUI(func() { dark = true; invalidate(hwnd) })
	saveWindow(hwnd, "02-main-dark.png")
	execUI(func() { dark = false; openRecordingSettings() })
	saveWindow(recordingSettingsHandle, "03-recording-settings.png")
	execUI(func() {
		closeRecordingSettings()
		// Synthetic test card only. Actual editor, toolbar and OCR painting
		// consume the same pixel/annotation/word data structures as a real shot.
		s, e := newSurface(0, 720, 360)
		if e != nil {
			return
		}
		defer s.close()
		fill(s.dc, image.Rect(0, 0, 720, 360), rgb(241, 247, 255))
		fill(s.dc, image.Rect(24, 24, 696, 116), rgb(30, 80, 145))
		txt(s.dc, image.Rect(42, 34, 670, 100), "QuickSnap · 合成测试卡", rgb(255, 255, 255), titleFont, 0x24)
		txt(s.dc, image.Rect(50, 135, 690, 185), "示例文字  12.345 mm", rgb(29, 40, 58), titleFont, 0x24)
		fill(s.dc, image.Rect(48, 215, 245, 312), rgb(80, 140, 215))
		fill(s.dc, image.Rect(260, 215, 457, 312), rgb(90, 180, 130))
		fill(s.dc, image.Rect(472, 215, 669, 312), rgb(220, 160, 90))
		base, _ = s.rgba()
		if base == nil {
			return
		}
		physicalSelection = image.Rect(0, 0, 720, 360)
		editorWindowTarget = nil
		marks = []Mark{{Kind: "rect", Points: []image.Point{image.Pt(42, 209), image.Pt(251, 318)}, Color: color.RGBA{255, 50, 67, 255}, Width: 4}}
		openEditor()
	})
	saveWindow(editor, "04-editor-markup.png")
	execUI(func() {
		ocrMode = true
		ocrFingerprint = markFingerprint(marks)
		ocrWords = []ocrWord{{Box: image.Rect(50, 142, 174, 179), Line: [4]int{1, 1, 1, 1}, Text: "示例文字"}, {Box: image.Rect(190, 142, 300, 179), Line: [4]int{1, 1, 1, 1}, Text: "12.345"}, {Box: image.Rect(312, 142, 368, 179), Line: [4]int{1, 1, 1, 1}, Text: "mm"}}
		ocrAnchor, ocrEnd = 0, 1
		ocrHint = "合成示例 · 选择文字后 Ctrl+C 复制"
		invalidate(editor)
	})
	saveWindow(editor, "05-editor-ocr.png")
	execUI(func() {
		leaveOCRMode()
		marks = []Mark{
			{Kind: "rect", Points: []image.Point{image.Pt(42, 209), image.Pt(251, 318)}, Color: color.RGBA{255, 50, 67, 255}, Width: 4},
			{Kind: "redact", Points: []image.Point{image.Pt(42, 134), image.Pt(185, 187)}, Color: color.RGBA{0, 0, 0, 255}, Width: 4},
			{Kind: "mosaic", Points: []image.Point{image.Pt(190, 134), image.Pt(375, 187)}, Color: color.RGBA{255, 255, 255, 255}, Width: 4},
			{Kind: "text", Points: []image.Point{image.Pt(388, 135)}, Color: color.RGBA{255, 210, 40, 255}, Width: 4, Text: "合成注释"},
			{Kind: "number", Points: []image.Point{image.Pt(90, 250)}, Color: color.RGBA{255, 50, 67, 255}, Width: 4, Text: "1"},
			{Kind: "number", Points: []image.Point{image.Pt(300, 250)}, Color: color.RGBA{41, 139, 245, 255}, Width: 4, Text: "2"},
		}
		invalidateOCRForMarkChange()
		markKind = "redact"
		invalidate(editor)
	})
	saveWindow(editor, "06-editor-privacy-annotation.png")
}
