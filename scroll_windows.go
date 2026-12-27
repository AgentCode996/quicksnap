package main

import (
	"errors"
	"fmt"
	"image"
	"math"
	"syscall"
	"unsafe"
)

const scrollClass = "QuickSnap.ManualScroll"
const scrollHotkey = 7101

var scrollProc = syscall.NewCallback(scrollWndProc)
var scrollRegistered bool
var scrollHandle uintptr
var scrollKeyRegistered, scrollDrag, scrollStopped bool
var scrollTarget captureWindowTarget
var scrollDPI uintptr
var scrollSource *image.RGBA
var activeScroll *scrollSession
var scrollPreview image.Rectangle
var scrollROI image.Rectangle
var scrollAnchor, scrollEnd image.Point
var scrollStatus string

func targetScrollDPI(h uintptr) uintptr {
	if u.NewProc("GetDpiForWindow").Find() != nil {
		return 0
	}
	return call(u, "GetDpiForWindow", h)
}

func startManualScroll() {
	if scrollHandle != 0 {
		call(u, "SetForegroundWindow", scrollHandle)
		return
	}
	if busy || recording || editor != 0 || overlay != 0 || recordingSettingsHandle != 0 || historyDialogHandle != 0 || pickerHandle != 0 {
		return
	}
	openWindowPicker(func(t captureWindowTarget) {
		r, e := windowTargetBounds(t)
		if e != nil {
			msg(e.Error())
			return
		}
		if !scrollWithin(r.Dx(), r.Dy(), 8_400_000) {
			msg("窗口超过滚动截图安全尺寸，请缩小窗口后重试。")
			return
		}
		frame, e := captureWindow(t)
		if e != nil {
			msg(e.Error())
			return
		}
		if frame.Bounds().Size() != r.Size() {
			msg("窗口大小已变化，请重新选择。")
			return
		}
		scrollTarget = t
		scrollDPI = targetScrollDPI(t.HWND)
		scrollSource = frame
		scrollROI = frame.Bounds()
		activeScroll = nil
		scrollDrag = false
		scrollStopped = false
		scrollStatus = "拖框选择滚动内容，避开标题栏、固定页眉/页脚和边栏。"
		if !scrollRegistered {
			name, _ := syscall.UTF16PtrFromString(scrollClass)
			cl := wc{Size: uint32(unsafe.Sizeof(wc{})), Proc: scrollProc, Instance: instance, Cursor: call(u, "LoadCursorW", 0, 32512), Class: name}
			if call(u, "RegisterClassExW", ptr(&cl)) == 0 {
				scrollSource = nil
				msg("无法创建长图窗口")
				return
			}
			scrollRegistered = true
		}
		work := selectedWorkArea(r)
		ww, hh := min(800, work.Dx()), min(700, work.Dy())
		if ww < 420 || hh < 320 {
			scrollSource = nil
			msg("可用窗口空间太小")
			return
		}
		scrollHandle = window(scrollClass, "手动滚动长截图 · 只采集所选窗口", 0x00CA0000, 0, work.Min.X+(work.Dx()-ww)/2, work.Min.Y+(work.Dy()-hh)/2, ww, hh)
		if scrollHandle == 0 {
			scrollSource = nil
			msg("无法打开长图控制器")
			return
		}
		busy = true
		call(u, "ShowWindow", scrollHandle, 5)
		call(u, "SetForegroundWindow", scrollHandle)
	})
}

func scrollClear() {
	if scrollHandle != 0 {
		h := scrollHandle
		if scrollKeyRegistered {
			call(u, "UnregisterHotKey", h, scrollHotkey)
		}
		if scrollDrag {
			call(u, "ReleaseCapture")
		}
		scrollHandle = 0
		scrollKeyRegistered = false
		scrollDrag = false
		scrollSource = nil
		activeScroll = nil
		scrollTarget = captureWindowTarget{}
		scrollROI = image.Rectangle{}
		scrollPreview = image.Rectangle{}
		scrollDPI = 0
		scrollStopped = false
		busy = false
		call(u, "DestroyWindow", h)
	}
}

