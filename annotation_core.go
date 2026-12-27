package main

import (
	"image"
	"image/color"
	"image/draw"
	"strconv"
	"strings"
	"unicode"
)

func annotationText(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if n >= 64 {
			break
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}
func nextAnnotationNumber(marks []Mark) string {
	n := 0
	for _, m := range marks {
		if m.Kind == "number" {
			v, _ := strconv.Atoi(m.Text)
			if v > n {
				n = v
			}
		}
	}
	return strconv.Itoa(n + 1)
}
func annotationTextSize(width int) int { return max(10, min(128, width*4+12)) }
func annotationTextBounds(im image.Rectangle, m Mark) image.Rectangle {
	if len(m.Points) == 0 {
		return image.Rectangle{}
	}
	size := annotationTextSize(m.Width)
	p := m.Points[0]
	if m.Kind == "number" {
		d := max(size+8, (len(m.Text)*size)/2+8)
		return image.Rect(p.X-d/2, p.Y-d/2, p.X+(d+1)/2, p.Y+(d+1)/2).Intersect(im)
	}
	w := max(size, len([]rune(annotationText(m.Text)))*size+8)
	return image.Rect(p.X, p.Y, p.X+w, p.Y+size+8).Intersect(im)
}
func backdrop(c color.RGBA) color.RGBA {
	if int(c.R)+int(c.G)+int(c.B) < 220 {
		return color.RGBA{255, 255, 255, 255}
	}
	return color.RGBA{20, 20, 24, 255}
}
func renderTextMark(out *image.RGBA, m Mark) {
	if len(m.Points) == 0 || annotationText(m.Text) == "" {
		return
	}
	if m.Kind == "number" {
		renderNumberMark(out, m)
		return
	}
	r := annotationTextBounds(out.Bounds(), m)
	if r.Empty() {
		return
	}
	c := m.Color
	c.A = 255
	draw.Draw(out, r, &image.Uniform{C: backdrop(c)}, image.Point{}, draw.Src)
	renderAnnotationGlyphs(out, r, annotationText(m.Text), c, annotationTextSize(m.Width))
}

// Portable seven-segment digits, with a filled colored circular badge.
// Uses original-image coordinates, not the display resolution.
var numberSegments = [10]uint8{0x3f, 0x06, 0x5b, 0x4f, 0x66, 0x6d, 0x7d, 0x07, 0x7f, 0x6f}

func renderNumberMark(out *image.RGBA, m Mark) {
	t := annotationText(m.Text)
	r := annotationTextBounds(out.Bounds(), m)
	if r.Empty() {
		return
	}
	p := m.Points[0]
	rad := max(annotationTextSize(m.Width)+8, len(t)*annotationTextSize(m.Width)/2+8) / 2
	c := m.Color
	c.A = 255
	dot(out, p, c, rad)
	ink := backdrop(c)
	h := max(5, rad)
	w := max(3, h/2)
	gap := max(1, w/4)
	x := p.X - (len(t)*(w+gap)-gap)/2
	y := p.Y - h/2
	for _, ch := range t {
		if ch < '0' || ch > '9' {
			continue
		}
		segs := [][2]image.Point{{image.Pt(x, y), image.Pt(x+w, y)}, {image.Pt(x+w, y), image.Pt(x+w, y+h/2)}, {image.Pt(x+w, y+h/2), image.Pt(x+w, y+h)}, {image.Pt(x, y+h), image.Pt(x+w, y+h)}, {image.Pt(x, y+h/2), image.Pt(x, y+h)}, {image.Pt(x, y), image.Pt(x, y+h/2)}, {image.Pt(x, y+h/2), image.Pt(x+w, y+h/2)}}
		for j, s := range segs {
			if numberSegments[ch-'0']&(1<<j) != 0 {
				line(out, s[0], s[1], ink, max(1, h/7))
			}
		}
		x += w + gap
	}
}
