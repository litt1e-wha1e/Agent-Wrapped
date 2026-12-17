package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"

	"agentwrapped/internal/data"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var web embed.FS

type App struct {
	live     liveState
	ctx      context.Context
	cancel   context.CancelFunc
	db       *data.Store
	tray     trayState
	ready    atomic.Bool
	inTray   atomic.Bool
	quitting atomic.Bool
	toTray   atomic.Bool
	scanning atomic.Bool
}

func (a *App) show() {
	if !a.ready.Load() || a.quitting.Load() {
		return
	}
	wr.WindowShow(a.ctx)
	if a.inTray.Swap(false) {
		a.live.mu.Lock()
		updated := a.live.latest.Updated
		a.live.mu.Unlock()
		wr.EventsEmit(a.ctx, "watch-update", map[string]int64{"updated": updated})
	}
	if wr.WindowIsMinimised(a.ctx) {
		wr.WindowUnminimise(a.ctx)
	}
}
func (a *App) startup(ctx context.Context) {
	a.ctx, a.cancel = context.WithCancel(ctx)
	a.toTray.Store(a.db.Config().Tray)
	a.startClock()
}
func (a *App) beforeClose(ctx context.Context) bool {
	if !a.quitting.Load() && a.tray.available.Load() && a.toTray.Load() {
		a.inTray.Store(true)
		wr.WindowHide(ctx)
		return true
	}
	a.quitting.Store(true)
	return false
}
func (a *App) shutdown(_ context.Context) {
	a.ready.Store(false)
	a.quitting.Store(true)
	if a.cancel != nil {
		a.cancel()
	}
	a.live.mu.Lock()
	a.stopWatchLocked()
	a.live.mu.Unlock()
	a.live.workers.Wait()
	a.tray.stop()
}
func launch(testing bool) error {
	user, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(user, "AgentWrapped")
	var test *selfTest
	if testing {
		dir, err = os.MkdirTemp("", "aw-synthetic-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		test = &selfTest{dir: dir, failed: true}
	}
	store, err := data.Open(filepath.Join(dir, "Data"))
	if err != nil {
		return err
	}
	defer store.Close()
	if test != nil {
		if err := test.prepare(store); err != nil {
			return err
		}
	}
	assets, err := fs.Sub(web, "frontend/dist")
	if err != nil {
		return err
	}
	app := &App{db: store}
	opt := &options.App{
		Title: "Agent Wrapped", Width: 1360, Height: 910, MinWidth: 928, MinHeight: 640,
		BackgroundColour: options.NewRGB(16, 17, 21),
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup, OnDomReady: func(ctx context.Context) {
			if test != nil {
				test.run(ctx)
				return
			}
			if app.ready.CompareAndSwap(false, true) {
				app.tray.run(app)
			}
		},
		OnBeforeClose: app.beforeClose, OnShutdown: app.shutdown,
		Bind: []interface{}{app},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "41d3f540-14ed-4f7f-a78e-b50b1e330baa",
			OnSecondInstanceLaunch: func(_ options.SecondInstanceData) { app.show() },
		},
		DragAndDrop: &options.DragAndDrop{DisableWebViewDrop: true},
		Windows: &windows.Options{
			WebviewUserDataPath: filepath.Join(dir, "WebView2"),
			DisablePinchZoom:    true, WindowClassName: "AgentWrappedWindow",
			Theme: windows.Dark, CustomTheme: &windows.ThemeSettings{
				DarkModeTitleBar: windows.RGB(22, 23, 29), DarkModeTitleText: windows.RGB(227, 227, 237),
				DarkModeTitleBarInactive: windows.RGB(22, 23, 29), DarkModeTitleTextInactive: windows.RGB(161, 161, 175),
				LightModeTitleBar: windows.RGB(252, 252, 254), LightModeTitleText: windows.RGB(32, 33, 52),
				LightModeTitleBarInactive: windows.RGB(252, 252, 254), LightModeTitleTextInactive: windows.RGB(97, 100, 121),
			},
		},
	}
	if test != nil {
		opt.StartHidden = true
		opt.SingleInstanceLock = nil
	}
	if err := wails.Run(opt); err != nil {
		return err
	}
	if test != nil && test.failed {
		return errSelfTest
	}
	return nil
}
func main() {
	testing := len(os.Args) == 2 && os.Args[1] == "--self-test"
	if err := launch(testing); err != nil {
		fmt.Fprintln(os.Stderr, "Agent Wrapped: launch failed.", err)
		if !testing {
			showStartupError()
		}
		os.Exit(1)
	}
}
