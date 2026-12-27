package main

import (
	"image"
	"image/color"
	"image/color/palette"
	"math"
	"time"
)

type recordingPreferences struct {
	Format             string
	Resolution         string
	Width, Height, FPS int
	Quality            string
}

func defaultRecordingPreferences() recordingPreferences {
	return recordingPreferences{"gif", "light", 1920, 1080, 5, "balanced"}
}
func (p recordingPreferences) normalized() recordingPreferences {
	if p.Format != "gif" && p.Format != "mp4" {
		p.Format = "gif"
	}
	switch p.Resolution {
	case "light", "original", "480p", "720p", "1080p", "custom":
	default:
		p.Resolution = "light"
	}
	if p.Width < 16 || p.Width > 4096 {
		p.Width = 1920
	}
	if p.Height < 16 || p.Height > 4096 {
		p.Height = 1080
	}
	switch p.FPS {
	case 5, 10, 15, 24, 30, 60:
	default:
		p.FPS = 5
	}
	switch p.Quality {
	case "small", "balanced", "high":
	default:
		p.Quality = "balanced"
	}
	return p
}
func (p recordingPreferences) frameBounds(src image.Rectangle) (int, int) {
	p = p.normalized()
	w, h := 960, 640
	switch p.Resolution {
	case "original":
		w, h = 4096, 4096
	case "480p":
		w, h = 854, 480
	case "720p":
		w, h = 1280, 720
	case "1080p":
		w, h = 1920, 1080
	case "custom":
		w, h = p.Width, p.Height
	}
	if src.Dy() > src.Dx() && p.Resolution != "custom" {
		w, h = h, w
	}
	if src.Empty() {
		return 1, 1
	}
	ratio := math.Min(1, math.Min(float64(w)/float64(src.Dx()), float64(h)/float64(src.Dy())))
	// Limit one output canvas to 8.3 megapixels (approximately 4K).
	ratio = math.Min(ratio, math.Sqrt(float64(3840*2160)/float64(src.Dx())/float64(src.Dy())))
	return max(1, int(float64(src.Dx())*ratio)), max(1, int(float64(src.Dy())*ratio))
}
func (p recordingPreferences) timerMillis() uintptr {
	return uintptr((1000 + p.normalized().FPS - 1) / p.normalized().FPS)
}
func (p recordingPreferences) crf() string {
	switch p.Quality {
	case "small":
		return "30"
	case "high":
		return "18"
	default:
		return "23"
	}
}
func (p recordingPreferences) gifPalette() (color.Palette, int) {
	if p.Quality == "high" {
		return palette.Plan9, 8
	}
	r, g, b := 4, 8, 4
	bits := 7
	if p.Quality == "small" {
		r, g, b, bits = 4, 4, 4, 6
	}
	pal := make(color.Palette, 0, r*g*b)
	for i := 0; i < r; i++ {
		for j := 0; j < g; j++ {
			for k := 0; k < b; k++ {
				pal = append(pal, color.RGBA{uint8(i * 255 / (r - 1)), uint8(j * 255 / (g - 1)), uint8(k * 255 / (b - 1)), 255})
			}
		}
	}
	return pal, bits
}
func measuredFPS(frames int, elapsed time.Duration) float64 {
	if frames <= 0 || elapsed <= 0 {
		return 0
	}
	return float64(frames) / elapsed.Seconds()
}
