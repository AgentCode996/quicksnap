package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"unsafe"
)

var recordingPrefs = defaultRecordingPreferences()
var recordingSettingsHandle uintptr
var recordingSettingsRegistered bool
var recordingSettingsProc = syscall.NewCallback(recordingSettingsWndProc)
var recFormatBox, recSizeBox, recFPSBox, recQualityBox, recWidthEdit, recHeightEdit uintptr

const recSettingsClass = "QuickSnap.RecordingSettings"

var sizeKeys = []string{"light", "original", "480p", "720p", "1080p", "custom"}
var fpsChoices = []int{5, 10, 15, 24, 30, 60}
var qualityKeys = []string{"small", "balanced", "high"}

func loadRecordingPrefs() {
	if b, e := os.ReadFile(filepath.Join(cfgDir, "recording.json")); e == nil {
		if json.Unmarshal(b, &recordingPrefs) != nil {
			recordingPrefs = defaultRecordingPreferences()
		}
	}
	recordingPrefs = recordingPrefs.normalized()
}
func saveRecordingPrefs() error {
	b, e := json.MarshalIndent(recordingPrefs, "", "  ")
	if e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(cfgDir, "recording.json"), b, 0600)
}
func settingsIndex(items []string, v string) int {
	for i, s := range items {
		if s == v {
			return i
		}
	}
	return 0
}
func recChild(cls, title string, styles, ex, id uintptr, x, y, width, height int) uintptr {
	h := call(u, "CreateWindowExW", ex, w(cls), w(title), styles, i(x), i(y), i(width), i(height), recordingSettingsHandle, id, instance, 0)
	if h != 0 {
		call(u, "SendMessageW", h, 0x30, hfont, 1)
	}
	return h
}
func recCombo(x, y int, items []string, index int) uintptr {
	h := recChild("COMBOBOX", "", 0x50210003, 0, 0, x, y, 245, 210)
	for _, s := range items {
		call(u, "SendMessageW", h, 0x143, 0, w(s))
	}
	call(u, "SendMessageW", h, 0x14e, uintptr(index), 0)
	return h
}
func recLabel(text string, y int) { recChild("STATIC", text, 0x50000000, 0, 0, 18, y, 108, 27) }
func readRecEdit(h uintptr) int {
	var buf [32]uint16
	call(u, "GetWindowTextW", h, ptr(&buf[0]), 32)
	v, _ := strconv.Atoi(syscall.UTF16ToString(buf[:]))
	return v
}
func recSelection(h uintptr, n int) int {
	v := int(call(u, "SendMessageW", h, 0x147, 0, 0))
	if v < 0 || v >= n {
		return 0
	}
	return v
}
func closeRecordingSettings() {
	if recordingSettingsHandle != 0 {
		h := recordingSettingsHandle
		recordingSettingsHandle = 0
		call(u, "DestroyWindow", h)
	}
}
func openRecordingSettings() {
	if recordingSettingsHandle != 0 {
		call(u, "SetForegroundWindow", recordingSettingsHandle)
		return
	}
	if recording || busy || overlay != 0 || editor != 0 || pickerHandle != 0 {
		return
	}
	if !recordingSettingsRegistered {
		name, _ := syscall.UTF16PtrFromString(recSettingsClass)
		cl := wc{Size: uint32(unsafe.Sizeof(wc{})), Proc: recordingSettingsProc, Instance: instance, Cursor: call(u, "LoadCursorW", 0, 32512), Brush: 6, Class: name}
		if call(u, "RegisterClassExW", ptr(&cl)) == 0 {
			msg("无法打开录制设置")
			return
		}
		recordingSettingsRegistered = true
	}
	recordingSettingsHandle = window(recSettingsClass, "录制设置", 0x00CA0000, 0, 130, 95, 430, 470)
	if recordingSettingsHandle == 0 {
		return
	}
	p := recordingPrefs.normalized()
	recLabel("默认格式", 20)
	recFormatBox = recCombo(135, 16, []string{"GIF 动图", "MP4 视频"}, settingsIndex([]string{"gif", "mp4"}, p.Format))
	recLabel("输出分辨率", 66)
	recSizeBox = recCombo(135, 62, []string{"轻量（960×640）", "原始尺寸（安全上限）", "480p（854×480）", "720p（1280×720）", "1080p（1920×1080）", "自定义宽高"}, settingsIndex(sizeKeys, p.Resolution))
	recLabel("自定义宽高", 111)
	recWidthEdit = recChild("EDIT", strconv.Itoa(p.Width), 0x50812000, 0x200, 0, 135, 107, 106, 27)
	recChild("STATIC", "×", 0x50000000, 0, 0, 247, 111, 20, 27)
	recHeightEdit = recChild("EDIT", strconv.Itoa(p.Height), 0x50812000, 0x200, 0, 270, 107, 110, 27)
	fpsidx := 0
	for j, v := range fpsChoices {
		if v == p.FPS {
			fpsidx = j
		}
	}
	recLabel("目标帧率", 157)
	recFPSBox = recCombo(135, 153, []string{"5 FPS（轻量）", "10 FPS", "15 FPS", "24 FPS", "30 FPS", "60 FPS（高负载）"}, fpsidx)
	recLabel("画质 / 大小", 202)
	recQualityBox = recCombo(135, 198, []string{"较小文件", "均衡", "较高画质"}, settingsIndex(qualityKeys, p.Quality))
	recChild("STATIC", "保持比例，不放大来源；自定义宽高为最大范围。原始上限 4096 边长、约 830 万像素。实际 FPS 取决于硬件和磁盘；GIF 高帧率受播放器限制。", 0x50000000, 0, 0, 18, 242, 374, 95)
	recChild("BUTTON", "保存设置", 0x50010001, 0, 201, 35, 352, 150, 38)
	recChild("BUTTON", "取消", 0x50010000, 0, 202, 215, 352, 150, 38)
	call(u, "ShowWindow", recordingSettingsHandle, 5)
	call(u, "SetForegroundWindow", recordingSettingsHandle)
}
func recordingSettingsWndProc(h uintptr, m uint32, wp, lp uintptr) uintptr {
	switch m {
	case 0x0111:
		switch uint16(wp) {
		case 201:
			p := recordingPreferences{Format: []string{"gif", "mp4"}[recSelection(recFormatBox, 2)], Resolution: sizeKeys[recSelection(recSizeBox, len(sizeKeys))], Width: readRecEdit(recWidthEdit), Height: readRecEdit(recHeightEdit), FPS: fpsChoices[recSelection(recFPSBox, len(fpsChoices))], Quality: qualityKeys[recSelection(recQualityBox, len(qualityKeys))]}
			if p.Resolution == "custom" && (p.Width < 16 || p.Width > 4096 || p.Height < 16 || p.Height > 4096) {
				call(u, "MessageBoxW", h, w("自定义宽高须在 16–4096 像素之间。"), w("录制设置"), 0x30)
				return 0
			}
			old := recordingPrefs
			recordingPrefs = p.normalized()
			if e := saveRecordingPrefs(); e != nil {
				recordingPrefs = old
				msg("无法保存录制设置：" + e.Error())
				return 0
			}
			closeRecordingSettings()
			state(fmt.Sprintf("录制设置已保存 · %s / 目标 %d FPS", recordingPrefs.Format, recordingPrefs.FPS))
		case 202:
			closeRecordingSettings()
		}
		return 0
	case 0x0010:
		closeRecordingSettings()
		return 0
	}
	return call(u, "DefWindowProcW", h, uintptr(m), wp, lp)
}
