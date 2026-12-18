//go:build darwin && cgo

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework UniformTypeIdentifiers
#include <stdlib.h>
void awMenuInstall(void);
void awMenuUpdate(const char *text);
void awMenuRemove(void);
void awStartupError(void);
*/
import "C"

import (
	"sync"
	"sync/atomic"
	"unsafe"
)

type trayState struct {
	available atomic.Bool
	mu        sync.Mutex
	text      string
}

// NSApplication owns a single menu bar. Keep Go pointers on the Go side of
// the bridge. Wails owns the main thread and the only AppKit event loop.
var menuApp atomic.Pointer[App]

func (t *trayState) run(app *App) {
	menuApp.Store(app)
	C.awMenuInstall()
}

func (t *trayState) stop() {
	menuApp.Store(nil)
	t.available.Store(false)
	C.awMenuRemove()
}

func (t *trayState) update(text string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.text != text {
		t.text = text
		t.push()
	}
}

func (t *trayState) push() {
	if !t.available.Load() || t.text == "" {
		return
	}
	s := C.CString(t.text)
	C.awMenuUpdate(s)
	C.free(unsafe.Pointer(s))
}

//export awMenuReady
func awMenuReady() {
	if app := menuApp.Load(); app != nil && !app.quitting.Load() {
		t := &app.tray
		t.mu.Lock()
		t.available.Store(true)
		t.push()
		t.mu.Unlock()
	}
}

//export awMenuShouldHide
func awMenuShouldHide() C.int {
	if app := menuApp.Load(); app != nil && app.ready.Load() && !app.quitting.Load() &&
		app.tray.available.Load() && app.toTray.Load() {
		app.inTray.Store(true)
		return 1
	}
	return 0
}

//export awMenuOpen
func awMenuOpen() {
	if app := menuApp.Load(); app != nil {
		go app.show()
	}
}

//export awMenuUnhidden
func awMenuUnhidden() {
	// Dock / Cmd+Tab already restored the window. Only reconcile the data.
	if app := menuApp.Load(); app != nil && !app.quitting.Load() && app.inTray.Load() {
		go app.resumeFromTray()
	}
}

func showStartupError() { C.awStartupError() }
