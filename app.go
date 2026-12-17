package main

import (
	"agentwrapped/internal/data"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) Read() (data.Snapshot, error) {
	a.live.mu.Lock()
	defer a.live.mu.Unlock()
	return a.readLocked()
}
func (a *App) readLocked() (data.Snapshot, error) {
	if a.live.loaded {
		return a.live.latest, nil
	}
	s, err := a.db.Read()
	if err != nil {
		return data.Snapshot{}, errors.New("缓存不可用")
	}
	a.rememberLocked(s)
	return s, nil
}
func (a *App) Scan(force bool) (data.Snapshot, error) {
	if !a.scanning.CompareAndSwap(false, true) {
		return data.Snapshot{}, errors.New("正在同步")
	}
	defer a.scanning.Store(false)
	a.live.mu.Lock()
	defer a.live.mu.Unlock()
	if a.live.cancel == nil {
		a.startWatchLocked(a.db.Config(), false)
	}
	s, err := a.db.Scan(a.ctx, force, func(p data.Progress) {
		if !a.quitting.Load() {
			wr.EventsEmit(a.ctx, "progress", p)
		}
	})
	if err != nil {
		if a.live.paused {
			a.stopWatchLocked()
			a.setWatchState("paused")
		}
		return data.Snapshot{}, errors.New("本地扫描失败")
	}
	a.live.paused = false
	a.rememberLocked(s)
	return s, nil
}
func (a *App) Configure(cfg data.Settings) error {
	a.live.mu.Lock()
	defer a.live.mu.Unlock()
	previous := a.db.Config()
	if err := a.db.SetConfig(cfg); err != nil {
		return errors.New("请使用本机目录")
	}
	a.toTray.Store(cfg.Tray)
	sourcesChanged := previous.Codex != cfg.Codex || previous.CodexPath != cfg.CodexPath ||
		previous.Antigravity != cfg.Antigravity || previous.AntiPath != cfg.AntiPath
	if sourcesChanged {
		a.rememberLocked(data.Snapshot{Settings: cfg, Events: []data.Fact{}, Sources: []data.Source{}})
	} else {
		a.live.latest.Settings = cfg
	}
	if !a.live.paused && (sourcesChanged || cfg.Auto != previous.Auto) {
		// Catch messages that arrived in manual mode using the same retry queue.
		a.startWatchLocked(cfg, !sourcesChanged && cfg.Auto == -1)
	}
	return nil
}
func (a *App) ChooseFolder() (string, error) {
	return wr.OpenDirectoryDialog(a.ctx, wr.OpenDialogOptions{Title: "选择客户端数据目录", ShowHiddenFiles: true})
}
func (a *App) Clear() (data.Snapshot, error) {
	a.live.mu.Lock()
	defer a.live.mu.Unlock()
	if err := a.db.Clear(); err != nil {
		return data.Snapshot{}, errors.New("清空缓存失败")
	}
	a.stopWatchLocked()
	a.live.paused = true
	a.setWatchState("paused")
	a.live.loaded = false
	return a.readLocked()
}
func encoded(kind, payload string) ([]byte, error) {
	invalid := errors.New("导出格式错误")
	if len(payload) == 0 || len(payload) > 48<<20 {
		return nil, invalid
	}
	switch kind {
	case "png":
		raw, e := base64.StdEncoding.DecodeString(payload)
		if e != nil {
			return nil, invalid
		}
		cfg, e := png.DecodeConfig(bytes.NewReader(raw))
		if e != nil || cfg.Width != 1080 || cfg.Height != 1440 {
			return nil, invalid
		}
		return raw, nil
	case "json":
		if !json.Valid([]byte(payload)) {
			return nil, invalid
		}
	case "csv":
		if !strings.HasPrefix(payload, "\ufeffdate,client,model,") {
			return nil, invalid
		}
	default:
		return nil, invalid
	}
	return []byte(payload), nil
}
func (a *App) Save(kind, payload string) (string, error) {
	b, err := encoded(kind, payload)
	if err != nil {
		return "", err
	}
	filename := "Agent-Wrapped-" + time.Now().Format("2006-01-02-150405") + "." + kind
	path, err := wr.SaveFileDialog(a.ctx, wr.SaveDialogOptions{
		Title: "保存统计到本机", DefaultFilename: filename,
		Filters: []wr.FileFilter{{DisplayName: "Agent Wrapped " + strings.ToUpper(kind), Pattern: "*." + kind}},
	})
	if err != nil {
		return "", errors.New("无法打开保存对话框")
	}
	if path == "" {
		return "", nil
	}
	// Never let the renderer choose a path or silently change a file type.
	if filepath.Ext(path) == "" {
		path += "." + kind
		if _, e := os.Stat(path); e == nil {
			return "", errors.New("文件已存在")
		}
	}
	if !strings.EqualFold(filepath.Ext(path), "."+kind) {
		return "", errors.New("扩展名不符")
	}
	if err = os.WriteFile(path, b, 0600); err != nil {
		return "", errors.New("文件保存失败")
	}
	return filepath.Base(path), nil
}
