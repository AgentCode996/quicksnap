package main

import (
	"bufio"
	"bytes"
	"compress/lzw"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"

	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const recordingReserve = uint64(512 << 20)
const recordingFPS = 5

// One frame at a time on disk. Only this run's randomly generated directory is removed.
type recordingSpool struct {
	dir           string
	times         *os.File
	count         int
	width, height int
	end           time.Duration
	preferences   recordingPreferences
}

func newRecordingSpool(root string) (*recordingSpool, error) {
	return newRecordingSpoolWithPreferences(root, defaultRecordingPreferences())
}
func newRecordingSpoolWithPreferences(root string, pref recordingPreferences) (*recordingSpool, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	d, err := os.MkdirTemp(root, "recording-")
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(d, "times.txt"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		os.RemoveAll(d)
		return nil, err
	}
	return &recordingSpool{dir: d, times: f, preferences: pref.normalized()}, nil
}
func (s *recordingSpool) discard() {
	if s == nil {
		return
	}
	if s.times != nil {
		s.times.Close()
		s.times = nil
	}
	os.RemoveAll(s.dir)
}
func (s *recordingSpool) name(index int) string { return fmt.Sprintf("frame%09d.png", index) }
func (s *recordingSpool) appendFrame(im image.Image, elapsed time.Duration) error {
	if s.times == nil {
		return fmt.Errorf("recording is stopped")
	}
	if im == nil || im.Bounds().Empty() {
		return fmt.Errorf("录制画面为空")
	}
	p := filepath.Join(s.dir, s.name(s.count))
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	w, h := s.preferences.frameBounds(im.Bounds())
	scaled := resizeLimit(im, w, h)
	if s.count == 0 {
		s.width, s.height = scaled.Bounds().Dx(), scaled.Bounds().Dy()
	}
	if scaled.Bounds().Dx() != s.width || scaled.Bounds().Dy() != s.height {
		// Keep the original video canvas dimensions when a locked window is resized.
		scaled = resizeLimit(im, s.width, s.height)
		canvas := image.NewRGBA(image.Rect(0, 0, s.width, s.height))
		draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: color.RGBA{R: 24, G: 28, B: 34, A: 255}}, image.Point{}, draw.Src)
		offset := image.Pt((s.width-scaled.Bounds().Dx())/2, (s.height-scaled.Bounds().Dy())/2)
		draw.Draw(canvas, scaled.Bounds().Add(offset), scaled, scaled.Bounds().Min, draw.Src)
		scaled = canvas
	}
	err = encoder.Encode(f, scaled)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(p)
		return err
	}
	if _, err = fmt.Fprintln(s.times, elapsed.Milliseconds()); err != nil {
		os.Remove(p)
		return err
	}
	s.count++
	return nil
}
func (s *recordingSpool) stop(elapsed time.Duration) {
	s.end = elapsed
	if s.times != nil {
		s.times.Close()
		s.times = nil
	}
}

// Iterate timings using two adjacent values; no duration or frame list in memory.
func (s *recordingSpool) eachFrame(fn func(int, time.Duration) error) error {
	if s.count == 0 {
		return fmt.Errorf("没有可保存的录制画面")
	}
	f, err := os.Open(filepath.Join(s.dir, "times.txt"))
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	next := func() (time.Duration, error) {
		if !sc.Scan() {
			if sc.Err() != nil {
				return 0, sc.Err()
			}
			return 0, io.ErrUnexpectedEOF
		}
		n, e := strconv.ParseInt(sc.Text(), 10, 64)
		return time.Duration(n) * time.Millisecond, e
	}
	prev, err := next()
	if err != nil {
		return err
	}
	for i := 0; i < s.count; i++ {
		t := s.end
		if i+1 < s.count {
			t, err = next()
			if err != nil {
				return err
			}
		}
		delay := t - prev
		if delay < time.Millisecond {
			delay = time.Millisecond
		}
		if err = fn(i, delay); err != nil {
			return err
		}
		prev = t
	}
	return nil
}
func (s *recordingSpool) readFrame(i int) (image.Image, error) {
	f, e := os.Open(filepath.Join(s.dir, s.name(i)))
	if e != nil {
		return nil, e
	}
	defer f.Close()
	return png.Decode(f)
}

// GIF data sub-blocks are limited to 255 bytes. Keep only one block in memory.
type gifBlocks struct {
	w io.Writer
	b [255]byte
	n int
}