func scrollFit(im *image.RGBA, r image.Rectangle) image.Rectangle {
	if im == nil || r.Empty() {
		return image.Rectangle{}
	}
	w, h := im.Bounds().Dx(), im.Bounds().Dy()
	ratio := math.Min(float64(r.Dx())/float64(w), float64(r.Dy())/float64(h))
	nw, nh := max(1, int(float64(w)*ratio)), max(1, int(float64(h)*ratio))
	return image.Rect(r.Min.X+(r.Dx()-nw)/2, r.Min.Y+(r.Dy()-nh)/2, r.Min.X+(r.Dx()+nw)/2, r.Min.Y+(r.Dy()+nh)/2)
}
func scrollDraw(dc uintptr) {
	r := client(scrollHandle)
	bg, card, fg, sub, accent := uiPalette()
	fill(dc, r, bg)
	header := "第一步 · 拖动选区（只框选滚动内容）"
	if activeScroll != nil {
		header = fmt.Sprintf("第二步 · 已接受 %d 帧 / %d 像素高", activeScroll.scrollFrames(), activeScroll.scrollHeight())
	}
	txt(dc, image.Rect(12, 8, r.Dx()-12, 38), header, fg, hfont, 0x24)
	area := image.Rect(12, 42, r.Dx()-12, r.Dy()-135)
	fill(dc, area, card)
	src := scrollSource
	if activeScroll != nil {
		src = activeScroll.assembled
	}
	scrollPreview = scrollFit(src, area)
	if !scrollPreview.Empty() {
		small := resizeLimit(src, scrollPreview.Dx(), scrollPreview.Dy())
		imageDraw(dc, small, scrollPreview)
		if activeScroll == nil {
			p := scrollROI
			if scrollDrag {
				p = mapSelection(box(scrollAnchor, scrollEnd), scrollPreview, src.Bounds())
			}
			if !p.Empty() {
				b := src.Bounds()
				rr := image.Rect(scrollPreview.Min.X+(p.Min.X-b.Min.X)*scrollPreview.Dx()/b.Dx(), scrollPreview.Min.Y+(p.Min.Y-b.Min.Y)*scrollPreview.Dy()/b.Dy(), scrollPreview.Min.X+(p.Max.X-b.Min.X)*scrollPreview.Dx()/b.Dx(), scrollPreview.Min.Y+(p.Max.Y-b.Min.Y)*scrollPreview.Dy()/b.Dy())
				stroke(dc, rr, accent)
				stroke(dc, rr.Inset(1), accent)
			}
		}
	}
	txt(dc, image.Rect(12, r.Dy()-130, r.Dx()-12, r.Dy()-72), scrollStatus, sub, hfont, 0x10)
	for _, b := range scrollButtons(r) {
		drawButton(dc, b, b.label == "开始拼接" || b.label == "捕获下一帧")
	}
}

func scrollButtons(r image.Rectangle) []button {
	y := r.Dy() - 60
	if activeScroll == nil {
		return []button{{image.Rect(12, y, 140, y+40), "整个窗口", func() { scrollROI = scrollSource.Bounds(); invalidate(scrollHandle) }}, {image.Rect(152, y, 280, y+40), "开始拼接", scrollBegin}, {image.Rect(292, y, 400, y+40), "取消", scrollClear}}
	}
	label := "捕获下一帧"
	action := scrollNext
	if scrollStopped {
		label = "已停止"
		action = func() {}
	}
	return []button{{image.Rect(12, y, 150, y+40), label, action}, {image.Rect(162, y, 290, y+40), "完成并编辑", scrollFinish}, {image.Rect(302, y, 400, y+40), "取消", scrollClear}}
}

