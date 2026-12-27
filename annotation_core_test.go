package main

import (
	"image"
	"image/color"
	"testing"
)

func TestAnnotationNumberAndBounds(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 200, 100))
	red := color.RGBA{255, 50, 67, 255}
	m := Mark{Kind: "number", Points: []image.Point{image.Pt(50, 40)}, Color: red, Width: 4, Text: "1"}
	renderTextMark(im, m)
	n := 0
	ink := 0
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			p := im.RGBAAt(x, y)
			if p == red {
				n++
			}
			if p == backdrop(red) {
				ink++
			}
		}
	}
	if n < 100 || ink == 0 {
		t.Fatalf("missing number badge %d %d", n, ink)
	}
	if im.RGBAAt(0, 0).A != 0 {
		t.Fatal("draw outside badge")
	}
	if nextAnnotationNumber([]Mark{m}) != "2" || nextAnnotationNumber(nil) != "1" {
		t.Fatal("number sequence")
	}
	m.Kind = "text"
	m.Text = "尺寸 μm"
	m.Points[0] = image.Pt(190, 90)
	if b := annotationTextBounds(im.Bounds(), m); b.Max.X > 200 || b.Max.Y > 100 {
		t.Fatal("text bounds overflow")
	}
	if annotationText("  A\nB ") != "AB" {
		t.Fatal("sanitize multiline")
	}
}
