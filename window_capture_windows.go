package main

import (
	"fmt"
	"image"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type captureWindowTarget struct {
	HWND  uintptr
	PID   uint32
	TID   uint32
	Class string
	Title string
}

func getCaptureWindowTarget(h uintptr) (captureWindowTarget, error) {
	t := captureWindowTarget{HWND: h}
	if h == 0 || call(u, "IsWindow", h) == 0 {
		return t, fmt.Errorf("目标窗口已关闭")
	}
	t.TID = uint32(call(u, "GetWindowThreadProcessId", h, ptr(&t.PID)))
	if t.TID == 0 || t.PID == 0 {
		return t, fmt.Errorf("无法确认窗口身份")
	}
	var cl [256]uint16
	if call(u, "GetClassNameW", h, ptr(&cl[0]), uintptr(len(cl))) == 0 {
		return t, fmt.Errorf("无法确认窗口类型")
	}
	t.Class = syscall.UTF16ToString(cl[:])
	var title [1024]uint16
	call(u, "GetWindowTextW", h, ptr(&title[0]), uintptr(len(title)))
	t.Title = strings.TrimSpace(syscall.UTF16ToString(title[:]))
	return t, nil
}

func targetBounds(t captureWindowTarget, allowOwn bool) (image.Rectangle, error) {
	current, e := getCaptureWindowTarget(t.HWND)
	if e != nil {
		return image.Rectangle{}, e
	}
	// Refuse to silently follow a reused handle or a different document/title.
	if current.PID != t.PID || current.TID != t.TID || current.Class != t.Class || current.Title != t.Title {
		return image.Rectangle{}, fmt.Errorf("窗口身份或标题已改变，已停止捕获，请重新选择")
	}
	if !allowOwn && current.PID == uint32(call(k, "GetCurrentProcessId")) {
		return image.Rectangle{}, fmt.Errorf("不能捕获 QuickSnap 自身窗口")
	}
	if t.Title == "" || call(u, "IsWindowVisible", t.HWND) == 0 || call(u, "IsIconic", t.HWND) != 0 {
		return image.Rectangle{}, fmt.Errorf("窗口已隐藏或最小化")
	}
	if call(u, "GetAncestor", t.HWND, 2) != t.HWND {
		return image.Rectangle{}, fmt.Errorf("仅支持选定的顶层窗口")
	}
	if call(u, "IsHungAppWindow", t.HWND) != 0 {
		return image.Rectangle{}, fmt.Errorf("目标窗口没有响应")
	}
	dwm := syscall.NewLazyDLL("dwmapi.dll")
	var cloaked uint32
	if hr := int32(call(dwm, "DwmGetWindowAttribute", t.HWND, 14, ptr(&cloaked), 4)); hr >= 0 && cloaked != 0 {
		return image.Rectangle{}, fmt.Errorf("窗口已切换到不可见桌面")
	}
	var affinity uint32
	if call(u, "GetWindowDisplayAffinity", t.HWND, ptr(&affinity)) != 0 && affinity != 0 {
		return image.Rectangle{}, fmt.Errorf("窗口设置了屏幕捕获保护，无法捕获")
	}
	// Exclude shell/system desktop and taskbar classes rather than scrape them.
	switch current.Class {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		return image.Rectangle{}, fmt.Errorf("此系统窗口不支持捕获")
	}
	var r rect
	if call(u, "GetWindowRect", t.HWND, ptr(&r)) == 0 {
		return image.Rectangle{}, fmt.Errorf("无法获取窗口边界")
	}
	bounds := image.Rect(int(r.L), int(r.T), int(r.R), int(r.B))
	if bounds.Empty() || int64(bounds.Dx())*int64(bounds.Dy()) > 32000000 {
		return image.Rectangle{}, fmt.Errorf("目标窗口尺寸异常")
	}
	return bounds, nil
}
func windowTargetBounds(t captureWindowTarget) (image.Rectangle, error) {
	return targetBounds(t, false)
}

// PrintWindow is a documented window-local capture operation. Never fall back
// to desktop BitBlt/cropping, as that could accidentally record other windows.
var windowCaptureSlot = make(chan struct{}, 1)

type windowCaptureResult struct {
	im  *image.RGBA
	err error
}

func captureWindow(t captureWindowTarget) (*image.RGBA, error) {
	return captureWindowWithTimeout(t, false, 2*time.Second)
}
func captureWindowWithTimeout(t captureWindowTarget, allowOwn bool, timeout time.Duration) (*image.RGBA, error) {
	select {
	case windowCaptureSlot <- struct{}{}:
	default:
		return nil, fmt.Errorf("上一次窗口捕获尚未完成，请稍后重试")
	}
	done := make(chan windowCaptureResult, 1)
	deadline := time.Now().Add(timeout)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		im, e := printSelectedWindow(t, allowOwn, deadline)
		<-windowCaptureSlot
		done <- windowCaptureResult{im, e}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-done:
		return r.im, r.err
	case <-timer.C:
		return nil, fmt.Errorf("目标窗口未及时返回图像，已停止捕获")
	}
}
func printSelectedWindow(t captureWindowTarget, allowOwn bool, deadline time.Time) (*image.RGBA, error) {
	// PrintWindow(flag=0) is the standard whole-window path (WM_PRINT/
	// WM_PRINTCLIENT). Modern composited apps may need PW_RENDERFULLCONTENT.
	// Only retry this second target-local mode when the target explicitly
	// reports no display-affinity protection. Neither asks for screen pixels.
	var last error
	for _, flags := range []uintptr{0, 2} {
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("窗口捕获超时")
		}
		bounds, e := targetBounds(t, allowOwn)
		if e != nil {
			return nil, e
		}
		if flags == 2 {
			var affinity uint32
			if call(u, "GetWindowDisplayAffinity", t.HWND, ptr(&affinity)) == 0 || affinity != 0 {
				return nil, fmt.Errorf("无法确认窗口捕获保护状态，未尝试其他模式：%v", last)
			}
		}
		var reply uintptr
		if call(u, "SendMessageTimeoutW", t.HWND, 0, 0, 0, 0x23, 250, ptr(&reply)) == 0 {
			return nil, fmt.Errorf("目标窗口未及时响应，未开始捕获")
		}
		rgba, captureErr := renderSelectedWindow(t, bounds, flags)
		next, e := targetBounds(t, allowOwn)
		if e != nil {
			return nil, e
		}
		if next.Size() != bounds.Size() {
			return nil, fmt.Errorf("窗口在捕获过程中改变大小，请重试")
		}
		if captureErr == nil {
			return rgba, nil
		}
		last = captureErr
	}
	return nil, fmt.Errorf("应用无法完整绘制所选窗口（%v），未使用屏幕回退", last)
}

