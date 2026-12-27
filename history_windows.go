package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var historyDialogHandle, historyList, historyStatus, historyToggle uintptr
var historyDialogRows []historyEntry
var historyDialogStore historyStore
var historyDialogRegistered bool
var historyDialogClass = "QuickSnap.LocalHistory"
var historyDialogProc = syscall.NewCallback(historyDialogWndProc)

func currentHistory() historyStore {
	// LocalAppData only, never roaming AppData, never write to redirected
	// network paths; the dedicated root is created only when explicitly enabled.
	dir := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(dir) || strings.HasPrefix(dir, "\\") {
		return historyStore{}
	}
	return historyStore{filepath.Join(dir, filepath.Base(cfgDir)+"-History")}
}
func historyMsg(s string) {
	call(u, "MessageBoxW", historyDialogHandle, w(s), w("本机截图历史"), 0x40)
}
func historyConfirm(s string) bool {
	return call(u, "MessageBoxW", historyDialogHandle, w(s), w("本机截图历史"), 0x24) == 6
}

func recordHistoryAfterOutput(im *image.RGBA) {
	if !currentHistory().enabled() {
		return
	}
	if _, e := currentHistory().appendImage(im, time.Now()); e != nil {
		msg("本次导出已成功，但本地历史未完全更新：" + e.Error())
	}
}
func addCurrentToHistory() {
	if !currentHistory().enabled() {
		msg("本地历史默认关闭。请在主窗口或通知区打开“本地历史”，明确开启后才可添加。")
		return
	}
	im, e := canonicalExportImage()
	if e != nil {
		msg(e.Error())
		return
	}
	if !confirm("将此截图的最终扁平图保存到仅本机的历史记录？") {
		return
	}
	if saved, e := currentHistory().appendImage(im, time.Now()); e != nil {
		msg(e.Error())
	} else if saved {
		state("当前最终截图已添加到本地历史")
		msg("已添加到本地历史")
	}
}
func historyChild(cls, text string, style, ex, id uintptr, x, y, ww, hh int) uintptr {
	h := call(u, "CreateWindowExW", ex, w(cls), w(text), style, i(x), i(y), i(ww), i(hh), historyDialogHandle, id, instance, 0)
	if h != 0 {
		call(u, "SendMessageW", h, 0x0030, hfont, 1)
	}
	return h
}
func refreshHistoryDialog() {
	store := historyDialogStore
	enabled := store.enabled()
	if enabled {
		if e := store.prune(time.Now()); e != nil {
			historyMsg(e.Error())
		}
	}
	title := "当前已关闭 · 不记录新的截图"
	toggle := "开启历史"
	if enabled {
		title = "当前已开启 · 仅成功复制/保存后的最终图"
		toggle = "关闭历史"
	}
	call(u, "SetWindowTextW", historyStatus, w(title))
	call(u, "SetWindowTextW", historyToggle, w(toggle))
	call(u, "SendMessageW", historyList, 0x0184, 0, 0)
	rows, e := store.entries()
	historyDialogRows = rows
	if e != nil {
		historyMsg(e.Error())
		return
	}
	for _, entry := range rows {
		label := fmt.Sprintf("%s · %s", entry.modified.Local().Format("2006-01-02 15:04:05"), prettySize(int(entry.size)))
		call(u, "SendMessageW", historyList, 0x0180, 0, w(label))
	}
}
func closeHistoryDialog() {
	h := historyDialogHandle
	historyDialogHandle = 0
	historyDialogRows = nil
	historyDialogStore = historyStore{}
	if h != 0 {
		call(u, "DestroyWindow", h)
	}
}
func selectedHistory() (historyEntry, bool) {
	n := int32(call(u, "SendMessageW", historyList, 0x0188, 0, 0))
	if n < 0 || int(n) >= len(historyDialogRows) {
		historyMsg("请先选择一条历史记录")
		return historyEntry{}, false
	}
	return historyDialogRows[n], true
}
func openSelectedHistory() {
	entry, ok := selectedHistory()
	if !ok {
		return
	}
	if busy || recording || editor != 0 || overlay != 0 {
		historyMsg("请先结束当前截图或录制")
		return
	}
	im, e := historyDialogStore.open(entry.name)
	if e != nil {
		historyMsg(e.Error())
		return
	}
	closeHistoryDialog()
	base = im
	marks = nil
	active = nil
	physicalSelection = image.Rectangle{}
	editorWindowTarget = nil
	openEditor()
}
func historyDialogWndProc(h uintptr, m uint32, wp, lp uintptr) uintptr {
	switch m {
	case 0x0111:
		switch wp & 0xffff {
		case 101:
			if wp>>16&0xffff == 2 {
				openSelectedHistory()
			}
		case 102:
			enabled := historyDialogStore.enabled()
			if !enabled {
				if !historyConfirm("开启后，仅成功复制或保存的最终图会额外写入本机历史（包括未打码的最终图）。默认保留最多 50 张、7 天、100 MB；不会上传。确定开启？") {
					return 0
				}
			} else if !historyConfirm("关闭后停止新增历史，已有图片仍保留。确定关闭？") {
				return 0
			}
			if e := historyDialogStore.setEnabled(!enabled); e != nil {
				historyMsg(e.Error())
				return 0
			}
			if enabled && historyConfirm("是否同时删除现有本地历史？（选择否保留）") && historyConfirm("再次确认删除全部本地历史图片，不可撤销？") {
				if e := historyDialogStore.clear(); e != nil {
					historyMsg(e.Error())
				}
			}
			refreshHistoryDialog()
		case 103:
			openSelectedHistory()
		case 104:
			entry, ok := selectedHistory()
			if ok && historyConfirm("删除选中的本地历史图片？") {
				if e := historyDialogStore.delete(entry.name); e != nil {
					historyMsg(e.Error())
				}
				refreshHistoryDialog()
			}
		case 105:
			if historyConfirm("清空现有本地历史图片？") && historyConfirm("再次确认：清空历史，不可撤销。") {
				if e := historyDialogStore.clear(); e != nil {
					historyMsg(e.Error())
				}
				refreshHistoryDialog()
			}
		case 106:
			closeHistoryDialog()
		}
		return 0
	case 0x0010:
		closeHistoryDialog()
		return 0
	}
	return call(u, "DefWindowProcW", h, uintptr(m), wp, lp)
}
func openHistoryDialog() {
	store := currentHistory()
	openHistoryDialogForStore(store, store.directory())
}

