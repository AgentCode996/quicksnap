package main

import "testing"

func TestTraySettingsMigration(t *testing.T) {
	p := restoreTraySettings(nil, false, nil)
	if !p.CloseToTray || p.MinimizedStartup || p.HintShown || !p.hideOnClose(true) || p.hideOnClose(false) {
		t.Fatal("old configuration should hide only with available tray")
	}
	no, yes := false, true
	p = restoreTraySettings(&no, true, &yes)
	if p.CloseToTray || !p.MinimizedStartup || !p.HintShown || p.hideOnClose(true) {
		t.Fatal("explicit preferences not preserved")
	}
}
