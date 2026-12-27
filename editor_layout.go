package main

import "image"

// Compact responsive toolbar; each item is a hit target with an icon/label.
func editorToolLayout(width, count int) ([]image.Rectangle, int) {
	if width < 1 || count < 1 {
		return nil, 0
	}
	margin := 12
	gap := 4
	avail := max(1, width-margin*2)
	cols := max(1, min(count, (avail+gap)/68))
	cell := min(92, max(1, (avail-gap*(cols-1))/cols))
	rects := make([]image.Rectangle, count)
	for j := 0; j < count; j++ {
		x := margin + (j%cols)*(cell+gap)
		y := 43 + (j/cols)*58
		rects[j] = image.Rect(x, y, x+cell, y+54)
	}
	rows := (count + cols - 1) / cols
	return rects, 43 + rows*58 + 7
}
func editorPlacement(selected, work image.Rectangle, desired image.Point) image.Rectangle {
	w, h := min(desired.X, work.Dx()), min(desired.Y, work.Dy())
	if w < 1 || h < 1 {
		return image.Rectangle{}
	}
	candidates := []image.Point{image.Pt(selected.Max.X+8, selected.Min.Y), image.Pt(selected.Min.X-w-8, selected.Min.Y), image.Pt(selected.Min.X, selected.Max.Y+8), image.Pt(selected.Min.X, selected.Min.Y-h-8)}
	for _, p := range candidates {
		p.X = max(work.Min.X, min(p.X, work.Max.X-w))
		p.Y = max(work.Min.Y, min(p.Y, work.Max.Y-h))
		r := image.Rect(p.X, p.Y, p.X+w, p.Y+h)
		if !r.Overlaps(selected) {
			return r
		}
	}
	p := image.Pt(work.Min.X+(work.Dx()-w)/2, work.Min.Y+(work.Dy()-h)/2)
	return image.Rect(p.X, p.Y, p.X+w, p.Y+h)
}

// The editor paints a thumbnail to limit per-frame work. Marks remain in
// original-image coordinates for export; only transient preview copies scale.
func scalePreviewMarks(marks []Mark, source, dest image.Rectangle) []Mark {
	if source.Empty() || dest.Empty() {
		return nil
	}
	out := make([]Mark, len(marks))
	for j, m := range marks {
		out[j] = m
		out[j].Points = make([]image.Point, len(m.Points))
		out[j].Width = max(1, m.Width*dest.Dx()/source.Dx())
		for k, p := range m.Points {
			out[j].Points[k] = image.Pt(dest.Min.X+(p.X-source.Min.X)*dest.Dx()/source.Dx(), dest.Min.Y+(p.Y-source.Min.Y)*dest.Dy()/source.Dy())
		}
	}
	return out
}
