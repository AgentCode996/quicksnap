package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
)

const Version = "1.0.13"
const Product = "QuickSnap 轻截公开版"

type Config struct {
	Theme   string `json:"theme"`
	MaxEdge int    `json:"max_edge"`
	Quality int    `json:"quality"`
	Hotkey  string `json:"hotkey"`
}

func defaults() Config { return Config{"system", 1600, 76, "ctrl_alt_a"} }
func (c *Config) sanitize() {
	if c.Theme != "light" && c.Theme != "dark" && c.Theme != "system" {
		c.Theme = "system"
	}
	if c.MaxEdge < 640 || c.MaxEdge > 4096 {
		c.MaxEdge = 1600
	}
	if c.Quality < 35 || c.Quality > 95 {
		c.Quality = 76
	}
	if c.Hotkey != "ctrl_alt_a" && c.Hotkey != "alt_a" && c.Hotkey != "ctrl_shift_a" {
		c.Hotkey = "ctrl_alt_a"
	}
}
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func box(a, b image.Point) image.Rectangle {
	return image.Rect(min(a.X, b.X), min(a.Y, b.Y), max(a.X, b.X), max(a.Y, b.Y))
}
func clipRect(r, b image.Rectangle) image.Rectangle { return r.Intersect(b) }
func cloneRGBA(src image.Image) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}
func crop(src *image.RGBA, r image.Rectangle) *image.RGBA {
	r = r.Intersect(src.Bounds())
	if r.Empty() {
		return image.NewRGBA(image.Rectangle{})
	}
	return cloneRGBA(src.SubImage(r))
}

// Bilinear resize: preserves full size if already within bounds, never enlarges an image.
func resizeLimit(src image.Image, mw, mh int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return image.NewRGBA(image.Rectangle{})
	}
	ratio := math.Min(1, math.Min(float64(mw)/float64(w), float64(mh)/float64(h)))
	nw, nh := max(1, int(math.Round(float64(w)*ratio))), max(1, int(math.Round(float64(h)*ratio)))
	if nw == w && nh == h {
		return cloneRGBA(src)
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		fy := (float64(y)+.5)*float64(h)/float64(nh) - .5
		y0 := max(0, int(math.Floor(fy)))
		y1 := min(h-1, y0+1)
		wy := math.Max(0, fy-float64(y0))
		for x := 0; x < nw; x++ {
			fx := (float64(x)+.5)*float64(w)/float64(nw) - .5
			x0 := max(0, int(math.Floor(fx)))
			x1 := min(w-1, x0+1)
			wx := math.Max(0, fx-float64(x0))
			a := color.RGBAModel.Convert(src.At(b.Min.X+x0, b.Min.Y+y0)).(color.RGBA)
			c := color.RGBAModel.Convert(src.At(b.Min.X+x1, b.Min.Y+y0)).(color.RGBA)
			d := color.RGBAModel.Convert(src.At(b.Min.X+x0, b.Min.Y+y1)).(color.RGBA)
			e := color.RGBAModel.Convert(src.At(b.Min.X+x1, b.Min.Y+y1)).(color.RGBA)
			mix := func(v, w, z, q uint8) uint8 {
				return uint8(math.Round((1-wy)*((1-wx)*float64(v)+wx*float64(w)) + wy*((1-wx)*float64(z)+wx*float64(q))))
			}
			dst.SetRGBA(x, y, color.RGBA{mix(a.R, c.R, d.R, e.R), mix(a.G, c.G, d.G, e.G), mix(a.B, c.B, d.B, e.B), 255})
		}
	}
	return dst
}

type Encoded struct {
	Data []byte
	Ext  string
	Img  *image.RGBA
}

func original(src *image.RGBA) (Encoded, error) {
	var b bytes.Buffer
	err := png.Encode(&b, src)
	return Encoded{b.Bytes(), ".png", src}, err
}

// Candidate selection compares actual encoding sizes, not just dimensions.
// Usually the requested max edge and quality suffice. When the source PNG is
// unusually compact, try lower JPEG qualities and then conservative resize
// steps until a candidate genuinely reduces the number of bytes.
func compressed(src *image.RGBA, c Config) (Encoded, error) {
	c.sanitize()
	source, err := original(src)
	if err != nil {
		return Encoded{}, err
	}
	return compressedToBudget(src, c, len(source.Data))
}

