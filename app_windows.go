package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var u = syscall.NewLazyDLL("user32.dll")
var g = syscall.NewLazyDLL("gdi32.dll")
var k = syscall.NewLazyDLL("kernel32.dll")
var cm = syscall.NewLazyDLL("comdlg32.dll")
var sh = syscall.NewLazyDLL("shell32.dll")

func call(d *syscall.LazyDLL, n string, a ...uintptr) uintptr {
	v, _, _ := d.NewProc(n).Call(a...)
	return v
}

var pins [1024]unsafe.Pointer
var pinIndex int
var pinMu sync.Mutex

func pin(p unsafe.Pointer) uintptr {
	pinMu.Lock()
	pins[pinIndex] = p
	pinIndex = (pinIndex + 1) % len(pins)
	pinMu.Unlock()
	return uintptr(p)
}
func w(s string) uintptr      { p, _ := syscall.UTF16PtrFromString(s); return pin(unsafe.Pointer(p)) }
func ptr[T any](p *T) uintptr { return pin(unsafe.Pointer(p)) }
func i(v int) uintptr         { return uintptr(int64(v)) }

type point struct{ X, Y int32 }
type rect struct{ L, T, R, B int32 }
type wc struct {
	Size, Style                   uint32
	Proc                          uintptr
	ClsExtra, WndExtra            int32
	Instance, Icon, Cursor, Brush uintptr
	Menu, Class                   *uint16
	SmallIcon                     uintptr
}
type message struct {
	H       uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	Pt      point
	Private uint32
}
type paint struct {
	DC              uintptr
	Erase           int32
	R               rect
	Restore, Update int32
	Reserved        [32]byte
}
type bitmapinfo struct {
	Size                   uint32
	Width, Height          int32
	Planes, BitCount       uint16
	Compression, ImageSize uint32
	X, Y                   int32
	Used, Important        uint32
}
type button struct {
	r      image.Rectangle
	label  string
	action func()
}

var hwnd, overlay, editor, instance uintptr
var indicator uintptr
var indicatorClass = "QuickSnap.Recording"
var screen, base *image.RGBA
var screenSurface *gdiSurface
var desktop image.Rectangle
var selectStart, selectEnd image.Point
var selecting bool
var mode string
var marks []Mark
var active *Mark
var markKind = "rect"
var preview image.Rectangle
var cfg = defaults()
var dark bool
var startup bool
var updateSource = defaultUpdateSource
var status = "准备就绪 · 截图前冻结屏幕"
var recording bool
var recStart time.Time
var recRect image.Rectangle
var buttons []button
var hfont, titleFont uintptr
var busy bool
var cfgDir string
var appMsg = uint32(0x8001)
var mainClass = "QuickSnap.Main"
var overlayClass = "QuickSnap.Overlay"
var editClass = "QuickSnap.Editor"
var mainProc = syscall.NewCallback(wndProc)

