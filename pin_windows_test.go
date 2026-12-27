package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func pinTestFinal() *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, 360, 220))
	for y := 0; y < 220; y++ {
		for x := 0; x < 360; x++ {
			im.SetRGBA(x, y, color.RGBA{uint8(40 + x/2), 145, 190, 255})
		}
	}
	return canonicalImage(im, []Mark{
		{Kind: "redact", Points: []image.Point{image.Pt(30, 28), image.Pt(180, 92)}, Color: color.RGBA{0, 0, 0, 255}, Width: 4},
		{Kind: "mosaic", Points: []image.Point{image.Pt(195, 28), image.Pt(330, 92)}, Color: color.RGBA{255, 255, 255, 255}, Width: 4},
		{Kind: "text", Points: []image.Point{image.Pt(35, 125)}, Color: color.RGBA{255, 210, 40, 255}, Width: 4, Text: "合成贴图"},
		{Kind: "number", Points: []image.Point{image.Pt(290, 155)}, Color: color.RGBA{255, 50, 67, 255}, Width: 4, Text: "1"},
	})
}
func TestPinWindowsSyntheticSurface(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	instance = call(k, "GetModuleHandleW", 0)
	final := pinTestFinal()
	surf, e := surfaceImage(0, preparePinImage(final, image.Rect(0, 0, 1000, 700)))
	if e != nil {
		t.Fatal(e)
	}
	defer surf.close()
	im, e := surf.rgba()
	if e != nil {
		t.Fatal(e)
	}
	if im.RGBAAt(50, 50) != final.RGBAAt(50, 50) {
		t.Fatal("pin surface changed protected canonical pixel")
	}
}
func TestManualPinScreenshot(t *testing.T) {
	dir := os.Getenv("QUICKSNAP_PIN_SCREENSHOT_DIR")
	if dir == "" {
		t.Skip("opt-in own-window pin fixture")
	}
	if !filepath.IsAbs(dir) || filepath.Clean(dir) == filepath.VolumeName(dir)+string(filepath.Separator) {
		t.Fatal("must designate an absolute non-root output directory")
	}
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 0 {
		t.Fatal("directory must already exist and be empty")
	}
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("regular directory required")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	instance = call(k, "GetModuleHandleW", 0)
	final := pinTestFinal()
	h, e := openPinWindow(final, selectedWorkArea(image.Rect(0, 0, 360, 220)))
	if e != nil {
		t.Fatal(e)
	}
	defer closeAllPins()
	if call(u, "GetWindowLongW", h, i(-20))&8 == 0 {
		t.Fatal("pin is not topmost")
	}
	// PrintWindow-based capture of the fixture-owned window only. Pump the
	// owning GUI thread while the capture worker sends print messages.
	type result struct {
		im *image.RGBA
		e  error
	}
	ch := make(chan result, 1)
	target, e := getCaptureWindowTarget(h)
	if e != nil {
		t.Fatal(e)
	}
	go func() { im, e := captureWindowWithTimeout(target, true, 3*time.Second); ch <- result{im, e} }()
	var im *image.RGBA
	deadline := time.After(5 * time.Second)
captureLoop:
	for {
		select {
		case res := <-ch:
			if res.e != nil {
				t.Fatal(res.e)
			}
			im = res.im
			break captureLoop
		case <-deadline:
			t.Fatal("fixture-owned pin capture timed out")
		default:
			var m message
			for call(u, "PeekMessageW", ptr(&m), 0, 0, 0, 1) != 0 {
				call(u, "TranslateMessage", ptr(&m))
				call(u, "DispatchMessageW", ptr(&m))
			}
			time.Sleep(time.Millisecond)
		}
	}
	f, e := os.OpenFile(filepath.Join(dir, "07-pin.png"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	e = png.Encode(f, im)
	if ce := f.Close(); e != nil || ce != nil {
		t.Fatalf("write PNG: %v %v", e, ce)
	}
	// The same real Escape handler used by the application releases pixels.
	call(u, "SendMessageW", h, 0x0100, 27, 0)
	if pinnedWindows[h] != nil {
		t.Fatal("Escape did not release pin")
	}
}
