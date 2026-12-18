//go:build linux

package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/energye/systray"
	"github.com/godbus/dbus/v5"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	watcher     = "org.kde.StatusNotifierWatcher"
	watcherPath = "/StatusNotifierWatcher"
)

type trayState struct {
	available atomic.Bool
	mu        sync.Mutex
	text      string
	summary   *systray.MenuItem
}

// StatusNotifierItem sends uncompressed ARGB pixels over D-Bus. Keep the
// notification icon small even when the window icon is a high-DPI PNG.
func trayIcon() []byte {
	src, err := png.Decode(bytes.NewReader(appIconPNG))
	if err != nil {
		return nil
	}
	const size = 64
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			dst.Set(x, y, src.At(x*src.Bounds().Dx()/size, y*src.Bounds().Dy()/size))
		}
	}
	var buf bytes.Buffer
	if png.Encode(&buf, dst) != nil {
		return nil
	}
	return buf.Bytes()
}

func (t *trayState) run(app *App) { go t.monitor(app) }

func (t *trayState) update(text string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.text != text {
		t.text = text
		t.push()
	}
}

func (t *trayState) push() {
	if t.summary != nil && t.text != "" {
		t.summary.SetTitle(t.text)
		systray.SetTooltip("Agent Wrapped\n" + t.text)
	}
}

func (t *trayState) stop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.available.Store(false)
	t.summary = nil
}

// systray v1.0.3 starts a separate D-Bus connection and assumes it succeeded.
// If the session bus disappears between our probe and startup, keep the GUI.
func startTray(start func()) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	start()
	return true
}

// A running session bus alone does not imply a visible system tray.
func trayItems(ctx context.Context, conn *dbus.Conn) ([]string, bool) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var info map[string]dbus.Variant
	err := conn.Object(watcher, watcherPath).
		CallWithContext(ctx, "org.freedesktop.DBus.Properties.GetAll", dbus.FlagNoAutoStart, watcher).Store(&info)
	if err != nil || info["IsStatusNotifierHostRegistered"].Value() != true {
		return nil, false
	}
	items, _ := info["RegisteredStatusNotifierItems"].Value().([]string)
	return items, true
}

func barePaths(items []string) int {
	count := 0
	for _, item := range items {
		if item == "/StatusNotifierItem" {
			count++
		}
	}
	return count
}

func registered(items []string, name, owner string, before int) bool {
	for _, item := range items {
		id := strings.TrimSuffix(item, "/StatusNotifierItem")
		if id == name || id == owner {
			return true
		}
	}
	// GNOME AppIndicator can return just the path supplied by systray.
	// A different app's existing path alone must never enable hiding.
	return barePaths(items) > before
}

func (t *trayState) monitor(app *App) {
	ctx := app.ctx
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return
	}
	defer conn.Close()
	signals := make(chan *dbus.Signal, 16)
	conn.Signal(signals)
	if conn.AddMatchSignalContext(ctx, dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, watcher)) != nil ||
		conn.AddMatchSignalContext(ctx, dbus.WithMatchSender(watcher), dbus.WithMatchObjectPath(watcherPath)) != nil {
		return
	}
	items, host := trayItems(ctx, conn)
	if !host {
		return
	}
	before := barePaths(items)
	icon := trayIcon()
	if len(icon) == 0 {
		return
	}
	// The Linux systray backend is D-Bus only. Prepare its menu before
	// registration and leave the GTK event loop entirely under Wails.
	systray.SetIcon(icon)
	systray.SetTitle("Agent Wrapped")
	systray.SetOnClick(func(systray.IMenu) { go app.show() })
	systray.AddMenuItem("打开 Agent Wrapped", "").Click(func() { go app.show() })
	summary := systray.AddMenuItem("正在同步…", "")
	summary.Disable()
	systray.AddSeparator()
	systray.AddMenuItem("退出", "").Click(func() {
		if !app.quitting.Swap(true) {
			go wr.Quit(ctx)
		}
	})
	start, stop := systray.RunWithExternalLoop(nil, nil)
	if !startTray(start) {
		return
	}
	name := fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())
	var owner string
	if conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, name).Store(&owner) != nil {
		return
	}
	defer stop()
	if conn.AddMatchSignalContext(ctx, dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, name)) != nil {
		return
	}
	defer func() {
		t.stop()
		if ctx.Err() == nil && app.inTray.Load() {
			app.show()
		}
	}()
	t.mu.Lock()
	t.summary = summary
	t.push()
	t.mu.Unlock()
	for ctx.Err() == nil {
		items, host := trayItems(ctx, conn)
		if !host || !registered(items, name, owner, before) {
			return
		}
		before = 0
		t.available.Store(true)
		select {
		case <-ctx.Done():
			return
		case sig, ok := <-signals:
			if !ok || sig.Name == "org.freedesktop.DBus.NameOwnerChanged" {
				return
			}
		}
	}
}

func showStartupError() {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return
	}
	defer conn.Close()
	const notifications = "org.freedesktop.Notifications"
	conn.Object(notifications, "/org/freedesktop/Notifications").
		CallWithContext(ctx, notifications+".Notify", 0, "Agent Wrapped", uint32(0), "dialog-error",
			"Agent Wrapped 无法启动", "请检查本地数据目录的写入权限和 WebKitGTK 4.1 运行环境。",
			[]string{}, map[string]dbus.Variant{}, int32(-1))
}
