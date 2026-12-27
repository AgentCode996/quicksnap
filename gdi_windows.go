package main

import (
	"fmt"
	"image"
	"runtime"
	"unsafe"
)

const ropCopy = 0x00CC0020
const captureLayered = 0x40000000

// An owned 32-bit top-down DIBSection. The DC/bitmap and raw pixels are
// acquired from GDI, never a Go-managed pointer handed to an async operation.
type gdiSurface struct {
	dc, bmp, old, bits uintptr
	w, h               int
}

func newSurface(ref uintptr, w, h int) (*gdiSurface, error) {
	if w <= 0 || h <= 0 || int64(w)*int64(h) > 32000000 {
		return nil, fmt.Errorf("屏幕尺寸异常")
	}
	s := &gdiSurface{w: w, h: h}
	s.dc = call(g, "CreateCompatibleDC", ref)
	if s.dc == 0 {
		return nil, fmt.Errorf("无法创建 GDI 画布")
	}
	info := bitmapinfo{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32, ImageSize: uint32(w * h * 4)}
	s.bmp = call(g, "CreateDIBSection", ref, ptr(&info), 0, ptr(&s.bits), 0, 0)
	if s.bmp == 0 || s.bits == 0 {
		s.close()
		return nil, fmt.Errorf("无法创建 GDI 位图")
	}
	s.old = call(g, "SelectObject", s.dc, s.bmp)
	if s.old == 0 || s.old == ^uintptr(0) {
		s.close()
		return nil, fmt.Errorf("无法选择 GDI 位图")
	}
	return s, nil
}
func (s *gdiSurface) pixels() []byte { return unsafe.Slice((*byte)(unsafe.Pointer(s.bits)), s.w*s.h*4) }
func (s *gdiSurface) close() {
	if s == nil {
		return
	}
	if s.dc != 0 && s.old != 0 && s.old != ^uintptr(0) {
		call(g, "SelectObject", s.dc, s.old)
	}
	if s.bmp != 0 {
		call(g, "DeleteObject", s.bmp)
	}
	if s.dc != 0 {
		call(g, "DeleteDC", s.dc)
	}
	s.dc = 0
	s.bmp = 0
	s.old = 0
	s.bits = 0
}
func surfaceImage(ref uintptr, im *image.RGBA) (*gdiSurface, error) {
	s, e := newSurface(ref, im.Bounds().Dx(), im.Bounds().Dy())
	if e != nil {
		return nil, e
	}
	writeBGRA(s.pixels(), im, true)
	return s, nil
}
func (s *gdiSurface) rgba() (*image.RGBA, error) {
	call(g, "GdiFlush")
	return rgbaFromBGRA(s.pixels(), s.w, s.h, true)
}

// Capture only the specified DC and region; tests pass a synthetic memory DC.
func captureFromDC(dc uintptr, r image.Rectangle, layered bool) (*image.RGBA, error) {
	s, e := newSurface(dc, r.Dx(), r.Dy())
	if e != nil {
		return nil, e
	}
	defer s.close()
	rop := uintptr(ropCopy)
	if layered {
		rop |= captureLayered
	}
	if call(g, "BitBlt", s.dc, 0, 0, i(r.Dx()), i(r.Dy()), dc, i(r.Min.X), i(r.Min.Y), rop) == 0 {
		return nil, fmt.Errorf("GDI BitBlt 抓屏失败")
	}
	return s.rgba()
}

// Blit an already captured surface. Prefer compatible DC-to-DC blit, then
// top-down DIB transfer to handle differing display devices, DPI and drivers.
// Every return value is checked; callers never silently leave a blank window.
func (s *gdiSurface) draw(dc uintptr, r image.Rectangle) bool {
	if s == nil || s.dc == 0 || dc == 0 || r.Empty() {
		return false
	}
	call(g, "GdiFlush")
	if r.Dx() == s.w && r.Dy() == s.h {
		if call(g, "BitBlt", dc, i(r.Min.X), i(r.Min.Y), i(r.Dx()), i(r.Dy()), s.dc, 0, 0, ropCopy) != 0 {
			return true
		}
	} else {
		call(g, "SetStretchBltMode", dc, 3)
		if call(g, "StretchBlt", dc, i(r.Min.X), i(r.Min.Y), i(r.Dx()), i(r.Dy()), s.dc, 0, 0, i(s.w), i(s.h), ropCopy) != 0 {
			return true
		}
	}
	info := bitmapinfo{Size: 40, Width: int32(s.w), Height: -int32(s.h), Planes: 1, BitCount: 32, ImageSize: uint32(s.w * s.h * 4)}
	if r.Dx() == s.w && r.Dy() == s.h {
		if call(g, "SetDIBitsToDevice", dc, i(r.Min.X), i(r.Min.Y), i(s.w), i(s.h), 0, 0, 0, i(s.h), s.bits, ptr(&info), 0) != 0 {
			return true
		}
	}
	call(g, "SetStretchBltMode", dc, 3)
	n := int32(call(g, "StretchDIBits", dc, i(r.Min.X), i(r.Min.Y), i(r.Dx()), i(r.Dy()), 0, 0, i(s.w), i(s.h), s.bits, ptr(&info), 0, ropCopy))
	runtime.KeepAlive(s)
	return n != 0 && n != -1
}
func capture(r image.Rectangle) (*image.RGBA, error) {
	if r.Empty() || int64(r.Dx())*int64(r.Dy()) > 32000000 {
		return nil, fmt.Errorf("屏幕尺寸异常")
	}
	dc := call(u, "GetDC", 0)
	if dc == 0 {
		return nil, fmt.Errorf("无法访问屏幕")
	}
	defer call(u, "ReleaseDC", 0, dc)
	primary, err := captureFromDC(dc, r, true)
	if err == nil && !uniformImage(primary) {
		return primary, nil
	}
	// CAPTUREBLT can be unsupported on some graphics drivers. Retain a normal
	// screen capture only when it succeeds and improves a blank/uniform result.
	fallback, e := captureFromDC(dc, r, false)
	if e == nil && (err != nil || !uniformImage(fallback)) {
		return fallback, nil
	}
	// The DISPLAY DC is independently obtained and may work on a different path.
	display := call(g, "CreateDCW", w("DISPLAY"), 0, 0, 0)
	if display != 0 {
		defer call(g, "DeleteDC", display)
		alternative, e2 := captureFromDC(display, r, false)
		if e2 == nil && (err != nil || !uniformImage(alternative)) {
			return alternative, nil
		}
	}
	if err == nil {
		return primary, nil
	}
	if e == nil {
		return fallback, nil
	}
	return nil, fmt.Errorf("无法截取桌面：GDI 驱动未返回可用画面")
}

// The visible paint DC is never used for background fills, annotations, or
// individual controls. One completed off-screen frame is presented to it.
func composeFrame(back *gdiSurface, target uintptr, draw func(uintptr)) bool {
	if back == nil || target == 0 {
		return false
	}
	draw(back.dc)
	call(g, "GdiFlush")
	return back.draw(target, image.Rect(0, 0, back.w, back.h))
}
