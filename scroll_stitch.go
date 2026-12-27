package main

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
)

var (
	scrollErrDimensions = errors.New("scrollCapture geometry changed; stop or restart the session")
	scrollErrLimits     = errors.New("scroll scrollCapture limit reached")
	scrollErrAmbiguous  = errors.New("overlap not confidently unique; scroll a smaller amount")
	scrollErrSticky     = errors.New("fixed content at edge of ROI; exclude headers and footers")
)

// scrollLimits deliberately favor low memory usage and correctness over arbitrary length.
type scrollLimits struct{ MaxFrames, MaxHeight, MaxPixels, MaxFramePixels, MinRows, MinUniqueRows int }

func scrollDefaultLimits() scrollLimits {
	return scrollLimits{30, 16000, 16_000_000, 4_000_000, 48, 12}
}

type scrollSession struct {
	scrollLimits scrollLimits
	roi          image.Rectangle
	source       image.Rectangle
	assembled    *image.RGBA
	previous     *image.RGBA
	frames       int
}

func scrollWithin(w, h, max int) bool { return w > 0 && h > 0 && max > 0 && w <= max/h }
func scrollExtract(src *image.RGBA, r image.Rectangle) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), src, r.Min, draw.Src)
	return dst
}

func scrollStart(src *image.RGBA, roi image.Rectangle, l scrollLimits) (*scrollSession, error) {
	if src == nil || roi.Empty() || !roi.In(src.Bounds()) {
		return nil, scrollErrDimensions
	}
	if l.MaxFrames < 1 || l.MinRows < 2 || l.MinUniqueRows < 2 || l.MinUniqueRows > l.MinRows ||
		!scrollWithin(roi.Dx(), roi.Dy(), l.MaxFramePixels) || !scrollWithin(roi.Dx(), roi.Dy(), l.MaxPixels) ||
		roi.Dy() > l.MaxHeight || roi.Dy() <= l.MinRows {
		return nil, scrollErrLimits
	}
	im := scrollExtract(src, roi)
	return &scrollSession{scrollLimits: l, roi: roi, source: src.Bounds(), assembled: im, previous: im, frames: 1}, nil
}

// scrollSnapshot returns a defensive copy suitable for final editing. It never
// exposes internal buffers to the caller that might mutate overlap state.
func (s *scrollSession) scrollSnapshot() *image.RGBA {
	if s == nil || s.assembled == nil {
		return nil
	}
	return scrollExtract(s.assembled, s.assembled.Bounds())
}
func (s *scrollSession) scrollFrames() int { return s.frames }
func (s *scrollSession) scrollHeight() int { return s.assembled.Bounds().Dy() }

type scrollResult int

const (
	scrollAppended scrollResult = iota
	scrollDuplicate
)

func scrollRow(im *image.RGBA, y int) []byte {
	n := im.PixOffset(0, y)
	return im.Pix[n : n+im.Bounds().Dx()*4]
}
func scrollRowHash(b []byte) uint64 {
	const offset = 14695981039346656037
	const prime = 1099511628211
	h := uint64(offset)
	// Full-width FNV-1a for candidate discovery; candidate scrollRows then verified by exact bytes.
	for _, v := range b {
		h = (h ^ uint64(v)) * prime
	}
	return h
}
func scrollHashes(im *image.RGBA) []uint64 {
	out := make([]uint64, im.Bounds().Dy())
	for i := range out {
		out[i] = scrollRowHash(scrollRow(im, i))
	}
	return out
}
func scrollEqualRows(a, b *image.RGBA, aStart, bStart, n int) bool {
	for j := 0; j < n; j++ {
		if !bytes.Equal(scrollRow(a, aStart+j), scrollRow(b, bStart+j)) {
			return false
		}
	}
	return true
}
func scrollDistinctRows(h []uint64, min int) bool {
	seen := make(map[uint64]struct{}, min)
	for _, v := range h {
		seen[v] = struct{}{}
		if len(seen) >= min {
			return true
		}
	}
	return false
}
func scrollFixedEdge(a, b *image.RGBA, h int) bool {
	// A matching eight-scrollRow band at either edge can indicate sticky headers/footer.
	// Conservative: reject even if those lines coincidentally agree.
	n := 8
	if h < 32 {
		n = 4
	}
	return scrollEqualRows(a, b, 0, 0, n) || scrollEqualRows(a, b, h-n, h-n, n)
}

// scrollPrefixOverlap returns all exact hash-aligned suffix lengths, in O(height).
// KMP keeps repeated-pattern inputs from causing quadratic repeated byte scans.
func scrollPrefixOverlap(prev, next []uint64) []int {
	p := make([]int, len(next))
	for j, k := 1, 0; j < len(next); j++ {
		for k > 0 && next[j] != next[k] {
			k = p[k-1]
		}
		if next[j] == next[k] {
			k++
		}
		p[j] = k
	}
	k := 0
	for _, v := range prev {
		for k > 0 && (k == len(next) || v != next[k]) {
			k = p[k-1]
		}
		if k < len(next) && next[k] == v {
			k++
		}
	}
	var out []int
	for k > 0 {
		out = append(out, k)
		k = p[k-1]
	}
	return out
}

// scrollAppend takes another screenshot of the identical source geometry after the
// user scrolls downward. Failure never mutates accepted image or frame count.
func (s *scrollSession) scrollAppend(src *image.RGBA) (scrollResult, error) {
	if s == nil || s.previous == nil || src == nil || src.Bounds() != s.source {
		return 0, scrollErrDimensions
	}
	n := scrollExtract(src, s.roi)
	h, w := n.Bounds().Dy(), n.Bounds().Dx()
	if scrollEqualRows(s.previous, n, 0, 0, h) {
		return scrollDuplicate, nil
	}
	if s.frames >= s.scrollLimits.MaxFrames {
		return 0, scrollErrLimits
	}
	if scrollFixedEdge(s.previous, n, h) {
		return 0, scrollErrSticky
	}
	min := s.scrollLimits.MinRows
	if h/7 > min {
		min = h / 7
	}
	a, b := scrollHashes(s.previous), scrollHashes(n)
	accepted := 0
	// First identify exact hash candidates; if >=2 then reject without expensive
	// pixel verification. A hash collision causes only conservative false rejection.
	for _, k := range scrollPrefixOverlap(a, b) {
		if k < min || k >= h {
			continue
		}
		if accepted != 0 {
			return 0, scrollErrAmbiguous
		}
		accepted = k
	}
	if accepted == 0 || !scrollDistinctRows(b[:accepted], s.scrollLimits.MinUniqueRows) ||
		!scrollEqualRows(s.previous, n, h-accepted, 0, accepted) {
		return 0, scrollErrAmbiguous
	}
	newHeight := s.scrollHeight() + h - accepted
	if newHeight > s.scrollLimits.MaxHeight || !scrollWithin(w, newHeight, s.scrollLimits.MaxPixels) {
		return 0, scrollErrLimits
	}
	result := image.NewRGBA(image.Rect(0, 0, w, newHeight))
	draw.Draw(result, s.assembled.Bounds(), s.assembled, image.Point{}, draw.Src)
	draw.Draw(result, image.Rect(0, s.scrollHeight(), w, newHeight), n, image.Pt(0, accepted), draw.Src)
	s.assembled = result
	s.previous = n
	s.frames++
	return scrollAppended, nil
}
