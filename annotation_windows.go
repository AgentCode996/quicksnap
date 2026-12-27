package main

import (
	"fmt"
	"image"
	"image/color"
	"syscall"
	"unsafe"
)

var annotationColors = []color.RGBA{{255, 50, 67, 255}, {255, 210, 40, 255}, {41, 139, 245, 255}, {30, 170, 90, 255}, {255, 255, 255, 255}, {0, 0, 0, 255}}
var annotationColorIndex int
var annotationWidths = []int{2, 4, 8, 12}
var annotationWidthIndex = 1
var annotationDialog, annotationEdit uintptr
var annotationAnchor image.Point
var annotationDialogRegistered bool
var annotationDialogProc = syscall.NewCallback(annotationWndProc)

const annotationDialogClass = "QuickSnap.AnnotationText"

func setAnnotationKind(kind string) { leaveOCRMode(); markKind = kind; invalidate(editor) }
func annotationColor() color.RGBA   { return annotationColors[annotationColorIndex] }
func annotationWidth() int          { return annotationWidths[annotationWidthIndex] }
func cycleAnnotationColor() {
	annotationColorIndex = (annotationColorIndex + 1) % len(annotationColors)
	invalidate(editor)
}
func cycleAnnotationWidth() {
	annotationWidthIndex = (annotationWidthIndex + 1) % len(annotationWidths)
	invalidate(editor)
}
func appendAnnotation(m Mark) {
	marks = append(marks, m)
	invalidateOCRForMarkChange()
	invalidate(editor)
}
func undoAnnotation() {
	if busy || active != nil || annotationDialog != 0 || len(marks) == 0 {
		return
	}
	last := marks[len(marks)-1]
	if (last.Kind == "redact" || last.Kind == "mosaic") && !confirm("撤销隐私遮挡会恢复该区域原图显示。确定撤销？") {
		return
	}
	marks = marks[:len(marks)-1]
	invalidateOCRForMarkChange()
	invalidate(editor)
}
func clearAnnotations() {
	if busy || active != nil || annotationDialog != 0 || len(marks) == 0 {
		return
	}
	if !confirm("清空全部标注（包括隐私遮挡）？将恢复原图显示。") {
		return
	}
	marks = nil
	invalidateOCRForMarkChange()
	invalidate(editor)
}
func annotationChild(cls, text string, styles, ex, id uintptr, x, y, ww, hh int) uintptr {
	h := call(u, "CreateWindowExW", ex, w(cls), w(text), styles, i(x), i(y), i(ww), i(hh), annotationDialog, id, instance, 0)
	if h != 0 {
		call(u, "SendMessageW", h, 0x30, hfont, 1)
	}
	return h
}
func closeAnnotationDialog() {
	if annotationDialog == 0 {
		return
	}
	h := annotationDialog
	annotationDialog = 0
	annotationEdit = 0
	call(u, "DestroyWindow", h)
	if editor != 0 {
		call(u, "EnableWindow", editor, 1)
		call(u, "SetForegroundWindow", editor)
	}
}
func openAnnotationDialog(p image.Point) {
	if annotationDialog != 0 {
		return
	}
	if !annotationDialogRegistered {
		name, _ := syscall.UTF16PtrFromString(annotationDialogClass)
		cl := wc{Size: uint32(unsafe.Sizeof(wc{})), Proc: annotationDialogProc, Instance: instance, Cursor: call(u, "LoadCursorW", 0, 32512), Brush: 6, Class: name}
		if call(u, "RegisterClassExW", ptr(&cl)) == 0 {
			msg("无法打开文字注释")
			return
		}
		annotationDialogRegistered = true
	}
	annotationAnchor = p
	annotationDialog = window(annotationDialogClass, "添加文字注释", 0x00CA0000, 0, 140, 110, 480, 195)
	if annotationDialog == 0 {
		return
	}
	annotationChild("STATIC", "输入文字（最多64个字符，支持中文）", 0x50000000, 0, 0, 16, 14, 430, 28)
	annotationEdit = annotationChild("EDIT", "", 0x50810080, 0x200, 0, 16, 47, 430, 34)
	call(u, "SendMessageW", annotationEdit, 0xc5, 128, 0)
	annotationChild("BUTTON", "添加", 0x50010001, 0, 201, 80, 94, 135, 37)
	annotationChild("BUTTON", "取消", 0x50010000, 0, 202, 245, 94, 135, 37)
	call(u, "EnableWindow", editor, 0)
	call(u, "ShowWindow", annotationDialog, 5)
	call(u, "SetForegroundWindow", annotationDialog)
	call(u, "SetFocus", annotationEdit)
}
func annotationWndProc(h uintptr, m uint32, wp, lp uintptr) uintptr {
	switch m {
	case 0x0111:
		switch uint16(wp) {
		case 201:
			var b [160]uint16
			call(u, "GetWindowTextW", annotationEdit, ptr(&b[0]), 160)
			t := annotationText(syscall.UTF16ToString(b[:]))
			if t == "" {
				call(u, "MessageBoxW", h, w("请输入文字"), w("添加文字注释"), 0x30)
				return 0
			}
			appendAnnotation(Mark{Kind: "text", Points: []image.Point{annotationAnchor}, Color: annotationColor(), Width: annotationWidth(), Text: t})
			closeAnnotationDialog()
		case 202:
			closeAnnotationDialog()
		}
		return 0
	case 0x0010:
		closeAnnotationDialog()
		return 0
	}
	return call(u, "DefWindowProcW", h, uintptr(m), wp, lp)
}
func beginAnnotation(p image.Point) bool {
	if annotationDialog != 0 || busy {
		return true
	}
	q := editorPoint(p)
	switch markKind {
	case "text":
		openAnnotationDialog(q)
		return true
	case "number":
		appendAnnotation(Mark{Kind: "number", Points: []image.Point{q}, Color: annotationColor(), Width: annotationWidth(), Text: nextAnnotationNumber(marks)})
		return true
	}
	active = &Mark{Kind: markKind, Points: []image.Point{q}, Color: annotationColor(), Width: annotationWidth()}
	return false
}
func annotationWidthLabel() string { return fmt.Sprintf("线宽%d", annotationWidth()) }
