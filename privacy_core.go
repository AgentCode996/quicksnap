package main

import (
	"crypto/sha256"
	"encoding/json"
	"image"
	"image/color"
)

func isPrivacyMask(m Mark) bool { return m.Kind == "redact" || m.Kind == "mosaic" }
func hasPrivacyMasks(marks []Mark) bool {
	for _, m := range marks {
		if isPrivacyMask(m) {
			return true
		}
	}
	return false
}

// Redaction must not compute averages, samples or derived pixels from the
// covered source. Even the decorative mosaic is synthetic, independent of
// all hidden image information. Rectangles include the selected end pixel.
func renderPrivacyMask(out *image.RGBA, m Mark) {
	if len(m.Points) < 2 {
		return
	}
	a, b := m.Points[0], m.Points[len(m.Points)-1]
	r := image.Rect(min(a.X, b.X), min(a.Y, b.Y), max(a.X, b.X)+1, max(a.Y, b.Y)+1).Intersect(out.Bounds())
	if r.Empty() {
		return
	}
	shades := [4]uint8{55, 91, 125, 162}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := color.RGBA{R: 20, G: 24, B: 31, A: 255}
			if m.Kind == "mosaic" {
				// Block indices depend only on position within the chosen rectangle.
				xx, yy := (x-r.Min.X)/10, (y-r.Min.Y)/10
				v := shades[(xx*13+yy*7+xx*yy)%len(shades)]
				c = color.RGBA{R: v, G: v, B: v, A: 255}
			}
			out.SetRGBA(x, y, c)
		}
	}
}

// One canonical composition for all derived exports. No original pixels or
// undo history are included in this returned image's metadata or encoding.
func canonicalImage(base *image.RGBA, marks []Mark) *image.RGBA {
	if base == nil {
		return nil
	}
	return renderMarks(base, marks)
}
func markFingerprint(marks []Mark) [32]byte {
	// Mark contains only bounded primitive values. Fingerprint used in memory
	// solely to reject stale OCR results if a caller forgets invalidation.
	b, _ := json.Marshal(marks)
	return sha256.Sum256(b)
}

func ocrMatchesRevision(got, current uint64, fingerprint [32]byte, marks []Mark) bool {
	return got == current && fingerprint == markFingerprint(marks)
}