func compressedToBudget(src *image.RGBA, c Config, budget int) (Encoded, error) {
	c.sanitize()
	if src.Bounds().Empty() {
		return Encoded{}, fmt.Errorf("empty screenshot")
	}
	edge := min(c.MaxEdge, max(src.Bounds().Dx(), src.Bounds().Dy()))
	initialEdge := edge
	// Do not shrink tiny screen content further simply to save a few bytes.
	floor := min(edge, 128)
	var smallest Encoded
	consider := func(e Encoded) {
		if len(smallest.Data) == 0 || len(e.Data) < len(smallest.Data) {
			smallest = e
		}
	}
	finish := func(e Encoded) (Encoded, error) {
		if e.Ext == ".jpg" {
			decoded, err := jpeg.Decode(bytes.NewReader(e.Data))
			if err != nil {
				return Encoded{}, err
			}
			e.Img = cloneRGBA(decoded)
		}
		return e, nil
	}
	for {
		im := resizeLimit(src, edge, edge)
		var p bytes.Buffer
		if err := png.Encode(&p, im); err != nil {
			return Encoded{}, err
		}
		best := Encoded{Data: p.Bytes(), Ext: ".png", Img: im}
		tryJPEG := func(q int) error {
			var j bytes.Buffer
			if err := jpeg.Encode(&j, im, &jpeg.Options{Quality: q}); err != nil {
				return err
			}
			if j.Len() < len(best.Data) {
				best = Encoded{Data: j.Bytes(), Ext: ".jpg", Img: im}
			}
			return nil
		}
		if err := tryJPEG(c.Quality); err != nil {
			return Encoded{}, err
		}
		consider(best)
		if len(best.Data) < budget {
			return finish(best)
		}
		// Keep the requested pixel dimensions whenever a modest quality
		// adjustment or stronger lossless PNG encoding will beat the original.
		var optimized bytes.Buffer
		encoder := png.Encoder{CompressionLevel: png.BestCompression}
		if err := encoder.Encode(&optimized, im); err != nil {
			return Encoded{}, err
		}
		if optimized.Len() < len(best.Data) {
			best = Encoded{Data: optimized.Bytes(), Ext: ".png", Img: im}
		}
		consider(best)
		if len(best.Data) < budget {
			return finish(best)
		}
		for q := c.Quality - 10; q >= 35; q -= 10 {
			if err := tryJPEG(q); err != nil {
				return Encoded{}, err
			}
			consider(best)
			if len(best.Data) < budget {
				return finish(best)
			}
		}
		if edge <= floor {
			break
		}
		edge = max(floor, edge*85/100)
		if edge >= initialEdge {
			break
		}
	}
	// A tiny or already highly optimized PNG may not have a smaller useful
	// encoding. Return the best bounded result, without touching original().
	return finish(smallest)
}
func prettySize(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.2f MB", float64(n)/(1024*1024))
}

type Mark struct {
	Text   string
	Kind   string
	Points []image.Point
	Color  color.RGBA
	Width  int
}

func dot(im *image.RGBA, p image.Point, c color.RGBA, r int) {
	r = max(1, r)
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			if x*x+y*y <= r*r && image.Pt(p.X+x, p.Y+y).In(im.Bounds()) {
				im.SetRGBA(p.X+x, p.Y+y, c)
			}
		}
	}
}
func line(im *image.RGBA, a, b image.Point, c color.RGBA, width int) {
	x, y := a.X, a.Y
	dx, dy := abs(b.X-x), -abs(b.Y-y)
	sx, sy := -1, -1
	if x < b.X {
		sx = 1
	}
	if y < b.Y {
		sy = 1
	}
	err := dx + dy
	for {
		dot(im, image.Pt(x, y), c, max(1, width/2))
		if x == b.X && y == b.Y {
			break
		}
		e := 2 * err
		if e >= dy {
			err += dy
			x += sx
		}
		if e <= dx {
			err += dx
			y += sy
		}
	}
}
func renderMarks(base *image.RGBA, marks []Mark) *image.RGBA {
	out := cloneRGBA(base)
	for _, m := range marks {
		if isPrivacyMask(m) {
			continue
		}
		if (m.Kind == "text" || m.Kind == "number") && len(m.Points) > 0 {
			renderTextMark(out, m)
			continue
		}
		if len(m.Points) < 2 {
			continue
		}
		a, b := m.Points[0], m.Points[len(m.Points)-1]
		w := max(2, m.Width)
		switch m.Kind {
		case "rect":
			r := box(a, b)
			p1, p2, p3, p4 := r.Min, image.Pt(r.Max.X, r.Min.Y), r.Max, image.Pt(r.Min.X, r.Max.Y)
			line(out, p1, p2, m.Color, w)
			line(out, p2, p3, m.Color, w)
			line(out, p3, p4, m.Color, w)
			line(out, p4, p1, m.Color, w)
		case "arrow":
			line(out, a, b, m.Color, w)
			ang := math.Atan2(float64(b.Y-a.Y), float64(b.X-a.X))
			length := float64(max(12, 4*w))
			for _, theta := range []float64{ang + .60, ang - .60} {
				q := image.Pt(b.X-int(length*math.Cos(theta)), b.Y-int(length*math.Sin(theta)))
				line(out, b, q, m.Color, w)
			}
		default:
			for i := 1; i < len(m.Points); i++ {
				line(out, m.Points[i-1], m.Points[i], m.Color, w)
			}
		}
	}
	// Masks are rendered last, regardless of annotation order.
	for _, m := range marks {
		if isPrivacyMask(m) {
			renderPrivacyMask(out, m)
		}
	}
	return out
}
func palFrame(src image.Image) *image.Paletted {
	im := resizeLimit(src, 960, 640)
	p := image.NewPaletted(im.Bounds(), palette.Plan9)
	draw.FloydSteinberg.Draw(p, p.Bounds(), im, image.Point{})
	return p
}
func gifBytes(frames []*image.Paletted, delay int) ([]byte, error) {
	if len(frames) == 0 {
		return nil, fmt.Errorf("no frames")
	}
	g := &gif.GIF{Image: frames, Delay: make([]int, len(frames)), LoopCount: 0, Disposal: make([]byte, len(frames))}
	for i := range frames {
		g.Delay[i] = max(2, delay)
		g.Disposal[i] = gif.DisposalNone
	}
	var b bytes.Buffer
	err := gif.EncodeAll(&b, g)
	return b.Bytes(), err
}

