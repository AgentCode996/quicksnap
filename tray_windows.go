package main

import (
	"syscall"
	"time"
	"unsafe"
)

const trayCallback = 0x8010
const restoreMessage = 0x8011

var traySettings = restoreTraySettings(nil, false, nil)
var trayAdded, gifWasVisible bool
var taskbarCreated uint32

// NOTIFYICONDATAW, full modern Windows structure (native alignment).
type notifyIconData struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Timeout             uint32
	Title               [64]uint16
	InfoFlags           uint32
	GUID                [16]byte
	BalloonIcon         uintptr
}

func trayData() notifyIconData {
	n := notifyIconData{Window: hwnd, ID: 1, Flags: 7, Callback: trayCallback}
	n.Size = uint32(unsafe.Sizeof(n))
	n.Icon = call(u, "LoadIconW", instance, 1)
	if n.Icon == 0 {
		n.Icon = call(u, "LoadIconW", 0, 32512)
	}
	tip, _ := syscall.UTF16FromString("QuickSnap 轻截 · Ctrl+Alt+A 截图")
	copy(n.Tip[:], tip)
	return n
}

func addTray() bool {
	if trayAdded {
		return true
	}
	n := trayData()
	trayAdded = call(sh, "Shell_NotifyIconW", 0, ptr(&n)) != 0
	return trayAdded
}

func removeTray() {
	if !trayAdded {
		return
	}
	n := trayData()
	call(sh, "Shell_NotifyIconW", 2, ptr(&n))
	trayAdded = false
}

func restoreMain() {
	call(u, "ShowWindow", hwnd, 9)
	call(u, "SetForegroundWindow", hwnd)
	invalidate(hwnd)
}

func onOff(b bool) string {
	if b {
		return "开"
	}
	return "关"
}
func toggleCloseToTray() {
	traySettings.CloseToTray = !traySettings.CloseToTray
	saveConfig()
	invalidate(hwnd)
}
func toggleMinimizedStartup() {
	traySettings.MinimizedStartup = !traySettings.MinimizedStartup
	saveConfig()
	invalidate(hwnd)
}
func closeMain() {
	if !traySettings.CloseToTray || !traySettings.hideOnClose(addTray()) {
		requestExit()
		return
	}
	call(u, "ShowWindow", hwnd, 0)
	if !traySettings.HintShown {
		// Save only after successful tray registration, so a failed shell cannot strand the user.
		traySettings.HintShown = true
		saveConfig()
		n := trayData()
		n.Flags = 0x10
		title, _ := syscall.UTF16FromString("QuickSnap 正在后台运行")
		info, _ := syscall.UTF16FromString("截图快捷键保持可用。点击通知区图标恢复窗口，右键选择退出。")
		copy(n.Title[:], title)
		copy(n.Info[:], info)
		n.InfoFlags = 1
		if call(sh, "Shell_NotifyIconW", 1, ptr(&n)) == 0 {
			msg("QuickSnap 已在后台运行。点击系统通知区图标恢复，右键选择退出。")
		}
	}
}

func requestExit() {
	if scrollHandle != 0 {
		call(u, "SetForegroundWindow", scrollHandle)
		msg("请先完成或取消正在进行的滚动长截图，再退出 QuickSnap。")
		return
	}
	switch decideAppExit(busy, recording) {
	case exitBlockedBusy:
		msg("正在识别文字、保存录制或处理更新，请等待完成后再退出。")
		return
	case exitConfirmRecording:
		if !confirm("正在录制。确定退出并丢弃尚未保存的录制吗？") {
			return
		}
	}
	shutdownApp()
}

func shutdownApp() {
	if scrollHandle != 0 {
		scrollClear()
	}
	closeHistoryDialog()
	closeAllPins()
	closeRecordingSettings()
	closeWindowPicker()
	if recording {
		discardActiveRecording()
	}
	if exportRecording != nil && !busy {
		exportRecording.discard()
		exportRecording = nil
	}
	if overlay != 0 {
		cancelOverlay()
	}
	if editor != 0 {
		closeEditor()
	}
	removeTray()
	call(u, "DestroyWindow", hwnd)
}

func handleTray(event uintptr) {
	switch uint16(event) {
	case 0x0202, 0x0203: // left click / double-click
		restoreMain()
	case 0x0205, 0x007B: // right click / keyboard context menu
		menu := call(u, "CreatePopupMenu")
		if menu == 0 {
			return
		}
		defer call(u, "DestroyMenu", menu)
		gifLabel := "区域录制"
		if recording {
			gifLabel = "停止录制"
		}
		for _, item := range []struct {
			id    uintptr
			label string
		}{
			{1, "打开 QuickSnap"}, {2, "立即截图"}, {3, gifLabel}, {6, "窗口截图"}, {7, "窗口录制"}, {8, "全屏截图（全部显示器）"}, {9, "全屏录制（全部显示器）"},
			{10, "滚动长截图"}, {11, "本地历史"}, {4, "设置"}, {5, "退出"},
		} {
			if item.id == 5 {
				call(u, "AppendMenuW", menu, 0x800, 0, 0)
			}
			flags := uintptr(0)
			if (item.id == 2 || item.id == 3 || item.id == 6 || item.id == 7 || item.id == 8 || item.id == 9 || item.id == 10 || item.id == 11) && (overlay != 0 || editor != 0 || pickerHandle != 0 || recordingSettingsHandle != 0 || busy || (recording && item.id != 3)) {
				flags = 1
			}
			call(u, "AppendMenuW", menu, flags, item.id, w(item.label))
		}
		var pt point
		call(u, "GetCursorPos", ptr(&pt))
		call(u, "SetForegroundWindow", hwnd)
		command := call(u, "TrackPopupMenu", menu, 0x102, i(int(pt.X)), i(int(pt.Y)), 0, hwnd, 0)
		call(u, "PostMessageW", hwnd, 0, 0, 0)
		switch command {
		case 1, 4:
			restoreMain()
		case 2:
			time.Sleep(120 * time.Millisecond)
			startSelection("shot", true)
		case 3:
			if recording {
				finishGIF()
			} else {
				time.Sleep(120 * time.Millisecond)
				startSelection("gif", true)
			}
		case 5:
			requestExit()
		case 6:
			startWindowScreenshot()
		case 7:
			startWindowRecording()
		case 8:
			time.Sleep(120 * time.Millisecond)
			startFullScreenshot()
		case 10:
			startManualScroll()
		case 11:
			openHistoryDialog()
		case 9:
			time.Sleep(120 * time.Millisecond)
			startFullRecording()
		}
	}
}