func client(h uintptr) image.Rectangle {
	var r rect
	call(u, "GetClientRect", h, ptr(&r))
	return image.Rect(0, 0, int(r.R), int(r.B))
}
func invalidate(h uintptr)      { call(u, "InvalidateRect", h, 0, 0) } // FALSE: no background erase
func rgb(r, g, b uint8) uintptr { return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16 }
func fill(dc uintptr, r image.Rectangle, c uintptr) {
	rr := rect{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}
	br := call(g, "CreateSolidBrush", c)
	call(u, "FillRect", dc, ptr(&rr), br)
	call(g, "DeleteObject", br)
}
func txt(dc uintptr, r image.Rectangle, s string, c uintptr, font uintptr, flags uintptr) {
	rr := rect{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}
	old := call(g, "SelectObject", dc, font)
	call(g, "SetTextColor", dc, c)
	call(g, "SetBkMode", dc, 1)
	call(u, "DrawTextW", dc, w(s), ^uintptr(0), ptr(&rr), flags)
	call(g, "SelectObject", dc, old)
}
func stroke(dc uintptr, r image.Rectangle, c uintptr) {
	br := call(g, "CreateSolidBrush", c)
	rr := rect{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}
	call(u, "FrameRect", dc, ptr(&rr), br)
	call(g, "DeleteObject", br)
}
func imageDraw(dc uintptr, im *image.RGBA, r image.Rectangle) bool {
	if im == nil || r.Empty() {
		return false
	}
	if im == screen && screenSurface != nil {
		return screenSurface.draw(dc, r)
	}
	s, err := surfaceImage(dc, im)
	if err != nil {
		return false
	}
	defer s.close()
	return s.draw(dc, r)
}
func uiPalette() (bg, card, fg, sub, accent uintptr) {
	if dark {
		return rgb(20, 26, 37), rgb(35, 44, 60), rgb(238, 243, 252), rgb(162, 178, 197), rgb(40, 119, 216)
	}
	return rgb(241, 245, 250), rgb(255, 255, 255), rgb(22, 35, 52), rgb(80, 101, 123), rgb(29, 103, 207)
}
func drawButton(dc uintptr, b button, primary bool) {
	_, card, fg, _, accent := uiPalette()
	if primary {
		card = accent
		fg = rgb(255, 255, 255)
	}
	fill(dc, b.r, card)
	if !primary {
		stroke(dc, b.r, rgb(110, 132, 155))
	}
	txt(dc, b.r, b.label, fg, hfont, 0x25)
}
func msg(s string)          { call(u, "MessageBoxW", hwnd, w(s), w(Product), 0x40) }
func confirm(s string) bool { return call(u, "MessageBoxW", hwnd, w(s), w(Product), 0x24) == 6 }
func state(s string)        { status = s; invalidate(hwnd) }
func loadConfig() {
	dir, _ := os.UserConfigDir()
	if dir == "" {
		dir = os.TempDir()
	}
	cfgDir = filepath.Join(dir, "QuickSnapPublic")
	os.MkdirAll(cfgDir, 0700)
	var a struct {
		Config
		Startup          bool
		CloseToTray      *bool
		TrayHintShown    bool
		MinimizedStartup *bool
		UpdateSource     *string
		OCRExePath       string
	}
	if b, e := os.ReadFile(filepath.Join(cfgDir, "config.json")); e == nil && json.Unmarshal(b, &a) == nil {
		cfg = a.Config
		startup = a.Startup
		traySettings = restoreTraySettings(a.CloseToTray, a.TrayHintShown, a.MinimizedStartup)
		if a.UpdateSource != nil {
			updateSource = migrateUpdateSource(*a.UpdateSource)
		}
		ocrExePath = a.OCRExePath
	}
	cfg.sanitize()
	applyTheme()
}
func saveConfig() {
	a := struct {
		Config
		Startup          bool
		CloseToTray      bool
		TrayHintShown    bool
		MinimizedStartup bool
		UpdateSource     string
		OCRExePath       string
	}{cfg, startup, traySettings.CloseToTray, traySettings.HintShown, traySettings.MinimizedStartup, updateSource, ocrExePath}
	b, _ := json.MarshalIndent(a, "", "  ")
	os.WriteFile(filepath.Join(cfgDir, "config.json"), b, 0600)
}
func applyTheme() {
	dark = cfg.Theme == "dark"
	if cfg.Theme == "system" {
		out, e := hiddenCommand("reg", "query", `HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "/v", "AppsUseLightTheme").Output()
		dark = e == nil && strings.Contains(strings.ToLower(string(out)), "0x0")
	}
}
func theme() {
	switch cfg.Theme {
	case "system":
		cfg.Theme = "light"
	case "light":
		cfg.Theme = "dark"
	default:
		cfg.Theme = "system"
	}
	applyTheme()
	saveConfig()
	invalidate(hwnd)
	invalidate(editor)
}
func setStartup() {
	exe, _ := os.Executable()
	if startup {
		if hiddenCommand("reg", "delete", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, "/v", "QuickSnapPublic", "/f").Run() != nil {
			msg("无法取消开机启动")
			return
		}
		startup = false
	} else {
		if hiddenCommand("reg", "add", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, "/v", "QuickSnapPublic", "/t", "REG_SZ", "/d", `"`+exe+`" --minimized`, "/f").Run() != nil {
			msg("无法设置开机启动")
			return
		}
		startup = true
	}
	saveConfig()
	invalidate(hwnd)
}
func drawMain(dc uintptr) {
	r := client(hwnd)
	bg, card, fg, sub, _ := uiPalette()
	fill(dc, r, bg)
	txt(dc, image.Rect(30, 20, r.Dx()-25, 65), "QuickSnap 轻截 · 公开版", fg, titleFont, 0x24)
	txt(dc, image.Rect(32, 70, r.Dx()-20, 104), "截图 · 标注 · 压缩 · 动图 · 可选离线 OCR", sub, hfont, 0x24)
	fill(dc, image.Rect(30, 115, r.Dx()-30, 185), card)
	txt(dc, image.Rect(45, 125, r.Dx()-40, 157), status, fg, hfont, 0x24)
	txt(dc, image.Rect(45, 153, r.Dx()-40, 183), "Ctrl+Alt+A 截图 | Ctrl+Alt+G 录制/停止", sub, hfont, 0x24)
	buttons = []button{{image.Rect(30, 195, 230, 230), "区域截图", func() { startSelection("shot", true) }}, {image.Rect(245, 195, 445, 230), "区域录制", func() {
		if recording {
			finishGIF()
		} else {
			startSelection("gif", true)
		}
	}}, {image.Rect(30, 238, 230, 273), "窗口截图", startWindowScreenshot}, {image.Rect(245, 238, 445, 273), "窗口录制", startWindowRecording}, {image.Rect(30, 281, 230, 316), "全屏截图", startFullScreenshot}, {image.Rect(245, 281, 445, 316), "全屏录制", startFullRecording}, {image.Rect(30, 324, 230, 359), "主题：" + map[string]string{"dark": "深色", "light": "浅色", "system": "跟随系统"}[cfg.Theme], theme}, {image.Rect(245, 324, 445, 359), "开机启动：" + map[bool]string{true: "开", false: "关"}[startup], setStartup}, {image.Rect(30, 367, 230, 402), "帮助 / 使用手册", openUserGuide}, {image.Rect(245, 367, 445, 402), "版本与更新", func() {
		openUpdate()
	}}, {image.Rect(30, 410, 230, 445), "关闭到托盘：" + onOff(traySettings.CloseToTray), toggleCloseToTray}, {image.Rect(245, 410, 445, 445), "启动时隐藏：" + onOff(traySettings.MinimizedStartup), toggleMinimizedStartup}, {image.Rect(30, 453, 230, 488), "录制设置", openRecordingSettings}, {image.Rect(245, 453, 445, 488), componentButtonLabel(), configureMP4Component}, {image.Rect(30, 496, 230, 531), "滚动长截图", startManualScroll}, {image.Rect(245, 496, 445, 531), "本地历史", openHistoryDialog}}
	for j, b := range buttons {
		drawButton(dc, b, j < 2)
	}
	txt(dc, image.Rect(30, 560, r.Dx()-30, 590), "v"+Version+"   ·   本地处理，无截图上传", sub, hfont, 0x24)
}
func virtualScreen() image.Rectangle {
	x := int(int32(call(u, "GetSystemMetrics", 76)))
	y := int(int32(call(u, "GetSystemMetrics", 77)))
	a := int(call(u, "GetSystemMetrics", 78))
	b := int(call(u, "GetSystemMetrics", 79))
	return image.Rect(x, y, x+a, y+b)
}
func startSelection(m string, hide bool) {
	if overlay != 0 || editor != 0 || pickerHandle != 0 || recordingSettingsHandle != 0 || recording || busy {
		return
	}
	wasVisible := call(u, "IsWindowVisible", hwnd) != 0
	if hide && wasVisible {
		call(u, "ShowWindow", hwnd, 0)
		call(syscall.NewLazyDLL("dwmapi.dll"), "DwmFlush")
		time.Sleep(180 * time.Millisecond)
	}
	desktop = virtualScreen()
	var err error
	screen, err = capture(desktop)
	if hide && wasVisible {
		call(u, "ShowWindow", hwnd, 7)
	}
	if err != nil {
		state(err.Error())
		msg(err.Error())
		return
	}
	screenSurface, err = surfaceImage(0, screen)
	if err != nil {
		screen = nil
		state(err.Error())
		msg(err.Error())
		return
	}
	mode = m
	selecting = false
	selectStart = image.Point{}
	selectEnd = image.Point{}
	overlay = window(overlayClass, "选择区域", 0x80000000, 0x88, desktop.Min.X, desktop.Min.Y, desktop.Dx(), desktop.Dy())
	if overlay == 0 {
		screenSurface.close()
		screenSurface = nil
		screen = nil
		msg("无法启动选区")
		return
	}
	call(u, "ShowWindow", overlay, 5)
	call(u, "SetForegroundWindow", overlay)
	call(u, "SetFocus", overlay)
	call(u, "SetCapture", overlay)
	call(u, "RedrawWindow", overlay, 0, 0, 0x101)
}
func drawOverlay(dc uintptr) {
	r := client(overlay)
	if !imageDraw(dc, screen, r) {
		fill(dc, r, rgb(20, 26, 37))
		txt(dc, image.Rect(16, 16, r.Dx()-16, 80), "画面绘制失败，请按 Esc 取消后重试", rgb(255, 255, 255), hfont, 0x24)
		return
	}
	rr := box(selectStart, selectEnd).Intersect(r)
	if selecting && !rr.Empty() {
		stroke(dc, rr, rgb(0, 179, 255))
		stroke(dc, rr.Inset(1), rgb(0, 179, 255))
		fill(dc, image.Rect(rr.Min.X, max(0, rr.Min.Y-30), rr.Min.X+150, max(0, rr.Min.Y-30)+28), rgb(18, 30, 50))
		txt(dc, image.Rect(rr.Min.X, max(0, rr.Min.Y-30), rr.Min.X+150, max(0, rr.Min.Y-30)+28), fmt.Sprintf("%d × %d", mapSelection(rr, r, screen.Bounds()).Dx(), mapSelection(rr, r, screen.Bounds()).Dy()), rgb(255, 255, 255), hfont, 0x25)
	}
	if !selecting {
		fill(dc, image.Rect(16, 16, 370, 58), rgb(20, 33, 53))
		txt(dc, image.Rect(16, 16, 370, 58), "拖动选择区域  ·  Esc 取消", rgb(255, 255, 255), hfont, 0x25)
	}
}
func cancelOverlay() {
	h := overlay
	overlay = 0
	call(u, "ReleaseCapture")
	if h != 0 {
		call(u, "DestroyWindow", h)
	}
	screen = nil
	screenSurface.close()
	screenSurface = nil
}
func choose(p image.Point) {
	if screen == nil {
		cancelOverlay()
		return
	}
	rr := mapSelection(box(selectStart, p), client(overlay), screen.Bounds())
	if rr.Dx() < 3 || rr.Dy() < 3 {
		cancelOverlay()
		return
	}
	im := crop(screen, rr)
	r := rr.Add(desktop.Min)
	physicalSelection = r
	editorWindowTarget = nil
	cancelOverlay()
	if mode == "gif" {
		beginGIF(r)
	} else {
		base = im
		marks = nil
		active = nil
		openEditor()
	}
}
func openEditor() {
	resetInlineOCR()
	if editor != 0 {
		call(u, "DestroyWindow", editor)
	}
	work := selectedWorkArea(physicalSelection)
	placement := editorPlacement(physicalSelection, work, image.Pt(910, 650))
	editor = window(editClass, "QuickSnap · 截图编辑", 0x00CF0000, 0, placement.Min.X, placement.Min.Y, placement.Dx(), placement.Dy())
	hoverEditor = -1
	call(u, "ShowWindow", editor, 5)
	call(u, "SetForegroundWindow", editor)
	call(u, "RedrawWindow", editor, 0, 0, 0x101)
}
func drawEditor(dc uintptr) {
	r := client(editor)
	bg, card, fg, sub, _ := uiPalette()
	fill(dc, r, bg)
	txt(dc, image.Rect(16, 9, r.Dx()-16, 40), titleEditorDimensions(), fg, hfont, 0x24)
	toolsEditor = editorToolItems()
	layout, top := editorToolLayout(r.Dx(), len(toolsEditor))
	for j := range toolsEditor {
		toolsEditor[j].r = layout[j]
		drawModernTool(dc, toolsEditor[j], j)
	}
	preview = image.Rectangle{}
	if r.Dx() <= 24 || r.Dy() <= top+45 {
		return
	}
	area := image.Rect(12, top, r.Dx()-12, r.Dy()-45)
	if area.Empty() {
		return
	}
	fill(dc, area, card)
	if area.Dx() > 0 && area.Dy() > 0 {
		w, h := base.Bounds().Dx(), base.Bounds().Dy()
		ratio := min(area.Dx()*1000/w, area.Dy()*1000/h)
		ratio = min(ratio, 1000)
		nw, nh := max(1, w*ratio/1000), max(1, h*ratio/1000)
		x, y := area.Min.X+(area.Dx()-nw)/2, area.Min.Y+(area.Dy()-nh)/2
		preview = image.Rect(x, y, x+nw, y+nh)
		mm := marks
		if active != nil {
			mm = append(append([]Mark{}, marks...), *active)
		}
		im := previewImage(base, preview, mm)
		if ocrMode && len(ocrWords) > 0 {
			im = cloneRGBA(im)
			drawOCRSelection(im, base.Bounds(), preview)
		}
		if !imageDraw(dc, im, preview) {
			fill(dc, preview, bg)
			txt(dc, preview, "预览绘制失败，仍可尝试复制原图。", fg, hfont, 0x25)
		} else {
			drawOCRBoxes(dc)
		}
	}
	txt(dc, image.Rect(16, r.Dy()-42, r.Dx()-16, r.Dy()-5), editorHoverHint(), sub, hfont, 0x24)
}
func editorPoint(p image.Point) image.Point {
	return image.Pt(max(0, min(base.Bounds().Dx()-1, (p.X-preview.Min.X)*base.Bounds().Dx()/max(1, preview.Dx()))), max(0, min(base.Bounds().Dy()-1, (p.Y-preview.Min.Y)*base.Bounds().Dy()/max(1, preview.Dy()))))
}
func clipboard(h uintptr, items map[uintptr][]byte) error {
	for n := 0; n < 10; n++ {
		if call(u, "OpenClipboard", h) != 0 {
			defer call(u, "CloseClipboard")
			call(u, "EmptyClipboard")
			for f, b := range items {
				if len(b) == 0 {
					continue
				}
				mem := call(k, "GlobalAlloc", 2, uintptr(len(b)))
				if mem == 0 {
					return fmt.Errorf("剪贴板内存不足")
				}
				p := call(k, "GlobalLock", mem)
				if p == 0 {
					call(k, "GlobalFree", mem)
					return fmt.Errorf("剪贴板锁定失败")
				}
				copy(unsafe.Slice((*byte)(unsafe.Pointer(p)), len(b)), b)
				call(k, "GlobalUnlock", mem)
				if call(u, "SetClipboardData", f, mem) == 0 {
					call(k, "GlobalFree", mem)
					return fmt.Errorf("剪贴板写入失败")
				}
			}
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("剪贴板忙，请重试")
}
func utfBytes(s string) []byte {
	v, _ := syscall.UTF16FromString(s)
	b := make([]byte, len(v)*2)
	for j, x := range v {
		binary.LittleEndian.PutUint16(b[j*2:], x)
	}
	return b
}
func copyImage(c, file bool) {
	im, exportErr := canonicalExportImage()
	if exportErr != nil {
		msg(exportErr.Error())
		return
	}
	var e Encoded
	var err error
	if c {
		e, err = compressed(im, cfg)
	} else {
		e, err = original(im)
	}
	if err != nil {
		msg(err.Error())
		return
	}
	if file {
		d := filepath.Join(cfgDir, "clipboard")
		os.MkdirAll(d, 0700)
		p := filepath.Join(d, fmt.Sprintf("QuickSnap-%d%s", time.Now().UnixNano(), e.Ext))
		if err = os.WriteFile(p, e.Data, 0600); err != nil {
			msg(err.Error())
			return
		}
		drop := make([]byte, 20)
		binary.LittleEndian.PutUint32(drop, 20)
		binary.LittleEndian.PutUint32(drop[16:], 1)
		drop = append(drop, utfBytes(p)...)
		drop = append(drop, 0, 0)
		err = clipboard(editor, map[uintptr][]byte{15: drop})
	} else {
		fmtName := "PNG"
		if e.Ext == ".jpg" {
			fmtName = "JFIF"
		}
		f := call(u, "RegisterClipboardFormatW", w(fmtName))
		err = clipboard(editor, map[uintptr][]byte{8: dib(e.Img), f: e.Data})
	}
	if err != nil {
		msg(err.Error())
		return
	}
	state("已复制 · " + prettySize(len(e.Data)))
	recordHistoryAfterOutput(im)
	closeEditor()
}
func saveImage() {
	im, exportErr := canonicalExportImage()
	if exportErr != nil {
		msg(exportErr.Error())
		return
	}
	b, e := original(im)
	if e != nil {
		msg(e.Error())
		return
	}
	if saveBytes(b.Data, "png") {
		recordHistoryAfterOutput(im)
	}
}

type ofn struct {
	Size                                         uint32
	Owner, Instance, Filter, Custom              uintptr
	MaxCustom, FilterIndex                       uint32
	File                                         uintptr
	MaxFile                                      uint32
	FileTitle                                    uintptr
	MaxFileTitle                                 uint32
	InitialDir, Title                            uintptr
	Flags                                        uint32
	FileOffset, FileExtension                    uint16
	DefExt, CustomData, Hook, Template, Reserved uintptr
	Res, FlagsEx                                 uint32
}

func saveBytes(data []byte, ext string) bool {
	buf := make([]uint16, 1024)
	copy(buf, syscall.StringToUTF16("QuickSnap-"+time.Now().Format("20060102-150405")+"."+ext))
	o := ofn{Owner: hwnd, File: pin(unsafe.Pointer(&buf[0])), MaxFile: 1024, Title: w("保存截图"), Flags: 0x800 | 2 | 0x80000, DefExt: w(ext)}
	o.Size = uint32(unsafe.Sizeof(o))
	if call(cm, "GetSaveFileNameW", ptr(&o)) == 0 {
		return false
	}
	p := syscall.UTF16ToString(buf)
	if e := os.WriteFile(p, data, 0600); e != nil {
		msg(e.Error())
		return false
	} else {
		state("已保存 · " + prettySize(len(data)))
		return true
	}
}
func beginGIF(r image.Rectangle) { beginRecording(r) }
func recordFrame()               { recordNextFrame() }
func finishGIF()                 { finishRecording("") }
func startOCR() {
	if busy || editor == 0 || base == nil {
		return
	}
	target, e := configureExternalOCR()
	if e != nil {
		ocrMode = true
		ocrHint = e.Error()
		invalidate(editor)
		return
	}
	runInlineOCR(func() (string, error) { return target, nil })
}
func wndProc(h uintptr, m uint32, wp, lp uintptr) uintptr {
	p := image.Pt(int(int16(lp&0xffff)), int(int16((lp>>16)&0xffff)))
	if h == hwnd && m == taskbarCreated && m != 0 {
		trayAdded = false
		if !addTray() && call(u, "IsWindowVisible", hwnd) == 0 {
			restoreMain()
		}
		return 0
	}
	switch m {
	case trayCallback:
		if h == hwnd {
			handleTray(lp)
		}
		return 0
	case restoreMessage:
		if h == hwnd {
			restoreMain()
		}
		return 0
	case 0x0011:
		return 1
	case 0x0016:
		if wp != 0 && h == hwnd {
			shutdownApp()
		}
		return 0
	case 0x000F:
		var ps paint
		dc := call(u, "BeginPaint", h, ptr(&ps))
		if h == indicator {
			fill(dc, client(h), rgb(29, 38, 55))
			txt(dc, client(h), recordingIndicatorText(), rgb(255, 255, 255), hfont, 0x25)
		} else if h == overlay {
			drawOverlay(dc)
		} else if h == editor && base != nil {
			paintEditorBuffered(dc, h)
		} else if h == hwnd {
			drawMain(dc)
		}
		call(u, "EndPaint", h, ptr(&ps))
		return 0
	case 0x0014: // WM_ERASEBKGND: never clear visible editor background.
		return 1
	case 0x0312:
		if wp == 1 {
			startSelection("shot", false)
		} else if wp == 2 {
			if recording {
				finishGIF()
			} else {
				startSelection("gif", false)
			}
		}
		return 0
	case 0x0100:
		if h == editor && wp == 'Z' && call(u, "GetKeyState", 0x11)&0x8000 != 0 && !busy && active == nil {
			undoAnnotation()
			return 0
		}
		if h == editor && ocrMode && wp == 'C' && call(u, "GetKeyState", 0x11)&0x8000 != 0 {
			copyOCRText(false)
			return 0
		}
		if wp == 27 {
			if h == overlay {
				cancelOverlay()
			} else if h == editor {
				if ocrMode {
					leaveOCRMode()
				} else {
					closeEditor()
				}
			}
		}
		return 0
	case 0x0201:
		if h == indicator {
			finishGIF()
			return 0
		}
		if h == overlay {
			selecting = true
			selectStart = p
			selectEnd = p
			invalidate(h)
		} else if h == editor {
			for _, b := range toolsEditor {
				if p.In(b.r) {
					if b.enabled {
						b.action()
					}
					return 0
				}
			}
			if startOCRSelect(p) {
				return 0
			}
			if p.In(preview) {
				if beginAnnotation(p) {
					return 0
				}
				call(u, "SetCapture", h)
			}
		} else if h == hwnd {
			for _, b := range buttons {
				if p.In(b.r) {
					b.action()
					return 0
				}
			}
		}
		return 0
	case 0x0200:
		if h == overlay && selecting {
			selectEnd = p
			invalidate(h)
		} else if h == editor {
			trackEditorLeave(h)
			if ocrDragging {
				updateOCRSelect(p)
				return 0
			}
			if active != nil {
				if addActivePoint(p) {
					invalidatePreview(h)
				}
			} else if hoverTools(p) {
				invalidate(h)
			}
		}
		return 0
	case 0x0215: // WM_CAPTURECHANGED
		if h == editor && active != nil {
			active = nil
			invalidate(h)
		}
		if h == editor && ocrDragging {
			ocrDragging = false
			invalidate(h)
		}
		return 0
	case 0x02A3:
		if h == editor {
			hoverEditor = -1
			invalidate(h)
		}
		return 0
	case 0x0202:
		if h == overlay && selecting {
			selecting = false
			choose(p)
		} else if h == editor && stopOCRSelect(p) {
			return 0
		} else if h == editor && active != nil {
			addActivePoint(p)
			m := *active
			active = nil
			if m.Kind != "redact" && m.Kind != "mosaic" || len(m.Points) >= 2 {
				appendAnnotation(m)
			}
			call(u, "ReleaseCapture")
			invalidate(h)
		}
		return 0
	case 0x0204:
		if h == overlay {
			cancelOverlay()
		}
		return 0
	case 0x0113:
		if wp == 2 {
			recordFrame()
		}
		return 0
	case ffmpegProgressMessage:
		showFFmpegProgress()
		return 0
	case ffmpegInstallPhaseDone:
		clearFFmpegInstallContext()
		return 0
	case ffmpegInstallDoneMessage:
		showFFmpegInstallResult()
		return 0
	case recordingDoneMessage:
		showRecordingExportResult()
		return 0
	case 0x8002:
		showUpdateResult()
		return 0
	case 0x8003:
		busy = false
		state(updateResult)
		msg(updateResult)
		return 0
	case 0x8001:
		finishInlineOCR()
		return 0
	case 0x0010:
		if h == indicator {
			finishGIF()
			return 0
		}
		if h == overlay {
			cancelOverlay()
		} else if h == editor {
			closeEditor()
		} else if h == hwnd {
			closeMain()
		} else {
			call(u, "DestroyWindow", h)
		}
		return 0
	case 0x0002:
		if h == hwnd {
			removeTray()
			call(u, "UnregisterHotKey", hwnd, 1)
			call(u, "UnregisterHotKey", hwnd, 2)
			call(u, "PostQuitMessage", 0)
		}
		return 0
	case 0x0005:
		invalidate(h)
		return 0
	}
	return call(u, "DefWindowProcW", h, uintptr(m), wp, lp)
}
func register(name string) {
	p, _ := syscall.UTF16PtrFromString(name)
	ico := call(u, "LoadIconW", instance, 1)
	if ico == 0 {
		ico = call(u, "LoadIconW", 0, 32512)
	}
	cl := wc{Style: 3, Proc: mainProc, Instance: instance, Icon: ico, SmallIcon: ico, Cursor: call(u, "LoadCursorW", 0, 32512), Class: p}
	cl.Size = uint32(unsafe.Sizeof(cl))
	call(u, "RegisterClassExW", ptr(&cl))
}
func window(class, title string, style, ex uintptr, x, y, ww, hh int) uintptr {
	return call(u, "CreateWindowExW", ex, w(class), w(title), style, i(x), i(y), i(ww), i(hh), 0, 0, instance, 0)
}
func main() {
	runtime.LockOSThread()
	if u.NewProc("SetProcessDpiAwarenessContext").Find() == nil {
		if call(u, "SetProcessDpiAwarenessContext", ^uintptr(3)) == 0 && u.NewProc("SetThreadDpiAwarenessContext").Find() == nil {
			call(u, "SetThreadDpiAwarenessContext", ^uintptr(3))
		}
	} else {
		call(u, "SetProcessDPIAware")
	}
	instance = call(k, "GetModuleHandleW", 0)
	mutex, _, e := k.NewProc("CreateMutexW").Call(0, 0, w("Local\\QuickSnap.Public"))
	if mutex == 0 {
		return
	}
	defer call(k, "CloseHandle", mutex)
	if e == syscall.Errno(183) {
		if existing := call(u, "FindWindowW", w(mainClass), 0); existing != 0 {
			call(u, "PostMessageW", existing, restoreMessage, 0, 0)
		} else {
			msg("QuickSnap 已在运行，请从通知区域打开。")
		}
		return
	}
	loadConfig()
	loadRecordingPrefs()
	for _, name := range []string{mainClass, overlayClass, editClass, indicatorClass} {
		register(name)
	}
	initUpdateClass()
	hfont = call(g, "CreateFontW", i(-18), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, w("Microsoft YaHei UI"))
	titleFont = call(g, "CreateFontW", i(-30), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 5, 0, w("Microsoft YaHei UI"))
	hwnd = window(mainClass, "QuickSnap 轻截 · 公开版", 0x00CA0000, 0, 100, 35, 500, 665)
	if hwnd == 0 {
		return
	}
	if call(u, "RegisterHotKey", hwnd, 1, 0x4003, 'A') == 0 {
		state("截图快捷键冲突，可使用窗口按钮")
	}
	if call(u, "RegisterHotKey", hwnd, 2, 0x4003, 'G') == 0 {
		state("录制快捷键冲突，请点击录制状态条停止")
	}
	taskbarCreated = uint32(call(u, "RegisterWindowMessageW", w("TaskbarCreated")))
	addTray()
	if len(os.Args) > 1 && os.Args[1] == "--minimized" && traySettings.MinimizedStartup && trayAdded {
		call(u, "ShowWindow", hwnd, 0)
	} else {
		call(u, "ShowWindow", hwnd, 5)
		call(u, "RedrawWindow", hwnd, 0, 0, 0x101)
	}
	var m message
	for {
		v := int32(call(u, "GetMessageW", ptr(&m), 0, 0, 0))
		if v <= 0 {
			break
		}
		call(u, "TranslateMessage", ptr(&m))
		call(u, "DispatchMessageW", ptr(&m))
	}
}

func hiddenCommand(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}

func showIndicator(r image.Rectangle) {
	v := virtualScreen()
	width, height := 430, 44
	points := []image.Point{image.Pt(v.Min.X+8, v.Min.Y+8), image.Pt(v.Max.X-width-8, v.Min.Y+8), image.Pt(v.Min.X+8, v.Max.Y-height-48), image.Pt(v.Max.X-width-8, v.Max.Y-height-48)}
	for _, p := range points {
		rr := image.Rect(p.X, p.Y, p.X+width, p.Y+height)
		if !rr.Overlaps(r) {
			indicator = window(indicatorClass, "区域录制", 0x80000000, 0x08000088, p.X, p.Y, width, height)
			break
		}
	}
	if indicator == 0 {
		p := image.Pt(8, 8) // primary display fallback for full-screen capture
		indicator = window(indicatorClass, "区域录制", 0x80000000, 0x08000088, p.X, p.Y, width, height)
		if indicator != 0 {
			call(u, "SetWindowDisplayAffinity", indicator, 0x11) // older Windows may record visible timer; never hide it
		}
	}
	if indicator != 0 {
		call(u, "ShowWindow", indicator, 4)
	}
}
