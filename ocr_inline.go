package main

import (
	"bufio"
	"fmt"
	"image"
	"strconv"
	"strings"
	"unicode"
)

type ocrWord struct {
	Box  image.Rectangle
	Line [4]int
	Text string
}

// Tesseract TSV positions refer to the original image, not the scaled preview.
// Word order is the engine's reading order (page/block/paragraph/line/word).
func parseOCRTSV(tsv string, bounds image.Rectangle) ([]ocrWord, error) {
	sc := bufio.NewScanner(strings.NewReader(tsv))
	sc.Buffer(make([]byte, 4096), 1<<20)
	if !sc.Scan() || !strings.HasPrefix(strings.TrimSpace(sc.Text()), "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext") {
		return nil, fmt.Errorf("无法读取 OCR 文字位置")
	}
	var words []ocrWord
	for sc.Scan() {
		f := strings.SplitN(sc.Text(), "\t", 12)
		if len(f) != 12 || f[0] != "5" {
			continue
		}
		t := strings.TrimSpace(f[11])
		if t == "" {
			continue
		}
		var n [10]int
		ok := true
		for j := 1; j <= 9; j++ {
			v, e := strconv.Atoi(f[j])
			if e != nil || v < 0 || v > 1<<27 {
				ok = false
				break
			}
			n[j] = v
		}
		if !ok || n[8] == 0 || n[9] == 0 {
			continue
		}
		r := image.Rect(n[6]+bounds.Min.X, n[7]+bounds.Min.Y, n[6]+n[8]+bounds.Min.X, n[7]+n[9]+bounds.Min.Y).Intersect(bounds)
		if r.Empty() {
			continue
		}
		words = append(words, ocrWord{r, [4]int{n[1], n[2], n[3], n[4]}, t})
	}
	return words, sc.Err()
}
func ocrDisplayBox(word image.Rectangle, src, dst image.Rectangle) image.Rectangle {
	if src.Empty() || dst.Empty() {
		return image.Rectangle{}
	}
	word = word.Intersect(src)
	if word.Empty() {
		return image.Rectangle{}
	}
	return image.Rect(dst.Min.X+(word.Min.X-src.Min.X)*dst.Dx()/src.Dx(),
		dst.Min.Y+(word.Min.Y-src.Min.Y)*dst.Dy()/src.Dy(),
		dst.Min.X+((word.Max.X-src.Min.X)*dst.Dx()+src.Dx()-1)/src.Dx(),
		dst.Min.Y+((word.Max.Y-src.Min.Y)*dst.Dy()+src.Dy()-1)/src.Dy()).Intersect(dst)
}

// Drag selects a contiguous span, snapping to the nearest recognized word.
func ocrWordAt(words []ocrWord, p image.Point, src, dst image.Rectangle, nearest bool) int {
	best := -1
	var dist int64
	for j, w := range words {
		r := ocrDisplayBox(w.Box, src, dst)
		if r.Empty() {
			continue
		}
		if p.In(r) {
			return j
		}
		if !nearest {
			continue
		}
		dx := int64(max(r.Min.X-p.X, max(0, p.X-r.Max.X+1)))
		dy := int64(max(r.Min.Y-p.Y, max(0, p.Y-r.Max.Y+1)))
		d := dx*dx + dy*dy
		if best < 0 || d < dist {
			best, dist = j, d
		}
	}
	return best
}
func ocrSelectedText(words []ocrWord, a, b int) string {
	if a > b {
		a, b = b, a
	}
	if a < 0 || b >= len(words) {
		return ""
	}
	var out strings.Builder
	var prev ocrWord
	for j := a; j <= b; j++ {
		word := words[j]
		if j > a {
			if word.Line != prev.Line {
				out.WriteString("\r\n")
			} else {
				l := []rune(prev.Text)
				r := []rune(word.Text)
				if len(l) > 0 && len(r) > 0 && !(unicode.Is(unicode.Han, l[len(l)-1]) && unicode.Is(unicode.Han, r[0])) {
					out.WriteByte(' ')
				}
			}
		}
		out.WriteString(word.Text)
		prev = word
	}
	return out.String()
}
