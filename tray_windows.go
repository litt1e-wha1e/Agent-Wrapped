//go:build windows

package main

import (
	_ "embed"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/energye/systray"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
)

//go:embed build/app.ico
var icon []byte

type trayState struct {
	available atomic.Bool
	mu        sync.Mutex
	text      string
	summary   *systray.MenuItem
}

func (t *trayState) run(app *App) {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		systray.Run(func() {
			systray.SetIcon(icon)
			systray.SetOnClick(func(systray.IMenu) { go app.show() })
			systray.SetOnDClick(func(systray.IMenu) { go app.show() })
			open := systray.AddMenuItem("打开 Agent Wrapped", "")
			open.Click(func() { go app.show() })
			t.mu.Lock()
			t.summary = systray.AddMenuItem("正在同步…", "")
			t.summary.Disable()
			t.push()
			t.mu.Unlock()
			systray.AddSeparator()
			systray.AddMenuItem("退出", "").Click(func() {
				app.quitting.Store(true)
				go wr.Quit(app.ctx)
			})
			t.available.Store(true)
		}, func() { t.available.Store(false) })
	}()
}
func (t *trayState) push() {
	if t.summary == nil {
		return
	}
	if t.text == "" {
		systray.SetTooltip("Agent Wrapped")
		return
	}
	systray.SetTooltip("Agent Wrapped\n" + t.text)
	t.summary.SetTitle(t.text)
}
func (t *trayState) update(text string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if text != t.text {
		t.text = text
		t.push()
	}
}
func (t *trayState) stop() {
	if t.available.Swap(false) {
		systray.Quit()
	}
}
func showStartupError() {
	title, _ := windows.UTF16PtrFromString("Agent Wrapped")
	msg, _ := windows.UTF16PtrFromString("无法启动。请检查本地用户数据目录的写入权限，以及 Microsoft Edge WebView2 运行时。")
	windows.MessageBox(0, msg, title, windows.MB_OK|windows.MB_ICONERROR)
}
