package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"testing"
)

func sample(w, h int) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.SetRGBA(x, y, color.RGBA{byte(x % 251), byte(y % 253), byte((x + y) % 229), 255})
		}
	}
	return im
}
func TestCropAndOriginal(t *testing.T) {
	im := sample(100, 80)
	r := crop(im, box(image.Pt(90, 60), image.Pt(20, 10)))
	if r.Bounds().Dx() != 70 || r.Bounds().Dy() != 50 {
		t.Fatal(r.Bounds())
	}
	if r.RGBAAt(0, 0) != im.RGBAAt(20, 10) {
		t.Fatal("crop moved pixels")
	}
	e, err := original(r)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := png.Decode(bytes.NewReader(e.Data))
	if err != nil || dec.Bounds() != r.Bounds() {
		t.Fatal(err)
	}
}
func TestCompression(t *testing.T) {
	im := sample(1800, 1300)
	c := defaults()
	c.MaxEdge = 960
	e, err := compressed(im, c)
	if err != nil {
		t.Fatal(err)
	}
	if e.Img.Bounds().Dx() > 960 || e.Img.Bounds().Dx() < 128 || e.Img.Bounds().Dy() >= 960 {
		t.Fatal(e.Img.Bounds())
	}
	o, _ := original(im)
	if len(e.Data) >= len(o.Data) {
		t.Fatalf("compression %d >= %d", len(e.Data), len(o.Data))
	}
	d := dib(e.Img)
	if int(binary.LittleEndian.Uint32(d[4:])) != e.Img.Bounds().Dx() {
		t.Fatal("clipboard bitmap must have resized dimensions")
	}
}
func TestMarkers(t *testing.T) {
	im := sample(80, 80)
	red := color.RGBA{255, 0, 0, 255}
	out := renderMarks(im, []Mark{{Kind: "rect", Points: []image.Point{image.Pt(10, 10), image.Pt(50, 50)}, Color: red, Width: 3}})
	if out.RGBAAt(10, 10) != red {
		t.Fatal("missing mark")
	}
	if im.RGBAAt(10, 10) == red {
		t.Fatal("original modified")
	}
}
func TestGIF(t *testing.T) {
	a := palFrame(sample(80, 60))
	b := palFrame(sample(80, 60))
	data, err := gifBytes([]*image.Paletted{a, b}, 12)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(g.Image) != 2 || g.Delay[0] != 12 {
		t.Fatal(err)
	}
}
func TestConfig(t *testing.T) {
	c := Config{"bad", 1, 100, "bad"}
	c.sanitize()
	if c != defaults() {
		t.Fatal(c)
	}
}

func TestVirtualDesktopSelection(t *testing.T) {
	// Overlay uses zero-based client pixels, then adds negative virtual origin.
	origin := image.Pt(-1920, -320)
	screenBounds := image.Rect(0, 0, 3840, 1400)
	chosen := box(image.Pt(1932, 340), image.Pt(1850, 300)).Intersect(screenBounds)
	physical := chosen.Add(origin)
	if physical != image.Rect(-70, -20, 12, 20) {
		t.Fatalf("physical=%v", physical)
	}
}

func TestAdaptiveCompressionBudget(t *testing.T) {
	// Force the adaptive path independently of the standard library's PNG
	// implementation. The budget simulates a source PNG which was more compact
	// than the usual max-edge JPEG/PNG candidate (the Windows CI regression).
	im := sample(1800, 1300)
	c := defaults()
	c.MaxEdge = 960
	baseline, err := compressedToBudget(im, c, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	budget := len(baseline.Data) * 70 / 100
	got, err := compressedToBudget(im, c, budget)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Data) >= budget {
		t.Fatalf("adaptive compression failed: %d >= %d", len(got.Data), budget)
	}
	if got.Img.Bounds().Dx() > 960 || got.Img.Bounds().Dx() < 128 {
		t.Fatal(got.Img.Bounds())
	}
	decoded, _, err := image.Decode(bytes.NewReader(got.Data))
	if err != nil || decoded.Bounds() != got.Img.Bounds() {
		t.Fatalf("invalid compressed candidate: %v", err)
	}
	if im.Bounds().Dx() != 1800 || im.RGBAAt(15, 30) != sample(16, 31).RGBAAt(15, 30) {
		t.Fatal("original modified")
	}
}
func TestTinyCompressionDoesNotEnlarge(t *testing.T) {
	im := sample(1, 1)
	originalData, err := original(im)
	if err != nil {
		t.Fatal(err)
	}
	got, err := compressed(im, defaults())
	if err != nil {
		t.Fatal(err)
	}
	if got.Img.Bounds() != im.Bounds() || len(got.Data) > len(originalData.Data) {
		t.Fatalf("tiny image enlarged: %v, bytes %d > %d", got.Img.Bounds(), len(got.Data), len(originalData.Data))
	}
}

func TestBGRACaptureOrientationAndOpacity(t *testing.T) {
	raw := []byte{0, 0, 255, 0, 0, 255, 0, 0, 255, 0, 0, 0, 0, 255, 255, 0}
	im, e := rgbaFromBGRA(raw, 2, 2, true)
	if e != nil {
		t.Fatal(e)
	}
	if im.RGBAAt(0, 0) != (color.RGBA{255, 0, 0, 255}) || im.RGBAAt(0, 1) != (color.RGBA{0, 0, 255, 255}) {
		t.Fatal("capture converted incorrectly")
	}
	buf := make([]byte, 16)
	writeBGRA(buf, im, false)
	im2, e := rgbaFromBGRA(buf, 2, 2, false)
	if e != nil || !bytes.Equal(im.Pix, im2.Pix) {
		t.Fatal("bottom-up clipboard conversion mismatch")
	}
	if _, e := rgbaFromBGRA(raw[:4], 2, 2, true); e == nil {
		t.Fatal("invalid stride accepted")
	}
}
func TestMixedDPISelectionMapping(t *testing.T) {
	client := image.Rect(0, 0, 1280, 720)
	bitmap := image.Rect(0, 0, 1920, 1080)
	got := mapSelection(image.Rect(100, 100, 200, 200), client, bitmap)
	if got != image.Rect(150, 150, 300, 300) {
		t.Fatal(got)
	}
	if got.Add(image.Pt(-1920, -160)) != image.Rect(-1770, -10, -1620, 140) {
		t.Fatal("negative origin mapping")
	}
}
