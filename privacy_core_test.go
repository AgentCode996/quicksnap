package main

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestCanonicalMaskIrreversibleAllEncodings(t *testing.T) {
	for _, kind := range []string{"redact", "mosaic"} {
		t.Run(kind, func(t *testing.T) {
			a, b := image.NewRGBA(image.Rect(0, 0, 160, 120)), image.NewRGBA(image.Rect(0, 0, 160, 120))
			covered := image.Rect(20, 30, 120, 80)
			for y := 0; y < 120; y++ {
				for x := 0; x < 160; x++ {
					c := color.RGBA{uint8(x), uint8(y), uint8(x + y), 255}
					a.SetRGBA(x, y, c)
					b.SetRGBA(x, y, c)
					if image.Pt(x, y).In(covered) {
						a.SetRGBA(x, y, color.RGBA{255, 0, 1, 255})
						b.SetRGBA(x, y, color.RGBA{0, 255, 254, 255})
					}
				}
			}
			marks := []Mark{{Kind: kind, Points: []image.Point{covered.Min, covered.Max.Sub(image.Pt(1, 1))}, Color: color.RGBA{255, 0, 0, 0}, Width: 1}, {Kind: "pen", Points: []image.Point{image.Pt(30, 40), image.Pt(70, 70)}, Color: color.RGBA{255, 0, 5, 255}, Width: 5}}
			pa, pb := canonicalImage(a, marks), canonicalImage(b, marks)
			if !bytes.Equal(pa.Pix, pb.Pix) {
				t.Fatal("covered source influenced flattened image")
			}
			if a.RGBAAt(30, 40) == b.RGBAAt(30, 40) {
				t.Fatal("source modified; undo no longer possible")
			}
			if pa.RGBAAt(30, 40).A != 255 || pa.RGBAAt(30, 40).R == 255 {
				t.Fatal("mask transparent or covered by later annotation")
			}
			oa, e := original(pa)
			if e != nil {
				t.Fatal(e)
			}
			ob, e := original(pb)
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(oa.Data, ob.Data) || !bytes.Equal(dib(oa.Img), dib(ob.Img)) {
				t.Fatal("original PNG or DIB revealed underlying pixels")
			}
			ca, e := compressed(pa, defaults())
			if e != nil {
				t.Fatal(e)
			}
			cb, e := compressed(pb, defaults())
			if e != nil {
				t.Fatal(e)
			}
			if ca.Ext != cb.Ext || !bytes.Equal(ca.Data, cb.Data) || !bytes.Equal(dib(ca.Img), dib(cb.Img)) {
				t.Fatal("compressed copy/file revealed underlying pixels")
			}
		})
	}
}
func TestStaleOCRGenerationAndMask(t *testing.T) {
	old := []Mark(nil)
	f := markFingerprint(old)
	if !ocrMatchesRevision(1, 1, f, old) {
		t.Fatal("fresh result rejected")
	}
	mask := []Mark{{Kind: "redact", Points: []image.Point{image.Pt(1, 1), image.Pt(2, 2)}}}
	if ocrMatchesRevision(1, 1, f, mask) {
		t.Fatal("same epoch accepted new mask")
	}
	if ocrMatchesRevision(1, 3, f, old) {
		t.Fatal("undo to old marks reactivated stale OCR")
	}
}