// The displayed path can be a privacy-safe fixture label, while all operations
// remain bound to the explicitly supplied store.
func openHistoryDialogForStore(store historyStore, displayPath string) {
	if historyDialogHandle != 0 {
		call(u, "SetForegroundWindow", historyDialogHandle)
		return
	}
	if busy || recording || editor != 0 || overlay != 0 || pickerHandle != 0 || recordingSettingsHandle != 0 {
		return
	}
	if !historyDialogRegistered {
		name, _ := syscall.UTF16PtrFromString(historyDialogClass)
		cl := wc{Size: uint32(unsafe.Sizeof(wc{})), Proc: historyDialogProc, Instance: instance, Cursor: call(u, "LoadCursorW", 0, 32512), Brush: 6, Class: name}
		if call(u, "RegisterClassExW", ptr(&cl)) == 0 {
			msg("无法打开本机历史")
			return
		}
		historyDialogRegistered = true
	}
	historyDialogHandle = window(historyDialogClass, "QuickSnap · 本机截图历史（不上传）", 0x00CA0000, 0, 100, 75, 610, 530)
	if historyDialogHandle == 0 {
		msg("无法创建历史窗口")
		return
	}
	historyDialogStore = store
	historyStatus = historyChild("STATIC", "", 0x50000000, 0, 100, 16, 12, 555, 28)
	historyChild("STATIC", "保留上限：50 张 / 7 天 / 100 MB；仅开启时清理过期记录。", 0x50000000, 0, 107, 16, 45, 555, 28)
	historyChild("STATIC", displayPath, 0x50000000, 0, 108, 16, 75, 555, 50)
	historyList = historyChild("LISTBOX", "", 0x50210101, 0x200, 101, 16, 132, 555, 230)
	historyToggle = historyChild("BUTTON", "开启历史", 0x50010000, 0, 102, 16, 378, 150, 34)
	historyChild("BUTTON", "打开编辑", 0x50010001, 0, 103, 180, 378, 150, 34)
	historyChild("BUTTON", "删除选中", 0x50010000, 0, 104, 344, 378, 150, 34)
	historyChild("BUTTON", "清空全部", 0x50010000, 0, 105, 16, 424, 150, 34)
	historyChild("BUTTON", "关闭窗口", 0x50010000, 0, 106, 180, 424, 150, 34)
	if historyList == 0 {
		closeHistoryDialog()
		msg("无法创建历史列表")
		return
	}
	refreshHistoryDialog()
	call(u, "ShowWindow", historyDialogHandle, 5)
	call(u, "SetForegroundWindow", historyDialogHandle)
}
