package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"testing"
)

func scrollRows(w, h int) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.SetRGBA(x, y, color.RGBA{uint8(y), uint8(y >> 8), uint8(x*17 + y*31), 255})
		}
	}
	return im
}
func testScrollLimits() scrollLimits { return scrollLimits{8, 1000, 100000, 10000, 12, 8} }
func scrollCapture(im *image.RGBA, start, h int) *image.RGBA {
	return scrollExtract(im, image.Rect(0, start, im.Bounds().Dx(), start+h))
}
func TestScrollSequence(t *testing.T) {
	full := scrollRows(20, 220)
	a := scrollCapture(full, 0, 80)
	s, e := scrollStart(a, a.Bounds(), testScrollLimits())
	if e != nil {
		t.Fatal(e)
	}
	for _, y := range []int{30, 70, 120, 140} {
		r, e := s.scrollAppend(scrollCapture(full, y, 80))
		if e != nil || r != scrollAppended {
			t.Fatalf("%d: %v %v", y, r, e)
		}
	}
	if s.scrollHeight() != 220 || !bytes.Equal(full.Pix, s.scrollSnapshot().Pix) {
		t.Fatal("wrong stitched pixels")
	}
}
func TestDuplicatePartialAndLimits(t *testing.T) {
	full := scrollRows(20, 220)
	a := scrollCapture(full, 0, 80)
	l := testScrollLimits()
	l.MaxHeight = 110
	s, e := scrollStart(a, a.Bounds(), l)
	if e != nil {
		t.Fatal(e)
	}
	if r, e := s.scrollAppend(a); e != nil || r != scrollDuplicate || s.scrollFrames() != 1 {
		t.Fatal(r, e)
	}
	if _, e := s.scrollAppend(scrollCapture(full, 50, 80)); !errors.Is(e, scrollErrLimits) {
		t.Fatal(e)
	}
	if _, e := s.scrollAppend(scrollCapture(full, 120, 80)); !errors.Is(e, scrollErrAmbiguous) {
		t.Fatal(e)
	}
	if _, e := s.scrollAppend(scrollRows(21, 80)); !errors.Is(e, scrollErrDimensions) {
		t.Fatal(e)
	}
	if s.scrollFrames() != 1 || s.scrollHeight() != 80 || !bytes.Equal(s.scrollSnapshot().Pix, a.Pix) {
		t.Fatal("partial state changed")
	}
	if r, e := s.scrollAppend(scrollCapture(full, 30, 80)); e != nil || r != scrollAppended || s.scrollHeight() != 110 {
		t.Fatal(r, e)
	}
}
func TestRepeatedPatternReject(t *testing.T) {
	a, b := scrollRows(10, 80), scrollRows(10, 80)
	for y := 0; y < 80; y++ {
		for x := 0; x < 10; x++ {
			a.SetRGBA(x, y, color.RGBA{uint8(y % 20), uint8(x), 0, 255})
			b.SetRGBA(x, y, color.RGBA{uint8((y + 5) % 20), uint8(x), 0, 255})
		}
	}
	s, e := scrollStart(a, a.Bounds(), testScrollLimits())
	if e != nil {
		t.Fatal(e)
	}
	if _, e := s.scrollAppend(b); !errors.Is(e, scrollErrAmbiguous) {
		t.Fatal(e)
	}
}
func TestStickyRejectAndROI(t *testing.T) {
	full := scrollRows(20, 200)
	a, b := scrollCapture(full, 0, 80), scrollCapture(full, 30, 80)
	for y := 0; y < 8; y++ {
		copy(scrollRow(b, y), scrollRow(a, y))
	}
	s, e := scrollStart(a, a.Bounds(), testScrollLimits())
	if e != nil {
		t.Fatal(e)
	}
	if _, e := s.scrollAppend(b); !errors.Is(e, scrollErrSticky) {
		t.Fatal(e)
	}
	roi := image.Rect(0, 8, 20, 80)
	s, e = scrollStart(a, roi, testScrollLimits())
	if e != nil {
		t.Fatal(e)
	}
	if r, e := s.scrollAppend(b); e != nil || r != scrollAppended || s.scrollHeight() != 102 {
		t.Fatal(r, e, s.scrollHeight())
	}
	if want := scrollExtract(full, image.Rect(0, 8, 20, 110)); !bytes.Equal(want.Pix, s.scrollSnapshot().Pix) {
		t.Fatal("ROI output mismatch")
	}
}
func TestBlankRejectAndDefensiveSnapshot(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 20, 80))
	b := image.NewRGBA(a.Bounds())
	b.SetRGBA(0, 0, color.RGBA{1, 2, 3, 255})
	s, e := scrollStart(a, a.Bounds(), testScrollLimits())
	if e != nil {
		t.Fatal(e)
	}
	if _, e := s.scrollAppend(b); e == nil {
		t.Fatal("blank accepted")
	}
	snap := s.scrollSnapshot()
	snap.SetRGBA(0, 0, color.RGBA{255, 255, 255, 255})
	if !bytes.Equal(s.scrollSnapshot().Pix, a.Pix) {
		t.Fatal("snapshot alias")
	}
}
func TestFrameAndPixelLimits(t *testing.T) {
	a := scrollRows(20, 80)
	l := testScrollLimits()
	l.MaxPixels = 1000
	if _, e := scrollStart(a, a.Bounds(), l); !errors.Is(e, scrollErrLimits) {
		t.Fatal(e)
	}
	l = testScrollLimits()
	l.MaxFrames = 1
	s, e := scrollStart(a, a.Bounds(), l)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := s.scrollAppend(scrollCapture(scrollRows(20, 100), 20, 80)); !errors.Is(e, scrollErrLimits) {
		t.Fatal(e)
	}
}
