package main

import (
	"fmt"
	"image"
	"syscall"
	"time"
)

type editorTool struct {
	r                 image.Rectangle
	label, icon, help string
	action            func()
	selected, enabled bool
}

var toolsEditor []editorTool
var hoverEditor = -1
var physicalSelection image.Rectangle

type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}

func selectedWorkArea(r image.Rectangle) image.Rectangle {
	rr := rect{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}
	mon := call(u, "MonitorFromRect", ptr(&rr), 2)
	mi := monitorInfo{Size: 40}
	if mon != 0 && call(u, "GetMonitorInfoW", mon, ptr(&mi)) != 0 {
		return image.Rect(int(mi.Work.L), int(mi.Work.T), int(mi.Work.R), int(mi.Work.B))
	}
	return virtualScreen()
}
func closeEditor() {
	editorWindowTarget = nil
	resetInlineOCR()
	if editor != 0 {
		h := editor
		editor = 0
		call(u, "DestroyWindow", h)
	}
	disposeEditorBuffers()
	base = nil
	marks = nil
	active = nil
	hoverEditor = -1
}
func gifFromEditor() {
	if physicalSelection.Empty() || recording {
		return
	}
	r := physicalSelection
	windowTarget := editorWindowTarget
	closeEditor()
	if call(u, "IsWindowVisible", hwnd) != 0 {
		call(u, "ShowWindow", hwnd, 7)
	}
	call(syscallDwm(), "DwmFlush")
	time.Sleep(130 * time.Millisecond)
	if windowTarget != nil {
		beginWindowRecording(*windowTarget)
	} else {
		beginGIF(r)
	}
}
func syscallDwm() *syscall.LazyDLL { return syscall.NewLazyDLL("dwmapi.dll") }
func editorToolItems() []editorTool {
	return []editorTool{
		{label: "矩形", icon: "rect", help: "矩形标注 · 拖动框选", action: func() { leaveOCRMode(); markKind = "rect"; invalidate(editor) }, selected: !ocrMode && markKind == "rect", enabled: true},
		{label: "箭头", icon: "arrow", help: "箭头标注 · 拖动确定方向", action: func() { leaveOCRMode(); markKind = "arrow"; invalidate(editor) }, selected: !ocrMode && markKind == "arrow", enabled: true},
		{label: "画笔", icon: "pen", help: "自由画笔 · 按住鼠标绘制", action: func() { leaveOCRMode(); markKind = "pen"; invalidate(editor) }, selected: !ocrMode && markKind == "pen", enabled: true},
		{label: "撤销", icon: "undo", help: "撤销上一次标注", action: func() {
			if len(marks) > 0 {
				marks = marks[:len(marks)-1]
			}
			invalidate(editor)
		}, enabled: len(marks) > 0},
		{label: "原图", icon: "copy", help: "复制原图 · 保持像素及标注", action: func() { copyImage(false, false) }, enabled: true},
		{label: "压缩", icon: "compress", help: "压缩复制 · 自动挑选较小编码", action: func() { copyImage(true, false) }, enabled: true},
		{label: "文件", icon: "file", help: "复制压缩文件 · 按附件粘贴", action: func() { copyImage(true, true) }, enabled: true},
		{label: "保存", icon: "save", help: "保存 PNG 图片", action: saveImage, enabled: true},
		{label: "文字", icon: "ocr", help: "OCR · 离线识别原图并直接选择词块", action: startOCR, selected: ocrMode, enabled: !busy},
		{label: "全文", icon: "copy", help: "复制全部识别文字", action: func() { copyOCRText(true) }, enabled: ocrMode && len(ocrWords) > 0 && !busy},
		{label: "标注", icon: "pen", help: "退出文字选择模式，返回标注", action: leaveOCRMode, enabled: ocrMode},
		{label: "录制", icon: "gif", help: "录制 · 录制此区域，Ctrl+Alt+G 停止", action: gifFromEditor, enabled: !physicalSelection.Empty() && !busy},
		{label: "关闭", icon: "close", help: "关闭编辑窗口 · Esc", action: closeEditor, enabled: !busy},
	}
}
func drawIcon(dc uintptr, kind string, x, y int, fg uintptr) {
	pen := call(g, "CreatePen", 0, 2, fg)
	old := call(g, "SelectObject", dc, pen)
	l := func(a, b, c, d int) {
		call(g, "MoveToEx", dc, i(x+a), i(y+b), 0)
		call(g, "LineTo", dc, i(x+c), i(y+d))
	}
	box := func(a, b, c, d int) { l(a, b, c, b); l(c, b, c, d); l(c, d, a, d); l(a, d, a, b) }
	switch kind {
	case "rect":
		box(3, 5, 21, 19)
	case "arrow":
		l(3, 20, 20, 4)
		l(20, 4, 20, 13)
		l(20, 4, 11, 4)
	case "pen":
		l(4, 20, 7, 13)
		l(7, 13, 18, 3)
		l(18, 3, 22, 7)
		l(22, 7, 12, 18)
		l(12, 18, 4, 20)
		l(7, 13, 12, 18)
	case "undo":
		l(3, 10, 11, 4)
		l(3, 10, 11, 16)
		l(3, 10, 18, 10)
		l(18, 10, 21, 13)
		l(21, 13, 21, 18)
	case "copy":
		box(7, 6, 21, 22)
		l(3, 18, 3, 2)
		l(3, 2, 17, 2)
	case "compress":
		box(3, 3, 21, 21)
		l(5, 5, 10, 10)
		l(10, 10, 5, 10)
		l(10, 10, 10, 5)
		l(19, 19, 14, 14)
		l(14, 14, 19, 14)
		l(14, 14, 14, 19)
	case "file":
		l(5, 3, 15, 3)
		l(15, 3, 21, 9)
		l(21, 9, 21, 22)
		l(21, 22, 5, 22)
		l(5, 22, 5, 3)
		l(15, 3, 15, 9)
		l(15, 9, 21, 9)
		l(9, 14, 17, 14)
		l(9, 18, 17, 18)
	case "save":
		box(3, 3, 21, 21)
		box(7, 4, 17, 10)
		box(7, 14, 17, 21)
	case "ocr":
		l(3, 8, 3, 3)
		l(3, 3, 8, 3)
		l(16, 3, 21, 3)
		l(21, 3, 21, 8)
		l(3, 16, 3, 21)
		l(3, 21, 8, 21)
		l(16, 21, 21, 21)
		l(21, 21, 21, 16)
		l(8, 8, 16, 8)
		l(12, 8, 12, 17)
	case "gif":
		box(2, 4, 22, 20)
		l(10, 8, 17, 12)
		l(17, 12, 10, 16)
		l(10, 16, 10, 8)
	case "close":
		l(6, 6, 18, 18)
		l(18, 6, 6, 18)
	}
	call(g, "SelectObject", dc, old)
	call(g, "DeleteObject", pen)
}
func drawModernTool(dc uintptr, t editorTool, j int) {
	bg, card, fg, sub, accent := uiPalette()
	border := card
	if !t.enabled {
		fg = sub
		card = bg
	} else if t.selected {
		card = accent
		fg = rgb(255, 255, 255)
		border = accent
	} else if j == hoverEditor {
		if dark {
			card = rgb(49, 65, 86)
		} else {
			card = rgb(222, 235, 252)
		}
		border = accent
	}
	fill(dc, t.r, card)
	stroke(dc, t.r, border)
	x := t.r.Min.X + (t.r.Dx()-24)/2
	y := t.r.Min.Y + 4
	drawIcon(dc, t.icon, x, y, fg)
	txt(dc, image.Rect(t.r.Min.X, t.r.Min.Y+29, t.r.Max.X, t.r.Max.Y-2), t.label, fg, hfont, 0x25)
}
func hoverTools(p image.Point) bool {
	n := -1
	for j, t := range toolsEditor {
		if p.In(t.r) {
			n = j
			break
		}
	}
	if n != hoverEditor {
		hoverEditor = n
		return true
	}
	return false
}
func editorHoverHint() string {
	if ocrMode && ocrHint != "" && hoverEditor < 0 {
		return ocrHint
	}
	if hoverEditor >= 0 && hoverEditor < len(toolsEditor) {
		return toolsEditor[hoverEditor].help
	}
	return "拖动标注 · OCR 提取原图文字 · 原图与压缩可单独复制"
}
func trackEditorLeave(h uintptr) {
	type track struct {
		Size, Flags uint32
		HWND        uintptr
		Time        uint32
	}
	v := track{Size: 24, Flags: 2, HWND: h}
	call(u, "TrackMouseEvent", ptr(&v))
}
func titleEditorDimensions() string {
	return fmt.Sprintf("截图编辑  ·  %d × %d", base.Bounds().Dx(), base.Bounds().Dy())
}