func scrollBegin() {
	if activeScroll != nil || scrollSource == nil {
		return
	}
	s, e := scrollStart(scrollSource, scrollROI, scrollDefaultLimits())
	if e != nil {
		scrollStatus = "选区须有足够高度且不超过 400 万像素，请缩小或重新框选。"
		invalidate(scrollHandle)
		return
	}
	activeScroll = s
	scrollSource = nil
	scrollKeyRegistered = call(u, "RegisterHotKey", scrollHandle, scrollHotkey, 0x4003, 'L') != 0
	scrollStatus = "切换到目标窗口，向下滚动一小段，按 Ctrl+Alt+L 捕获下一帧。也可返回点击捕获按钮。"
	if !scrollKeyRegistered {
		scrollStatus = "快捷键已被占用；向下滚动目标窗口，再回来点击捕获下一帧。"
	}
	// Initial frame was explicitly captured when user selected the target. No timer.
	invalidate(scrollHandle)
	call(u, "SetForegroundWindow", scrollTarget.HWND)
}
func scrollNext() {
	if activeScroll == nil || scrollStopped {
		return
	}
	r, e := windowTargetBounds(scrollTarget)
	if e == nil && (r.Size() != activeScroll.source.Size() || targetScrollDPI(scrollTarget.HWND) != scrollDPI) {
		e = fmt.Errorf("窗口尺寸或 DPI 已变化")
	}
	var im *image.RGBA
	if e == nil {
		im, e = captureWindow(scrollTarget)
	}
	if e == nil {
		if targetScrollDPI(scrollTarget.HWND) != scrollDPI {
			e = fmt.Errorf("窗口 DPI 已变化")
		}
	}
	if e != nil {
		scrollStopped = true
		scrollStatus = "已停止捕获：" + e.Error() + "；可以完成并编辑已接受画面，或取消。"
	} else {
		result, err := activeScroll.scrollAppend(im)
		switch {
		case errors.Is(err, scrollErrLimits) || errors.Is(err, scrollErrDimensions):
			scrollStopped = true
			scrollStatus = "达到安全上限或尺寸变化；可完成已有长图。"
		case errors.Is(err, scrollErrSticky):
			scrollStatus = "选区存在固定页眉/页脚，请取消后重新选取滚动内容。"
		case err != nil:
			scrollStatus = "无法确认唯一重叠。退回并减少滚动距离后重试；已接受画面保持不变。"
		case result == scrollDuplicate:
			scrollStatus = "画面未变化，未追加；向下滚动一小段再捕获。"
		default:
			scrollStatus = "已追加。继续向下滚动并主动捕获，或点击完成。"
		}
	}
	invalidate(scrollHandle)
}
func scrollFinish() {
	if activeScroll == nil {
		return
	}
	im := activeScroll.assembled
	if im == nil {
		return
	}
	scrollClear()
	// A stitched image is not a physical desktop region: disable editor recording.
	physicalSelection = image.Rectangle{}
	editorWindowTarget = nil
	base = im
	marks = nil
	active = nil
	openEditor()
}

func scrollWndProc(h uintptr, m uint32, wp, lp uintptr) uintptr {
	p := image.Pt(int(int16(lp&0xffff)), int(int16((lp>>16)&0xffff)))
	switch m {
	case 0x000F:
		var ps paint
		dc := call(u, "BeginPaint", h, ptr(&ps))
		if h == scrollHandle {
			scrollDraw(dc)
		}
		call(u, "EndPaint", h, ptr(&ps))
		return 0
	case 0x0014:
		return 1
	case 0x0005:
		invalidate(h)
		return 0
	case 0x0201:
		for _, b := range scrollButtons(client(h)) {
			if p.In(b.r) {
				b.action()
				return 0
			}
		}
		if activeScroll == nil && p.In(scrollPreview) {
			scrollDrag = true
			scrollAnchor = p
			scrollEnd = p
			call(u, "SetCapture", h)
			invalidate(h)
		}
		return 0
	case 0x0200:
		if scrollDrag {
			scrollEnd = p
			invalidate(h)
		}
		return 0
	case 0x0202:
		if scrollDrag {
			scrollDrag = false
			call(u, "ReleaseCapture")
			scrollEnd = p
			r := mapSelection(box(scrollAnchor, scrollEnd), scrollPreview, scrollSource.Bounds())
			if r.Dx() >= 16 && r.Dy() >= 64 {
				scrollROI = r
			}
			invalidate(h)
		}
		return 0
	case 0x0215:
		if scrollDrag {
			scrollDrag = false
			invalidate(h)
		}
		return 0
	case 0x0312:
		if wp == scrollHotkey && scrollKeyRegistered {
			scrollNext()
		}
		return 0
	case 0x0100:
		if wp == 27 {
			scrollClear()
			return 0
		}
	case 0x0010:
		scrollClear()
		return 0
	}
	return call(u, "DefWindowProcW", h, uintptr(m), wp, lp)
}
