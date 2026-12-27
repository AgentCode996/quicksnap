package main

import (
	"fmt"
	"image"
)

// Full desktop capture owns the complete virtual rectangle, including any
// negative monitor origins. Do not reinterpret it as a primary-only rectangle.
func fullDesktopFrame(expected, current image.Rectangle, captureFrame func(image.Rectangle) (*image.RGBA, error)) (*image.RGBA, error) {
	if expected.Empty() || expected != current {
		return nil, fmt.Errorf("显示器布局或尺寸已改变，请重新选择全屏")
	}
	im, e := captureFrame(expected)
	if e != nil {
		return nil, e
	}
	if im == nil || im.Bounds().Size() != expected.Size() {
		return nil, fmt.Errorf("全屏画面尺寸与选定桌面不一致")
	}
	return im, nil
}

type appExitDecision int

const (
	exitProceed appExitDecision = iota
	exitBlockedBusy
	exitConfirmRecording
)

func decideAppExit(busy, recording bool) appExitDecision {
	if busy {
		return exitBlockedBusy
	}
	if recording {
		return exitConfirmRecording
	}
	return exitProceed
}
