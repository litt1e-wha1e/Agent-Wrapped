//go:build linux

package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

type testHost struct{ props *prop.Properties }

func (h *testHost) RegisterStatusNotifierItem(sender dbus.Sender, path string) *dbus.Error {
	h.props.SetMust(watcher, "RegisteredStatusNotifierItems", []string{string(sender) + path})
	return nil
}

func TestLinuxTrayRegistration(t *testing.T) {
	bare := "/StatusNotifierItem"
	if registered([]string{bare}, "name", ":1.42", 1) ||
		registered([]string{":1.43" + bare}, "name", ":1.42", 0) ||
		!registered([]string{bare, bare}, "name", ":1.42", 1) ||
		!registered([]string{":1.42" + bare}, "name", ":1.42", 1) {
		t.Fatal("wrong notification item match")
	}
}

func TestLinuxTray(t *testing.T) {
	// Never take a name or create an icon on the developer's desktop.
	bin, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("no private D-Bus daemon")
	}
	cmd := exec.CommandContext(t.Context(), bin, "--session", "--nofork", "--nopidfile", "--print-address=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Wait() })
	sc := bufio.NewScanner(stdout)
	if !sc.Scan() || sc.Text() == "" {
		t.Fatal("missing private bus address")
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", sc.Text())
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	app := &App{ctx: ctx}
	app.tray.monitor(app)
	app.toTray.Store(true)
	if app.tray.available.Load() || app.beforeClose(ctx) {
		t.Fatal("close must exit without a notification area")
	}
	app = &App{ctx: ctx}
	props, err := prop.Export(bus, watcherPath, prop.Map{watcher: {
		"IsStatusNotifierHostRegistered": {Value: true, Emit: prop.EmitTrue},
		"RegisteredStatusNotifierItems":  {Value: []string{}, Emit: prop.EmitTrue},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := bus.Export(&testHost{props}, watcherPath, watcher); err != nil {
		t.Fatal(err)
	}
	if reply, err := bus.RequestName(watcher, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal("private watcher unavailable", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		app.tray.monitor(app)
	}()
	for !app.tray.available.Load() {
		select {
		case <-done:
			t.Fatal("tray backend stopped before registration")
		case <-ctx.Done():
			t.Fatal("tray registration timed out")
		case <-time.After(10 * time.Millisecond):
		}
	}
	app.tray.update("42 轮")
	service := fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())
	item := bus.Object(service, "/StatusNotifierItem")
	title, err := item.GetProperty("org.kde.StatusNotifierItem.Title")
	if err != nil || title.Value() != "Agent Wrapped" {
		t.Fatal("missing notification item", err)
	}
	props.SetMust(watcher, "IsStatusNotifierHostRegistered", false)
	select {
	case <-done:
		if app.tray.available.Load() {
			t.Fatal("close would hide the window without a host")
		}
	case <-ctx.Done():
		t.Fatal("tray host loss was not detected")
	}
}
