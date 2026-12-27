package main

import (
	"fmt"
	"image"
	"syscall"
	"time"
)

func canStartFullDesktop() bool {
	return hwnd != 0 && overlay == 0 && editor == 0 && pickerHandle == 0 && recordingSettingsHandle == 0 && !recording && !busy
}

func captureStableFullDesktop(r image.Rectangle) (*image.RGBA, error) {
	im, e := fullDesktopFrame(r, virtualScreen(), capture)
	if e == nil && virtualScreen() != r {
		return nil, fmt.Errorf("显示器布局在捕获中改变，已丢弃当前帧")
	}
	return im, e
}

func startFullScreenshot() {
	if !canStartFullDesktop() {
		return
	}
	visible := call(u, "IsWindowVisible", hwnd) != 0 && call(u, "IsIconic", hwnd) == 0
	if visible {
		call(u, "ShowWindow", hwnd, 0)
		call(syscall.NewLazyDLL("dwmapi.dll"), "DwmFlush")
		time.Sleep(180 * time.Millisecond)
	}
	desktopBounds := virtualScreen()
	im, e := captureStableFullDesktop(desktopBounds)
	if visible {
		call(u, "ShowWindow", hwnd, 7)
	}
	if e != nil {
		state(e.Error())
		msg(e.Error())
		return
	}
	physicalSelection = desktopBounds
	editorWindowTarget = nil
	base = im
	marks = nil
	active = nil
	openEditor()
}

func startFullRecording() {
	if !canStartFullDesktop() {
		return
	}
	desktopBounds := virtualScreen()
	if desktopBounds.Empty() {
		msg("当前没有可录制的显示器")
		return
	}
	first := true
	beginRecordingSource(desktopBounds, func() (image.Image, error) {
		if first {
			first = false
			call(syscall.NewLazyDLL("dwmapi.dll"), "DwmFlush")
			time.Sleep(120 * time.Millisecond)
		}
		return captureStableFullDesktop(desktopBounds)
	})
}
