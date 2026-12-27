package main

import (
	"os"
	"path/filepath"
)

// Open the installed, offline manual using Windows' local HTML association.
// A portable binary without its companion manual remains usable.
func openUserGuide() {
	exe, err := os.Executable()
	if err == nil {
		manual := filepath.Join(filepath.Dir(exe), "Help.html")
		if info, e := os.Stat(manual); e == nil && info.Mode().IsRegular() {
			if call(sh, "ShellExecuteW", hwnd, w("open"), w(manual), 0, w(filepath.Dir(exe)), 1) > 32 {
				return
			}
		}
	}
	msg("使用手册未找到。请完整解压便携包或使用安装向导。\nCtrl+Alt+A 区域截图，Ctrl+Alt+G 录制/停止；主界面或托盘可选择窗口及全屏模式。")
}
