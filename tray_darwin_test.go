//go:build darwin && cgo

package main

import "testing"

func TestMacCloseAndQuit(t *testing.T) {
	app := &App{}
	defer menuApp.Store(nil)
	menuApp.Store(app)
	app.ready.Store(true)
	app.toTray.Store(true)
	if awMenuShouldHide() != 0 || app.inTray.Load() {
		t.Fatal("must not hide until menu is available")
	}
	awMenuReady()
	app.toTray.Store(false)
	if awMenuShouldHide() != 0 || app.inTray.Load() {
		t.Fatal("window close should quit when the preference is off")
	}
	app.toTray.Store(true)
	if awMenuShouldHide() != 1 || !app.inTray.Load() {
		t.Fatal("expected window close to enter menu-bar mode")
	}
	if app.beforeClose(t.Context()) || !app.quitting.Load() || awMenuShouldHide() != 0 {
		t.Fatal("application quit must take precedence over close-to-menu")
	}
}
