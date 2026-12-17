package main

import (
	"context"
	"maps"
	"sync"
	"sync/atomic"
	"time"

	"agentwrapped/internal/data"
	"agentwrapped/internal/watch"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

type WatchStatus struct {
	State string `json:"state"`
}
type ChangeSet struct {
	Snapshot data.Snapshot `json:"snapshot"`
	Keep     int           `json:"keep"`
}

type liveState struct {
	// Serialize publication, manual scans and preference changes. Never
	// transfer a stale result from a previous subscription to a new source.
	mu             sync.Mutex
	workers        sync.WaitGroup
	cancel         context.CancelFunc
	paused, loaded bool
	statusMu       sync.Mutex
	status         atomic.Pointer[WatchStatus]
	latest         data.Snapshot
	base           int64
	keep           int
}

func (a *App) LiveStatus() WatchStatus {
	if v := a.live.status.Load(); v != nil {
		return *v
	}
	return WatchStatus{State: "waiting"}
}
func (a *App) setWatchState(mode string) {
	v := &WatchStatus{State: mode}
	if old := a.live.status.Swap(v); old != nil && old.State == mode {
		return
	}
	if !a.quitting.Load() && a.ctx != nil && a.ctx.Err() == nil {
		wr.EventsEmit(a.ctx, "watch-status", *v)
	}
}
func (a *App) stopWatchLocked() {
	// Synchronize cancellation with status publication. A late error from
	// an obsolete directory handle must not overwrite the new mode.
	a.live.statusMu.Lock()
	defer a.live.statusMu.Unlock()
	if cancel := a.live.cancel; cancel != nil {
		cancel()
		a.live.cancel = nil
	}
}
func (a *App) startWatchLocked(cfg data.Settings, catchUp bool) {
	a.stopWatchLocked()
	if a.quitting.Load() || a.ctx.Err() != nil {
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.live.cancel = cancel
	ready := make(chan struct{})
	a.live.workers.Go(func() {
		watch.Run(ctx, cfg, a.refreshChanged, func(state string) {
			a.live.statusMu.Lock()
			defer a.live.statusMu.Unlock()
			if ctx.Err() == nil {
				a.setWatchState(state)
			}
		}, ready, catchUp)
	})
	<-ready
}
func (a *App) refreshChanged(ctx context.Context, paths []string) error {
	a.live.mu.Lock()
	defer a.live.mu.Unlock()
	if ctx.Err() != nil || a.live.paused {
		return ctx.Err()
	}
	s, changed, err := a.db.ScanChanged(ctx, paths, nil)
	if !changed || ctx.Err() != nil {
		return err
	}
	a.rememberLocked(s)
	if !a.quitting.Load() && !a.inTray.Load() {
		// The tray already has its summary. The WebView only needs a version
		// notification until it is visible and ready to fetch the changed tail.
		wr.EventsEmit(a.ctx, "watch-update", map[string]int64{"updated": s.Updated})
	}
	return err
}
func sameFact(a, b *data.Fact) bool {
	if a.At != b.At || a.Client != b.Client || a.Thread != b.Thread || a.Turn != b.Turn ||
		a.Kind != b.Kind || a.Model != b.Model || a.Phase != b.Phase || a.Chars != b.Chars || a.Code != b.Code {
		return false
	}
	if a.Tokens != b.Tokens && (a.Tokens == nil || b.Tokens == nil || *a.Tokens != *b.Tokens) {
		return false
	}
	return maps.Equal(a.Words, b.Words)
}
func (a *App) rememberLocked(s data.Snapshot) {
	old := a.live.latest
	keep := 0
	if old.Updated != 0 && s.Updated > old.Updated {
		for keep < len(old.Events) && keep < len(s.Events) && sameFact(&old.Events[keep], &s.Events[keep]) {
			keep++
		}
	}
	a.live.base = old.Updated
	a.live.keep = keep
	a.live.latest = s
	a.live.loaded = true
	a.tray.update(data.Today(s.Events, time.Now()))
}

// Changes is versioned. A foreground view normally receives only the new
// tail. If the window missed several events in the tray, send a full snapshot.
func (a *App) Changes(since int64) (ChangeSet, error) {
	a.live.mu.Lock()
	defer a.live.mu.Unlock()
	s, err := a.readLocked()
	if err != nil {
		return ChangeSet{}, err
	}
	keep := 0
	switch {
	case since == s.Updated:
		keep = len(s.Events)
	case since > 0 && since == a.live.base:
		keep = a.live.keep
	}
	s.Events = s.Events[keep:]
	return ChangeSet{Snapshot: s, Keep: keep}, nil
}

// Update the tray at local midnight without polling logs or waking the UI.
func (a *App) startClock() {
	a.live.workers.Go(func() {
		for {
			now := time.Now()
			next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(next.Sub(now)):
				a.live.mu.Lock()
				a.tray.update(data.Today(a.live.latest.Events, time.Now()))
				a.live.mu.Unlock()
			}
		}
	})
}
