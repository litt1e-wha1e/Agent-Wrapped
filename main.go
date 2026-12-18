package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"

	"agentwrapped/internal/data"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var web embed.FS

//go:embed build/macos/AppIcon.png
var appIconPNG []byte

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
	if runtime.GOOS == "darwin" {
		wr.Show(a.ctx)
	}
	wr.WindowShow(a.ctx)
	a.resumeFromTray()
	if runtime.GOOS == "darwin" || wr.WindowIsMinimised(a.ctx) {
		wr.WindowUnminimise(a.ctx)
	}
}
func (a *App) resumeFromTray() {
	if a.inTray.Swap(false) {
		a.live.mu.Lock()
		updated := a.live.latest.Updated
		a.live.mu.Unlock()
		wr.EventsEmit(a.ctx, "watch-update", map[string]int64{"updated": updated})
	}
}
func (a *App) startup(ctx context.Context) {
	a.ctx, a.cancel = context.WithCancel(ctx)
	a.toTray.Store(a.db.Config().Tray)
	a.startClock()
}
func (a *App) beforeClose(ctx context.Context) bool {
	// On macOS the window delegate handles the red close button separately.
	// Cmd+Q and the application menu must always be able to quit.
	if runtime.GOOS != "darwin" && !a.quitting.Load() && a.tray.available.Load() && a.toTray.Load() {
		a.inTray.Store(true)
		wr.WindowHide(ctx)
		// The StatusNotifier host may have exited while GTK hid the window.
		if runtime.GOOS == "linux" && !a.tray.available.Load() {
			go a.show()
		}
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
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		// Keep preferences outside purgeable cache directories.
		user, err = os.UserConfigDir()
	}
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
			if !app.ready.CompareAndSwap(false, true) {
				return
			}
			if test == nil || runtime.GOOS == "darwin" {
				app.tray.run(app)
			}
			if test != nil {
				test.run(ctx, app)
			}
		},
		OnBeforeClose: app.beforeClose, OnShutdown: app.shutdown,
		Bind: []interface{}{app},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "41d3f540-14ed-4f7f-a78e-b50b1e330baa",
			OnSecondInstanceLaunch: func(_ options.SecondInstanceData) { app.show() },
		},
		DragAndDrop: &options.DragAndDrop{DisableWebViewDrop: true},
		Linux:       &linux.Options{ProgramName: "agent-wrapped", WebviewGpuPolicy: linux.WebviewGpuPolicyNever, Icon: appIconPNG},
		Mac: &mac.Options{
			About:       &mac.AboutInfo{Title: "Agent Wrapped", Message: "本机 AI 使用统计与个人回顾\nMIT License · Agent Wrapped contributors"},
			DisableZoom: true,
		},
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
		// WebKit may suspend timers in a hidden WKWebView. The isolated
		// macOS and Linux smoke tests run in their own GUI sessions.
		opt.StartHidden = runtime.GOOS == "windows"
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