var editorBackBuffer *gdiSurface
var editorPreviewCache *image.RGBA
var editorPreviewSource *image.RGBA
var editorPreviewSize image.Point

func disposeEditorBuffers() {
	editorBackBuffer.close()
	editorBackBuffer = nil
	editorPreviewCache = nil
	editorPreviewSource = nil
	editorPreviewSize = image.Point{}
}
func paintEditorBuffered(dc uintptr, h uintptr) {
	r := client(h)
	if r.Empty() {
		return
	}
	if editorBackBuffer == nil || editorBackBuffer.w != r.Dx() || editorBackBuffer.h != r.Dy() {
		next, e := newSurface(0, r.Dx(), r.Dy())
		if e != nil {
			return
		}
		editorBackBuffer.close()
		editorBackBuffer = next
	}
	composeFrame(editorBackBuffer, dc, drawEditor)
}
func previewImage(base *image.RGBA, preview image.Rectangle, marks []Mark) *image.RGBA {
	size := preview.Size()
	if editorPreviewCache == nil || editorPreviewSource != base || editorPreviewSize != size {
		editorPreviewCache = resizeLimit(base, size.X, size.Y)
		editorPreviewSource = base
		editorPreviewSize = size
	}
	if len(marks) == 0 {
		return editorPreviewCache
	}
	b := editorPreviewCache.Bounds()
	scaled := scalePreviewMarks(marks, base.Bounds(), b)
	return renderMarks(editorPreviewCache, scaled)
}
func invalidatePreview(h uintptr) {
	if preview.Empty() {
		invalidate(h)
		return
	}
	rr := rect{int32(preview.Min.X), int32(preview.Min.Y), int32(preview.Max.X), int32(preview.Max.Y)}
	call(u, "InvalidateRect", h, ptr(&rr), 0)
}
func addActivePoint(p image.Point) bool {
	if active == nil {
		return false
	}
	q := editorPoint(p)
	n := len(active.Points)
	if n > 0 && q == active.Points[n-1] {
		return false
	}
	if active.Kind != "pen" && n >= 2 {
		active.Points[1] = q
	} else {
		active.Points = append(active.Points, q)
	}
	return true
}
