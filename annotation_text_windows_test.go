package main

import (
	"image"
	"image/color"
	"testing"
)

func TestWindowsChineseTextRendering(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 220, 80))
	c := color.RGBA{255, 50, 67, 255}
	m := Mark{Kind: "text", Points: []image.Point{image.Pt(5, 8)}, Color: c, Width: 5, Text: "标注 μm 123"}
	renderTextMark(im, m)
	n := 0
	for y := 8; y < 48; y++ {
		for x := 5; x < 220; x++ {
			v := im.RGBAAt(x, y)
			if v.R > 200 && v.G < 100 && v.B < 150 {
				n++
			}
		}
	}
	if n < 20 {
		t.Fatalf("native text pixels missing: %d", n)
	}
}
