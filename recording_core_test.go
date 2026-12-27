package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestRecordingSpoolLongGIF(t *testing.T) {
	s, e := newRecordingSpool(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.discard()
	for i := 0; i < 86; i++ {
		im := image.NewRGBA(image.Rect(0, 0, 13, 9))
		for y := 0; y < 9; y++ {
			for x := 0; x < 13; x++ {
				im.Set(x, y, color.RGBA{uint8(i * 2), uint8(x * 11), uint8(y * 20), 255})
			}
		}
		if e = s.appendFrame(im, time.Duration(i)*200*time.Millisecond); e != nil {
			t.Fatal(e)
		}
	}
	s.stop(18 * time.Second)
	var b bytes.Buffer
	if e = s.encodeGIF(&b); e != nil {
		t.Fatal(e)
	}
	g, e := gif.DecodeAll(bytes.NewReader(b.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	if len(g.Image) != 86 || g.Config.Width != 13 || g.Config.Height != 9 || g.Delay[0] != 20 || g.Delay[85] != 100 {
		t.Fatalf("invalid GIF %d %v", len(g.Image), g.Delay)
	}
	if g.Image[0].At(4, 4) == g.Image[85].At(4, 4) {
		t.Fatal("recording not animated")
	}
	p, e := s.concatManifest()
	if e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(p)
	if e != nil || !bytes.Contains(data, []byte("frame000000085.png")) {
		t.Fatalf("manifest %v", e)
	}
	s.discard()
	if _, e = os.Stat(s.dir); !os.IsNotExist(e) {
		t.Fatal("spool not removed")
	}
}
func TestRecordingMP4Synthetic(t *testing.T) {
	var ff, probe string
	var e error
	if archive := os.Getenv("QUICKSNAP_TEST_FFMPEG_ARCHIVE"); archive != "" {
		// Test-only explicit path. Verify the exact pinned archive before executing
		// any Windows binary. No download or desktop capture in this test.
		dir := t.TempDir()
		var cleanup func()
		ff, cleanup, e = prepareVerifiedFFmpegFile(archive, dir, ffmpegArchiveSHA)
		if e != nil {
			t.Fatal(e)
		}
		defer cleanup()
		f, z, err := verifiedFFmpegZip(archive, ffmpegArchiveSHA)
		if err != nil {
			t.Fatal(err)
		}
		probe = filepath.Join(filepath.Dir(ff), "ffprobe.exe")
		err = extractFFmpegMember(z, "ffmpeg-"+ffmpegVersion+"-essentials_build/bin/ffprobe.exe", probe, ffmpegExeLimit)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if err = verifyComponentFile(probe, ffprobeExeSHA, ffprobeExeSize); err != nil {
			t.Fatal(err)
		}
		if err = checkFFmpegPE(probe); err != nil {
			t.Fatal(err)
		}
	} else {
		ff, e = exec.LookPath("ffmpeg")
		if e != nil {
			t.Skip("ffmpeg unavailable")
		}
		probe, e = exec.LookPath("ffprobe")
		if e != nil {
			t.Skip("ffprobe unavailable")
		}
	}

	s, e := newRecordingSpool(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.discard()
	for i := 0; i < 5; i++ {
		im := image.NewRGBA(image.Rect(0, 0, 19, 13))
		for y := 0; y < 13; y++ {
			for x := 0; x < 19; x++ {
				im.Set(x, y, color.RGBA{uint8(i * 50), uint8(x * 12), uint8(y * 18), 255})
			}
		}
		if e = s.appendFrame(im, time.Duration(i)*200*time.Millisecond); e != nil {
			t.Fatal(e)
		}
	}
	s.stop(time.Second)
	p, e := s.concatManifest()
	if e != nil {
		t.Fatal(e)
	}
	out := filepath.Join(t.TempDir(), "synthetic.mp4")
	if b, e := exec.Command(ff, recordingMP4Args(p, out)...).CombinedOutput(); e != nil {
		t.Fatalf("%v: %s", e, b)
	}
	if b, e := exec.Command(probe, "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=codec_name,width,height", "-of", "csv=p=0", out).CombinedOutput(); e != nil || !bytes.Contains(b, []byte("h264,20,14")) {
		t.Fatalf("invalid mp4 %v %s", e, b)
	}
}

func TestRecordingResizeCanvas(t *testing.T) {
	s, e := newRecordingSpool(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.discard()
	for i, r := range []image.Rectangle{image.Rect(0, 0, 200, 100), image.Rect(0, 0, 100, 200), image.Rect(0, 0, 13, 9)} {
		im := image.NewRGBA(r)
		if e = s.appendFrame(im, time.Duration(i)*time.Second); e != nil {
			t.Fatal(e)
		}
	}
	s.stop(3 * time.Second)
	for i := 0; i < 3; i++ {
		im, e := s.readFrame(i)
		if e != nil || im.Bounds().Dx() != 200 || im.Bounds().Dy() != 100 {
			t.Fatalf("unstable frame dimensions: %v", e)
		}
	}
	var b bytes.Buffer
	if e = s.encodeGIF(&b); e != nil {
		t.Fatal(e)
	}
	g, e := gif.DecodeAll(bytes.NewReader(b.Bytes()))
	if e != nil || len(g.Image) != 3 {
		t.Fatalf("GIF resize failed: %v", e)
	}
}
