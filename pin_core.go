package main

import (
	"image"
)

const maxPinCount = 4
const maxPinWidth = 1000
const maxPinHeight = 700

// Input is already the canonical, flattened final image. No source, marks,
// undo history or private pixels survive this detached display snapshot.
func preparePinImage(final *image.RGBA, work image.Rectangle) *image.RGBA {
	if final == nil || final.Bounds().Empty() || work.Dx() < 80 || work.Dy() < 100 {
		return nil
	}
	return resizeLimit(final, min(maxPinWidth, work.Dx()-32), min(maxPinHeight, work.Dy()-65))
}
