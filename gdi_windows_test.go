package main

import (
	"image"
	"image/color"
	"runtime"
	"testing"
)

// Uses only three in-process memory DCs. No real desktop or user data is read.
func TestGDISyntheticCaptureAndPreview(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	src, e := newSurface(0, 8, 6)
	if e != nil {
		t.Fatal(e)
	}
	defer src.close()
	fill(src.dc, image.Rect(0, 0, 4, 3), rgb(240, 20, 30))
	fill(src.dc, image.Rect(4, 0, 8, 3), rgb(10, 190, 40))
	fill(src.dc, image.Rect(0, 3, 4, 6), rgb(20, 50, 240))
	fill(src.dc, image.Rect(4, 3, 8, 6), rgb(230, 200, 30))
	im, e := captureFromDC(src.dc, image.Rect(0, 0, 8, 6), false)
	if e != nil {
		t.Fatal(e)
	}
	colors := []color.RGBA{{240, 20, 30, 255}, {10, 190, 40, 255}, {20, 50, 240, 255}, {230, 200, 30, 255}}
	for j, p := range []image.Point{image.Pt(1, 1), image.Pt(6, 1), image.Pt(1, 4), image.Pt(6, 4)} {
		if c := im.RGBAAt(p.X, p.Y); c != colors[j] {
			t.Fatalf("capture %v got %v want %v", p, c, colors[j])
		}
	}
	cache, e := surfaceImage(0, im)
	if e != nil {
		t.Fatal(e)
	}
	defer cache.close()
	for _, dim := range []image.Point{image.Pt(8, 6), image.Pt(16, 12)} {
		dst, e := newSurface(0, dim.X, dim.Y)
		if e != nil {
			t.Fatal(e)
		}
		fill(dst.dc, image.Rect(0, 0, dim.X, dim.Y), rgb(255, 255, 255))
		if !cache.draw(dst.dc, image.Rect(0, 0, dim.X, dim.Y)) {
			dst.close()
			t.Fatal("preview blit failed")
		}
		actual, e := dst.rgba()
		dst.close()
		if e != nil {
			t.Fatal(e)
		}
		points := []image.Point{image.Pt(dim.X/4, dim.Y/4), image.Pt(3*dim.X/4, dim.Y/4), image.Pt(dim.X/4, 3*dim.Y/4), image.Pt(3*dim.X/4, 3*dim.Y/4)}
		for j, p := range points {
			if c := actual.RGBAAt(p.X, p.Y); c != colors[j] {
				t.Fatalf("preview %v got %v want %v", p, c, colors[j])
			}
		}
	}
}

// Repeat the actual offscreen composition primitive and verify that the
// visible target retains the previous colored frame during white background
// painting, and receives the composited mark only after one final blit.
func TestGDIEditorDragDoubleBuffer(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	back, e := newSurface(0, 80, 60)
	if e != nil {
		t.Fatal(e)
	}
	defer back.close()
	target, e := newSurface(0, 80, 60)
	if e != nil {
		t.Fatal(e)
	}
	defer target.close()
	orig := image.NewRGBA(image.Rect(0, 0, 80, 60))
	blue := color.RGBA{12, 90, 200, 255}
	red := color.RGBA{255, 50, 67, 255}
	for y := 0; y < 60; y++ {
		for x := 0; x < 80; x++ {
			orig.SetRGBA(x, y, blue)
		}
	}
	fill(target.dc, image.Rect(0, 0, 80, 60), rgb(12, 90, 200))
	for j := 0; j < 20; j++ {
		endpoint := image.Pt(20+j, 20+j)
		frame := renderMarks(orig, []Mark{{Kind: "rect", Points: []image.Point{image.Pt(5, 5), endpoint}, Color: red, Width: 3}})
		ok := composeFrame(back, target.dc, func(dc uintptr) {
			fill(dc, image.Rect(0, 0, 80, 60), rgb(255, 255, 255))
			// If the fill were mistakenly directed to the window DC this assertion
			// fails, exactly modelling the reported white flash.
			before, e := target.rgba()
			if e != nil || before.RGBAAt(0, 0) != blue {
				t.Fatalf("visible frame flashed white at drag %d", j)
			}
			s, e := surfaceImage(dc, frame)
			if e != nil {
				t.Fatal(e)
			}
			defer s.close()
			if !s.draw(dc, image.Rect(0, 0, 80, 60)) {
				t.Fatal("offscreen mark draw failed")
			}
		})
		if !ok {
			t.Fatal("completed frame transfer failed")
		}
		got, e := target.rgba()
		if e != nil || got.RGBAAt(0, 0) != blue || got.RGBAAt(endpoint.X, endpoint.Y) != red {
			t.Fatalf("drag frame %d lost screenshot or mark", j)
		}
	}
}