func (b *gifBlocks) flush() error {
	if b.n == 0 {
		return nil
	}
	if _, e := b.w.Write([]byte{byte(b.n)}); e != nil {
		return e
	}
	if _, e := b.w.Write(b.b[:b.n]); e != nil {
		return e
	}
	b.n = 0
	return nil
}
func (b *gifBlocks) Write(p []byte) (int, error) {
	n := 0
	for len(p) > 0 {
		m := copy(b.b[b.n:], p)
		b.n += m
		n += m
		p = p[m:]
		if b.n == len(b.b) {
			if e := b.flush(); e != nil {
				return n, e
			}
		}
	}
	return n, nil
}
func (s *recordingSpool) encodeGIF(w io.Writer) error {
	if s.count == 0 {
		return fmt.Errorf("没有可保存的录制画面")
	}
	im, e := s.readFrame(0)
	if e != nil {
		return e
	}
	width, height := im.Bounds().Dx(), im.Bounds().Dy()
	b := new(bytes.Buffer)
	b.WriteString("GIF89a")
	binary.Write(b, binary.LittleEndian, uint16(width))
	binary.Write(b, binary.LittleEndian, uint16(height))
	pal, bits := s.preferences.gifPalette()
	b.Write([]byte{byte(0xf0 | bits - 1), 0, 0})
	for _, c := range pal {
		r, g, v, _ := c.RGBA()
		b.Write([]byte{byte(r >> 8), byte(g >> 8), byte(v >> 8)})
	}
	b.Write([]byte{0x21, 0xff, 0x0b})
	b.WriteString("NETSCAPE2.0")
	b.Write([]byte{3, 1, 0, 0, 0}) // repeat indefinitely
	if _, e = w.Write(b.Bytes()); e != nil {
		return e
	}
	var gifElapsed time.Duration
	var gifTicks int64
	e = s.eachFrame(func(i int, d time.Duration) error {
		src, err := s.readFrame(i)
		if err != nil {
			return err
		}
		p := image.NewPaletted(src.Bounds(), pal)
		draw.FloydSteinberg.Draw(p, p.Bounds(), src, src.Bounds().Min)
		if p.Bounds().Dx() != width || p.Bounds().Dy() != height {
			return fmt.Errorf("recording frame dimensions changed")
		}
		gifElapsed += d
		targetTicks := int64((gifElapsed + 5*time.Millisecond) / (10 * time.Millisecond))
		ticks := targetTicks - gifTicks
		if ticks < 1 {
			ticks = 1
		}
		gifTicks += ticks
		for ticks > 0 {
			delay := ticks
			if delay > 65535 {
				delay = 65535
			}
			ticks -= delay
			var ctl [18]byte
			copy(ctl[:], []byte{0x21, 0xf9, 4, 4, 0, 0, 0, 0, 0x2c})
			binary.LittleEndian.PutUint16(ctl[4:], uint16(delay))
			binary.LittleEndian.PutUint16(ctl[13:], uint16(width))
			binary.LittleEndian.PutUint16(ctl[15:], uint16(height))
			if _, err = w.Write(ctl[:]); err != nil {
				return err
			}
			if _, err = w.Write([]byte{byte(bits)}); err != nil {
				return err
			}
			blocks := &gifBlocks{w: w}
			l := lzw.NewWriter(blocks, lzw.LSB, bits)
			for y := 0; y < height; y++ {
				if _, err = l.Write(p.Pix[y*p.Stride : y*p.Stride+width]); err != nil {
					l.Close()
					return err
				}
			}
			if err = l.Close(); err != nil {
				return err
			}
			if err = blocks.flush(); err != nil {
				return err
			}
			if _, err = w.Write([]byte{0}); err != nil {
				return err
			}
		}
		return nil
	})
	if e != nil {
		return e
	}
	_, e = w.Write([]byte{0x3b})
	return e
}

// FFmpeg concat demuxer. Only relative, application-generated names are accepted.
func (s *recordingSpool) concatManifest() (string, error) {
	p := filepath.Join(s.dir, "frames.ffconcat")
	f, e := os.Create(p)
	if e != nil {
		return "", e
	}
	_, e = fmt.Fprintln(f, "ffconcat version 1.0")
	if e == nil {
		e = s.eachFrame(func(i int, d time.Duration) error {
			_, err := fmt.Fprintf(f, "file '%s'\noption framerate 1000\nduration %.3f\n", s.name(i), d.Seconds())
			return err
		})
	}
	if e == nil {
		_, e = fmt.Fprintf(f, "file '%s'\noption framerate 1000\n", s.name(s.count-1))
	}
	if ce := f.Close(); e == nil {
		e = ce
	}
	return p, e
}
func recordingMP4Args(manifest, output string) []string {
	return recordingMP4ArgsWithPreferences(manifest, output, defaultRecordingPreferences())
}
func recordingMP4ArgsWithPreferences(manifest, output string, pref recordingPreferences) []string {
	return []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-f", "concat", "-safe", "0", "-protocol_whitelist", "file", "-i", manifest, "-vf", "pad=ceil(iw/2)*2:ceil(ih/2)*2", "-fps_mode", "vfr", "-enc_time_base", "1:1000", "-video_track_timescale", "1000", "-an", "-c:v", "libx264", "-preset", "veryfast", "-crf", pref.crf(), "-threads", "2", "-pix_fmt", "yuv420p", "-movflags", "+faststart", output}
}
