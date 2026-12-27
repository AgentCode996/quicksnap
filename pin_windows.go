package main

import (
	"fmt"
	"image"
	"syscall"
	"unsafe"
)

const pinClass = "QuickSnap.Pin"

var pinnedWindows = map[uintptr]*gdiSurface{}
var pinRegistered bool
var pinProc = syscall.NewCallback(pinWndProc)

func pinFinalFromEditor() {
	if busy || active != nil || annotationDialog != 0 {
		return
	}
	if len(pinnedWindows) >= maxPinCount {
		msg("最多同时保留4张贴图，请先关闭一张。")
		return
	}
	final, e := canonicalExportImage()
	if e != nil {
		msg(e.Error())
		return
	}
	selection := physicalSelection
	if selection.Empty() {
		var rr rect
		if call(u, "GetWindowRect", editor, ptr(&rr)) != 0 {
			selection = image.Rect(int(rr.L), int(rr.T), int(rr.R), int(rr.B))
		}
	}
	work := selectedWorkArea(selection)
	h, e := openPinWindow(final, work)
	if e != nil {
		msg("无法贴图：" + e.Error())
		return
	}
	if h != 0 {
		state("已贴图 · 可拖动，Esc 或标题栏关闭")
	}
}

// The caller must supply a canonical final bitmap. Only a bounded display copy
// is retained by the independent floating window, never the source image.
func openPinWindow(final *image.RGBA, work image.Rectangle) (uintptr, error) {
	if len(pinnedWindows) >= maxPinCount {
		return 0, fmt.Errorf("贴图数量已达上限")
	}
	im := preparePinImage(final, work)
	if im == nil {
		return 0, fmt.Errorf("贴图尺寸无效")
	}
	surf, e := surfaceImage(0, im)
	if e != nil {
		return 0, e
	}
	if !pinRegistered {
		name, _ := syscall.UTF16PtrFromString(pinClass)
		cls := wc{Size: uint32(unsafe.Sizeof(wc{})), Proc: pinProc, Instance: instance, Cursor: call(u, "LoadCursorW", 0, 32512), Class: name}
		if call(u, "RegisterClassExW", ptr(&cls)) == 0 {
			surf.close()
			return 0, fmt.Errorf("无法注册贴图窗口")
		}
		pinRegistered = true
	}
	style := uintptr(0x00C80000) // caption + system menu, non-resizable
	ex := uintptr(0x88)          // topmost and tool window
	rr := rect{R: int32(im.Bounds().Dx()), B: int32(im.Bounds().Dy())}
	if call(u, "AdjustWindowRectEx", ptr(&rr), 0x00C80000, 0, ex) == 0 {
		surf.close()
		return 0, fmt.Errorf("无法计算贴图边框")
	}
	width, height := int(rr.R-rr.L), int(rr.B-rr.T)
	shift := len(pinnedWindows) * 24
	x := max(work.Min.X, min(work.Min.X+(work.Dx()-width)/2+shift, work.Max.X-width))
	y := max(work.Min.Y, min(work.Min.Y+(work.Dy()-height)/2+shift, work.Max.Y-height))
	h := window(pinClass, "QuickSnap · 贴图（Esc关闭）", style, ex, x, y, width, height)
	if h == 0 {
		surf.close()
		return 0, fmt.Errorf("无法创建贴图窗口")
	}
	pinnedWindows[h] = surf
	if call(u, "SetWindowPos", h, ^uintptr(0), 0, 0, 0, 0, 0x0043) == 0 {
		call(u, "DestroyWindow", h)
		return 0, fmt.Errorf("无法设置置顶贴图")
	}
	call(u, "ShowWindow", h, 5)
	call(u, "SetForegroundWindow", h)
	call(u, "RedrawWindow", h, 0, 0, 0x101)
	return h, nil
}
func closeAllPins() {
	for h := range pinnedWindows {
		call(u, "DestroyWindow", h)
	}
}
func pinWndProc(h uintptr, m uint32, wp, lp uintptr) uintptr {
	switch m {
	case 0x000f:
		var ps paint
		dc := call(u, "BeginPaint", h, ptr(&ps))
		r := client(h)
		if s := pinnedWindows[h]; s != nil && !r.Empty() {
			if !s.draw(dc, r) {
				fill(dc, r, rgb(25, 30, 38))
			}
		} else {
			fill(dc, r, rgb(25, 30, 38))
		}
		call(u, "EndPaint", h, ptr(&ps))
		return 0
	case 0x0318: // WM_PRINTCLIENT: draw only this pin into supplied DC
		r := client(h)
		if s := pinnedWindows[h]; s != nil && !r.Empty() {
			if !s.draw(wp, r) {
				fill(wp, r, rgb(25, 30, 38))
			}
		}
		return 0
	case 0x0014:
		return 1
	case 0x0084: // drag the window from the bitmap or standard title bar
		result := call(u, "DefWindowProcW", h, uintptr(m), wp, lp)
		if result == 1 {
			return 2
		}
		return result
	case 0x0100:
		if wp == 27 {
			call(u, "DestroyWindow", h)
			return 0
		}
	case 0x0010:
		call(u, "DestroyWindow", h)
		return 0
	case 0x0082: // WM_NCDESTROY, releases the only retained display pixels
		if s := pinnedWindows[h]; s != nil {
			s.close()
			delete(pinnedWindows, h)
		}
	}
	return call(u, "DefWindowProcW", h, uintptr(m), wp, lp)
}
