package main

import (
	"image"
	"image/color"
	"image/draw"
)

func renderAnnotationGlyphs(out *image.RGBA, r image.Rectangle, text string, c color.RGBA, size int) {
	if r.Empty() {
		return
	}
	surf, e := newSurface(0, r.Dx(), r.Dy())
	if e != nil {
		return
	}
	defer surf.close()
	bg := backdrop(c)
	fill(surf.dc, image.Rect(0, 0, r.Dx(), r.Dy()), rgb(bg.R, bg.G, bg.B))
	f := call(g, "CreateFontW", i(-size), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, w("Microsoft YaHei UI"))
	if f == 0 {
		return
	}
	defer call(g, "DeleteObject", f)
	txt(surf.dc, image.Rect(4, 0, r.Dx()-2, r.Dy()), text, rgb(c.R, c.G, c.B), f, 0x824)
	im, e := surf.rgba()
	if e == nil {
		draw.Draw(out, r, im, im.Bounds().Min, draw.Src)
	}
}
