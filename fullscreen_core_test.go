package main

import (
	"image"
	"testing"
)

func TestFullDesktopNegativeOriginAndTopology(t *testing.T) {
	desktop := image.Rect(-1920, -120, 2560, 1440)
	calls := 0
	source := func(r image.Rectangle) (*image.RGBA, error) {
		calls++
		if r != desktop {
			t.Fatalf("cropped/relocated rectangle: %v", r)
		}
		return image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy())), nil
	}
	im, e := fullDesktopFrame(desktop, desktop, source)
	if e != nil || im.Bounds().Size() != desktop.Size() || calls != 1 {
		t.Fatalf("full desktop capture %v %v %d", im, e, calls)
	}
	if _, e = fullDesktopFrame(desktop, image.Rect(0, 0, 2560, 1440), source); e == nil || calls != 1 {
		t.Fatal("display change captured unintended new rectangle")
	}
	if _, e = fullDesktopFrame(desktop, desktop, func(image.Rectangle) (*image.RGBA, error) { return image.NewRGBA(image.Rect(0, 0, 1, 1)), nil }); e == nil {
		t.Fatal("wrong frame size accepted")
	}
}
func TestExplicitExitPolicy(t *testing.T) {
	if decideAppExit(false, false) != exitProceed || decideAppExit(false, true) != exitConfirmRecording || decideAppExit(true, true) != exitBlockedBusy || decideAppExit(true, false) != exitBlockedBusy {
		t.Fatal("incorrect shutdown decision")
	}
	p := restoreTraySettings(nil, false, nil)
	if !p.hideOnClose(true) || p.hideOnClose(false) {
		t.Fatal("default cannot hide without tray")
	}
	disabled := false
	p = restoreTraySettings(&disabled, false, nil)
	if p.hideOnClose(true) {
		t.Fatal("explicit close preference lost")
	}
}