// Device-independent bitmap for Windows apps that don't recognize encoded clipboard formats.
func dib(src *image.RGBA) []byte {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	out := make([]byte, 40+w*h*4)
	binary.LittleEndian.PutUint32(out[0:], 40)
	binary.LittleEndian.PutUint32(out[4:], uint32(w))
	binary.LittleEndian.PutUint32(out[8:], uint32(h))
	binary.LittleEndian.PutUint16(out[12:], 1)
	binary.LittleEndian.PutUint16(out[14:], 32)
	binary.LittleEndian.PutUint32(out[20:], uint32(w*h*4))
	writeBGRA(out[40:], src, false)
	return out
}

// Windows DIB memory is B,G,R,X. Capture alpha is undefined; force it
// opaque so valid colored pixels can never become transparent during preview.
// Top-down storage makes the first scanline correspond to the upper edge.
func rgbaFromBGRA(raw []byte, w, h int, topDown bool) (*image.RGBA, error) {
	if w <= 0 || h <= 0 || int64(w)*int64(h) > 32000000 || len(raw) != w*h*4 {
		return nil, fmt.Errorf("invalid BGRA surface")
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := y
		if !topDown {
			sy = h - 1 - y
		}
		for x := 0; x < w; x++ {
			s := (sy*w + x) * 4
			t := y*out.Stride + x*4
			out.Pix[t], out.Pix[t+1], out.Pix[t+2], out.Pix[t+3] = raw[s+2], raw[s+1], raw[s], 255
		}
	}
	return out, nil
}
func writeBGRA(raw []byte, im *image.RGBA, topDown bool) {
	b := im.Bounds()
	w, h := b.Dx(), b.Dy()
	for y := 0; y < h; y++ {
		dy := y
		if !topDown {
			dy = h - 1 - y
		}
		for x := 0; x < w; x++ {
			c := im.RGBAAt(b.Min.X+x, b.Min.Y+y)
			j := (dy*w + x) * 4
			raw[j], raw[j+1], raw[j+2], raw[j+3] = c.B, c.G, c.R, 255
		}
	}
}

// A mixed-DPI overlay may have client dimensions different from the captured
// physical bitmap. Convert the drag bounds before cropping the frozen image.
func mapSelection(r, clientBounds, bitmapBounds image.Rectangle) image.Rectangle {
	r = r.Intersect(clientBounds)
	if r.Empty() || clientBounds.Empty() || bitmapBounds.Empty() {
		return image.Rectangle{}
	}
	x := func(v int) int {
		return bitmapBounds.Min.X + (v-clientBounds.Min.X)*bitmapBounds.Dx()/clientBounds.Dx()
	}
	y := func(v int) int {
		return bitmapBounds.Min.Y + (v-clientBounds.Min.Y)*bitmapBounds.Dy()/clientBounds.Dy()
	}
	return image.Rect(x(r.Min.X), y(r.Min.Y), x(r.Max.X), y(r.Max.Y)).Intersect(bitmapBounds)
}

// Used only to decide whether a second capture path is worthwhile. Uniform
// color is legitimate (for example a white document), so never reject it.
func uniformImage(im *image.RGBA) bool {
	if im == nil || im.Bounds().Empty() {
		return true
	}
	p := im.Pix
	for j := 4; j+3 < len(p); j += 4 {
		if p[j] != p[0] || p[j+1] != p[1] || p[j+2] != p[2] {
			return false
		}
	}
	return true
}
