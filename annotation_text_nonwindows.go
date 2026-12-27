//go:build !windows

package main

import (
	"image"
	"image/color"
)

// The desktop GUI is Windows-only; native text rasterization is exercised by Windows tests.
// Portable tests exercise actual number geometry and bounding coordinates.
func renderAnnotationGlyphs(out *image.RGBA, r image.Rectangle, text string, c color.RGBA, size int) {
}
