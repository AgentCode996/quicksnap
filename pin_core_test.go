package main

import (
	"image"
	"image/color"
	"testing"
)

func TestPinFinalImageDetachedAndBounded(t *testing.T) {
	raw := image.NewRGBA(image.Rect(0, 0, 200, 140))
	for y := 0; y < 140; y++ {
		for x := 0; x < 200; x++ {
			raw.SetRGBA(x, y, color.RGBA{220, 17, 99, 255})
		}
	}
	final := canonicalImage(raw, []Mark{{Kind: "redact", Points: []image.Point{image.Pt(30, 20), image.Pt(160, 120)}, Color: color.RGBA{0, 0, 0, 255}, Width: 4}})
	p := preparePinImage(final, image.Rect(-1200, -900, 0, 0))
	if p == nil || p.Bounds().Dx() != 200 || p.Bounds().Dy() != 140 {
		t.Fatal("pin changed image dimensions")
	}
	before := p.RGBAAt(50, 50)
	if before == raw.RGBAAt(50, 50) {
		t.Fatal("pin exposed raw protected pixel")
	}
	final.SetRGBA(50, 50, color.RGBA{255, 255, 255, 255})
	raw.SetRGBA(50, 50, color.RGBA{255, 255, 255, 255})
	if p.RGBAAt(50, 50) != before {
		t.Fatal("pin retained mutable source alias")
	}
	big := image.NewRGBA(image.Rect(0, 0, 1800, 1200))
	small := preparePinImage(big, image.Rect(-700, -500, 0, 0))
	if small.Bounds().Dx() > 668 || small.Bounds().Dy() > 435 {
		t.Fatal("pin exceeded available work area")
	}
	if preparePinImage(big, image.Rect(0, 0, 40, 40)) != nil {
		t.Fatal("invalid tiny work area allowed")
	}
}