func renderSelectedWindow(t captureWindowTarget, bounds image.Rectangle, flags uintptr) (*image.RGBA, error) {
	canvas, e := newSurface(0, bounds.Dx(), bounds.Dy())
	if e != nil {
		return nil, e
	}
	defer canvas.close()
	pix := canvas.pixels()
	for p := 0; p < len(pix); p += 4 {
		pix[p], pix[p+1], pix[p+2], pix[p+3] = 0xc3, 0x5a, 0xa5, 0
	}
	if call(u, "PrintWindow", t.HWND, canvas.dc, flags) == 0 {
		return nil, fmt.Errorf("PrintWindow 模式 %d 不支持", flags)
	}
	rgba, e := canvas.rgba()
	if e != nil {
		return nil, e
	}
	if uniformImage(rgba) {
		return nil, fmt.Errorf("PrintWindow 模式 %d 返回纯色或受限画面", flags)
	}
	sentinel := 0
	for p := 0; p < len(rgba.Pix); p += 4 {
		if rgba.Pix[p] == 0xa5 && rgba.Pix[p+1] == 0x5a && rgba.Pix[p+2] == 0xc3 {
			sentinel++
		}
	}
	if sentinel > bounds.Dx()*bounds.Dy()/100 {
		return nil, fmt.Errorf("应用没有完整绘制窗口")
	}
	return rgba, nil
}

// Set only by window screenshot. The editor can record this exact source, never its old desktop rectangle.
var editorWindowTarget *captureWindowTarget

var pickerRows []captureWindowTarget
var pickerClass = "QuickSnap.WindowPicker"
var pickerHandle, pickerList uintptr
var pickerDone func(captureWindowTarget)
var pickerProc = syscall.NewCallback(windowPickerProc)
var pickerRegistered bool

var enumeratedWindows []captureWindowTarget
var enumCaptureCallback = syscall.NewCallback(func(h, lp uintptr) uintptr {
	t, e := getCaptureWindowTarget(h)
	if e == nil && t.Title != "" {
		if _, e = windowTargetBounds(t); e == nil {
			enumeratedWindows = append(enumeratedWindows, t)
		}
	}
	return 1
})

