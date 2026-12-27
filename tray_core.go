package main

type trayPreferences struct {
	CloseToTray, HintShown, MinimizedStartup bool
}

func restoreTraySettings(close *bool, hint bool, minimized *bool) trayPreferences {
	t := trayPreferences{CloseToTray: true, HintShown: hint}
	if close != nil {
		t.CloseToTray = *close
	}
	if minimized != nil {
		t.MinimizedStartup = *minimized
	}
	return t
}

func (t trayPreferences) hideOnClose(available bool) bool {
	return t.CloseToTray && available
}
