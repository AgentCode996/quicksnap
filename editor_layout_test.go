package main

import (
	"image"
	"testing"
)

func TestResponsiveEditorToolbar(t *testing.T) {
	for _, w := range []int{350, 520, 840, 940} {
		r, b := editorToolLayout(w, 11)
		if len(r) != 11 || b < 96 {
			t.Fatal(w, b)
		}
		for i, x := range r {
			if x.Min.X < 0 || x.Max.X > w || x.Max.Y > b || x.Empty() {
				t.Fatalf("out of bounds %v", x)
			}
			for j := i + 1; j < len(r); j++ {
				if x.Overlaps(r[j]) {
					t.Fatalf("overlap %v %v", x, r[j])
				}
			}
		}
	}
}
func TestEditorPlacement(t *testing.T) {
	work := image.Rect(-1920, 0, 0, 1080)
	sel := image.Rect(-1850, 100, -1500, 300)
	r := editorPlacement(sel, work, image.Pt(880, 650))
	if !r.In(work) || r.Overlaps(sel) {
		t.Fatal(r)
	}
	r = editorPlacement(work, work, image.Pt(2000, 1400))
	if r != work {
		t.Fatal(r)
	}
}

func TestPreviewMarksDoNotAlterOriginal(t *testing.T) {
	original := []Mark{{Kind: "arrow", Points: []image.Point{image.Pt(100, 200), image.Pt(800, 600)}, Width: 4}}
	got := scalePreviewMarks(original, image.Rect(0, 0, 1000, 800), image.Rect(0, 0, 500, 400))
	if got[0].Points[0] != image.Pt(50, 100) || got[0].Points[1] != image.Pt(400, 300) || got[0].Width != 2 {
		t.Fatal(got)
	}
	if original[0].Points[1] != image.Pt(800, 600) || original[0].Width != 4 {
		t.Fatal("original marks modified")
	}
}
