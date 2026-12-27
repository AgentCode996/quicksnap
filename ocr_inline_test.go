package main

import (
	"image"
	"testing"
)

func TestInlineOCRTSVAndSelection(t *testing.T) {
	const sample = "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n5\t1\t1\t1\t1\t1\t10\t20\t24\t12\t96\t补偿\n5\t1\t1\t1\t1\t2\t38\t20\t24\t12\t92\t误差\n5\t1\t1\t1\t2\t1\t10\t42\t24\t12\t91\t6.25\n5\t1\t1\t1\t2\t2\t38\t42\t24\t12\t90\tmm\n5\t1\t1\t1\t3\t1\t1000\t42\t24\t12\t90\tout-of-range\n"
	src := image.Rect(0, 0, 200, 100)
	dst := image.Rect(200, 100, 300, 150)
	words, e := parseOCRTSV(sample, src)
	if e != nil || len(words) != 4 {
		t.Fatalf("parse: %v %v", words, e)
	}
	if r := ocrDisplayBox(words[0].Box, src, dst); r != image.Rect(205, 110, 217, 116) {
		t.Fatalf("scale: %v", r)
	}
	if j := ocrWordAt(words, image.Pt(206, 111), src, dst, false); j != 0 {
		t.Fatalf("hit: %d", j)
	}
	if j := ocrWordAt(words, image.Pt(200, 101), src, dst, false); j != -1 {
		t.Fatalf("outside hit: %d", j)
	}
	if j := ocrWordAt(words, image.Pt(230, 128), src, dst, true); j != 3 {
		t.Fatalf("drag: %d", j)
	}
	if s := ocrSelectedText(words, 3, 0); s != "补偿误差\r\n6.25 mm" {
		t.Fatalf("copy: %q", s)
	}
	if s := ocrSelectedText(words, -1, 2); s != "" {
		t.Fatalf("empty copy: %q", s)
	}
	if _, e := parseOCRTSV("invalid", src); e == nil {
		t.Fatal("malformed header accepted")
	}
}
