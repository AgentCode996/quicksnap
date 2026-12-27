package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRecordingPreferencesDimensions(t *testing.T) {
	p := defaultRecordingPreferences()
	for _, c := range []struct {
		size string
		src  image.Rectangle
		w, h int
	}{{"light", image.Rect(0, 0, 1920, 1080), 960, 540}, {"720p", image.Rect(0, 0, 1920, 1080), 1280, 720}, {"original", image.Rect(0, 0, 1920, 1080), 1920, 1080}, {"480p", image.Rect(0, 0, 1080, 1920), 480, 853}, {"custom", image.Rect(0, 0, 1920, 1080), 800, 450}} {
		p.Resolution = c.size
		p.Width = 800
		p.Height = 600
		w, h := p.frameBounds(c.src)
		if w != c.w || h != c.h {
			t.Fatalf("%s got %dx%d want %dx%d", c.size, w, h, c.w, c.h)
		}
	}
	p.Resolution = "original"
	w, h := p.frameBounds(image.Rect(0, 0, 8000, 8000))
	if w*h > 3840*2160 || w > 4096 || h > 4096 {
		t.Fatal("unsafe dimensions")
	}
	if measuredFPS(18, time.Second) != 18 {
		t.Fatal("incorrect actual rate")
	}
}
func TestRecordingPreferencesGIFAndVFR(t *testing.T) {
	p := defaultRecordingPreferences()
	p.Resolution = "custom"
	p.Width = 16
	p.Height = 16
	p.FPS = 60
	p.Quality = "small"
	s, e := newRecordingSpoolWithPreferences(t.TempDir(), p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.discard()
	for i := 0; i < 60; i++ {
		im := image.NewRGBA(image.Rect(0, 0, 32, 32))
		im.Set(0, 0, color.RGBA{uint8(i), 0, 0, 255})
		if e = s.appendFrame(im, time.Duration(i)*time.Second/60); e != nil {
			t.Fatal(e)
		}
	}
	s.stop(time.Second)
	var b bytes.Buffer
	if e = s.encodeGIF(&b); e != nil {
		t.Fatal(e)
	}
	g, e := gif.DecodeAll(bytes.NewReader(b.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	total := 0
	for _, d := range g.Delay {
		total += d
	}
	if len(g.Image) != 60 || total != 100 || g.Config.Width != 16 || g.Config.Height != 16 || len(g.Image[0].Palette) != 64 {
		t.Fatalf("GIF frames=%d ticks=%d dim=%v palette=%d", len(g.Image), total, g.Config, len(g.Image[0].Palette))
	}
	ff, e := exec.LookPath("ffmpeg")
	if e != nil {
		t.Skip("cloud FFmpeg unavailable")
	}
	probe, e := exec.LookPath("ffprobe")
	if e != nil {
		t.Skip("ffprobe unavailable")
	}
	m, e := s.concatManifest()
	if e != nil {
		t.Fatal(e)
	}
	out := filepath.Join(t.TempDir(), "vfr.mp4")
	if b, e := exec.Command(ff, recordingMP4ArgsWithPreferences(m, out, p)...).CombinedOutput(); e != nil {
		t.Fatalf("encode: %v %s", e, b)
	}
	b2, e := exec.Command(probe, "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height,nb_frames,duration", "-of", "csv=p=0", out).CombinedOutput()
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("ffprobe: %s", b2)
	fields := strings.Split(strings.TrimSpace(string(b2)), ",")
	if len(fields) != 4 || fields[0] != "16" || fields[1] != "16" {
		t.Fatalf("bad dimensions %s", b2)
	}
	duration, _ := strconv.ParseFloat(fields[2], 64)
	frames, _ := strconv.Atoi(fields[3])
	if duration < 0.95 || duration > 1.05 || frames < 60 || frames > 61 {
		t.Fatalf("unexpected real VFR duration/frames: %s", b2)
	}
}