func listCaptureWindows() []captureWindowTarget {
	enumeratedWindows = nil
	call(u, "EnumWindows", enumCaptureCallback, 0)
	result := enumeratedWindows
	enumeratedWindows = nil
	sort.SliceStable(result, func(i, j int) bool { return strings.ToLower(result[i].Title) < strings.ToLower(result[j].Title) })
	return result
}
func pickerChild(class, title string, style, ex, id uintptr, x, y, width, height int) uintptr {
	h := call(u, "CreateWindowExW", ex, w(class), w(title), style, i(x), i(y), i(width), i(height), pickerHandle, id, instance, 0)
	if h != 0 {
		call(u, "SendMessageW", h, 0x0030, hfont, 1)
	}
	return h
}
func refreshPicker() {
	pickerRows = listCaptureWindows()
	call(u, "SendMessageW", pickerList, 0x0184, 0, 0) // LB_RESETCONTENT
	for _, t := range pickerRows {
		title := strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(t.Title)
		call(u, "SendMessageW", pickerList, 0x0180, 0, w(title+"  ["+t.Class+"]"))
	}
	// Explicit user selection mandatory; no automatic default target.
}
func closeWindowPicker() {
	h := pickerHandle
	pickerHandle, pickerList = 0, 0
	pickerDone = nil
	pickerRows = nil
	if h != 0 {
		call(u, "DestroyWindow", h)
	}
}
func choosePickerWindow() {
	index := int32(call(u, "SendMessageW", pickerList, 0x0188, 0, 0))
	if index < 0 || int(index) >= len(pickerRows) {
		call(u, "MessageBoxW", pickerHandle, w("请先选中需要捕获的窗口。"), w(Product), 0x40)
		return
	}
	t := pickerRows[index]
	if _, e := windowTargetBounds(t); e != nil {
		call(u, "MessageBoxW", pickerHandle, w(e.Error()), w(Product), 0x30)
		refreshPicker()
		return
	}
	selected := pickerDone
	closeWindowPicker()
	if selected != nil && overlay == 0 && editor == 0 && !recording && !busy {
		selected(t)
	}
}
func windowPickerProc(h uintptr, m uint32, wp, lp uintptr) uintptr {
	switch m {
	case 0x0111: // WM_COMMAND
		id, notification := wp&0xffff, (wp>>16)&0xffff
		switch id {
		case 101:
			if notification == 2 {
				choosePickerWindow()
			} // LBN_DBLCLK
		case 102:
			choosePickerWindow()
		case 103:
			refreshPicker()
		case 104:
			closeWindowPicker()
		}
		return 0
	case 0x0010:
		closeWindowPicker()
		return 0
	}
	return call(u, "DefWindowProcW", h, uintptr(m), wp, lp)
}
func openWindowPicker(onSelected func(captureWindowTarget)) {
	if pickerHandle != 0 {
		call(u, "SetForegroundWindow", pickerHandle)
		return
	}
	if overlay != 0 || editor != 0 || recording || busy {
		return
	}
	if !pickerRegistered {
		name, _ := syscall.UTF16PtrFromString(pickerClass)
		cls := wc{Size: uint32(unsafe.Sizeof(wc{})), Proc: pickerProc, Instance: instance, Cursor: call(u, "LoadCursorW", 0, 32512), Brush: 6, Class: name}
		if call(u, "RegisterClassExW", ptr(&cls)) == 0 {
			msg("无法创建窗口选择器")
			return
		}
		pickerRegistered = true
	}
	pickerDone = onSelected
	pickerHandle = window(pickerClass, "选择要捕获的窗口", 0x00CA0000, 0, 120, 120, 620, 450)
	if pickerHandle == 0 {
		pickerDone = nil
		msg("无法打开窗口选择器")
		return
	}
	pickerChild("STATIC", "选择窗口（只捕获该窗口，不会捕获遮挡它的其他应用）。", 0x50000000, 0, 100, 16, 15, 570, 32)
	pickerList = pickerChild("LISTBOX", "", 0x50210101, 0x200, 101, 16, 52, 570, 285)
	pickerChild("BUTTON", "选择", 0x50010001, 0, 102, 16, 350, 150, 36)
	pickerChild("BUTTON", "刷新列表", 0x50010000, 0, 103, 180, 350, 150, 36)
	pickerChild("BUTTON", "取消", 0x50010000, 0, 104, 344, 350, 150, 36)
	if pickerList == 0 {
		closeWindowPicker()
		msg("无法创建窗口列表")
		return
	}
	refreshPicker()
	call(u, "ShowWindow", pickerHandle, 5)
	call(u, "SetForegroundWindow", pickerHandle)
	call(u, "SetFocus", pickerList)
}
func startWindowScreenshot() {
	openWindowPicker(func(target captureWindowTarget) {
		bounds, e := windowTargetBounds(target)
		if e != nil {
			msg(e.Error())
			return
		}
		im, e := captureWindow(target)
		if e != nil {
			state(e.Error())
			msg(e.Error())
			return
		}
		physicalSelection = bounds
		editorWindowTarget = &target
		base = im
		marks = nil
		active = nil
		openEditor()
	})
}
