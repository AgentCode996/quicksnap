package main

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestTrayNotifyIconLayout(t *testing.T) {
	var n notifyIconData
	if unsafe.Sizeof(uintptr(0)) == 8 && (unsafe.Sizeof(n) != 976 || unsafe.Offsetof(n.Icon) != 32 || unsafe.Offsetof(n.Tip) != 40) {
		t.Fatalf("invalid x64 NOTIFYICONDATAW layout: size %d icon %d tip %d", unsafe.Sizeof(n), unsafe.Offsetof(n.Icon), unsafe.Offsetof(n.Tip))
	}
}

// Use a synthetic window only. No screenshots, recording, or user config reads.
// The cloud Windows runner may lack Explorer's notification area; in that case
// this interactive-path test is skipped, not reported as a real UI pass.
func TestTrayMainCloseRestoreSmoke(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	oldHwnd, oldInstance, oldSettings := hwnd, instance, traySettings
	instance = call(k, "GetModuleHandleW", 0)
	class := "QuickSnap.TraySmoke"
	register(class)
	hwnd = window(class, "QuickSnap tray smoke", 0x00CA0000, 0, 100, 100, 200, 140)
	if hwnd == 0 {
		t.Fatal("synthetic window creation failed")
	}
	h := hwnd
	traySettings = trayPreferences{CloseToTray: true, HintShown: true}
	defer func() {
		removeTray()
		// Not the main window during teardown, so don't post WM_QUIT.
		hwnd = oldHwnd
		call(u, "DestroyWindow", h)
		instance, traySettings = oldInstance, oldSettings
	}()
	if !addTray() {
		t.Skip("Explorer notification area unavailable")
	}
	call(u, "ShowWindow", hwnd, 4)
	call(u, "SendMessageW", hwnd, 0x0010, 0, 0)
	if call(u, "IsWindow", hwnd) == 0 || call(u, "IsWindowVisible", hwnd) != 0 || !trayAdded {
		t.Fatal("WM_CLOSE should hide, not destroy, the real Win32 window")
	}
	call(u, "SendMessageW", hwnd, restoreMessage, 0, 0)
	if call(u, "IsWindowVisible", hwnd) == 0 {
		t.Fatal("restore message did not make main window visible")
	}
	removeTray()
	if trayAdded {
		t.Fatal("tray wasn't cleaned")
	}
}
