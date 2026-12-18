// Package watch watches only the conversation subtrees of enabled clients.
// OS callbacks never read, store or transmit message content.
package watch

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"agentwrapped/internal/data"
)

type target struct {
	path string
	kind string
}

// roots deliberately excludes the user's home, browser state and unrelated
// client caches. A missing subtree is probed by name without listing its parent.
func roots(cfg data.Settings) []target {
	var out []target
	seen := make(map[string]bool)
	add := func(path, kind string) {
		abs, err := filepath.Abs(path)
		if err != nil || strings.HasPrefix(abs, `\\`) || strings.HasPrefix(abs, "//") {
			return
		}
		k := strings.ToLower(abs)
		if runtime.GOOS != "windows" {
			// Unix volumes may be case-sensitive.
			k = abs
		}
		k = kind + "\x00" + k
		if !seen[k] {
			out = append(out, target{abs, kind})
			seen[k] = true
		}
	}
	for _, root := range data.CodexRoots(cfg) {
		switch filepath.Base(root) {
		case "sessions", "archived_sessions":
			add(root, "codex")
		default:
			add(filepath.Join(root, "sessions"), "codex")
			add(filepath.Join(root, "archived_sessions"), "codex")
		}
	}
	for _, root := range data.ClaudeRoots(cfg) {
		add(root, "claude")
	}
	for _, root := range data.AntiRoots(cfg) {
		add(filepath.Join(root, "brain"), "brain")
		add(filepath.Join(root, "conversations"), "db")
	}
	return out
}

func (t target) matches(rel string) bool {
	name := strings.ToLower(filepath.ToSlash(rel))
	if !filepath.IsLocal(rel) || strings.Contains(name, "../") {
		return false
	}
	switch t.kind {
	case "codex":
		return strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".jsonl.zst")
	case "claude":
		_, leaf, ok := strings.Cut(name, "/")
		return ok && !strings.Contains(leaf, "/") && !strings.HasPrefix(leaf, "agent-") && strings.HasSuffix(leaf, ".jsonl")
	case "db":
		if strings.Contains(name, "/") {
			return false
		}
		return strings.HasSuffix(name, ".db") || strings.HasSuffix(name, ".db-wal") || strings.HasSuffix(name, ".pb")
	case "brain":
		_, tail, ok := strings.Cut(name, "/")
		return ok && (tail == ".system_generated/logs/transcript_full.jsonl" || tail == ".system_generated/logs/transcript.jsonl")
	}
	return false
}

type condition struct {
	id    int
	state string
}
type queue struct {
	files  chan string
	full   chan struct{}
	status chan condition
}

func newQueue() *queue {
	return &queue{make(chan string, 256), make(chan struct{}, 1), make(chan condition, 32)}
}
func (q *queue) resync() {
	select {
	case q.full <- struct{}{}:
	default:
	}
}
func (q *queue) change(path string) {
	select {
	case q.files <- path:
	default:
		q.resync()
	}
}

type Refresh func(context.Context, []string) error
type State func(string)

func (q *queue) monitor(ctx context.Context, i int, t target) {
	first := true
	previous := ""
	report := func(state string) {
		if previous == state {
			return
		}
		select {
		case q.status <- condition{i, state}:
		case <-ctx.Done():
			return
		}
		if !first && (state == "live" || previous == "live") {
			q.resync()
		}
		previous = state
		first = false
	}
	retryDelay := 5 * time.Second
	for ctx.Err() == nil {
		delay := time.Minute
		if info, err := os.Stat(t.path); err == nil && info.IsDir() {
			// Returns only on cancellation or loss of the OS subscription.
			_ = listen(ctx, t, func() {
				retryDelay = 5 * time.Second
				report("live")
			}, q)
			if ctx.Err() != nil {
				return
			}
			report("fallback")
			if native {
				delay = retryDelay
				retryDelay = min(retryDelay*2, time.Minute)
			}
		} else if os.IsNotExist(err) {
			report("missing")
			delay = 10 * time.Second
		} else {
			report("fallback")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

type policy struct {
	quiet, maxDelay, timeToRetry, degradedPoll time.Duration
}

var defaults = policy{550 * time.Millisecond, 2500 * time.Millisecond, time.Second, time.Minute}

// Run owns all timers and native subscriptions. ready is closed after the
// initial subscription attempts so the baseline scan cannot miss a new write.
func Run(ctx context.Context, cfg data.Settings, refresh Refresh, state State, ready chan<- struct{}, catchUp bool) {
	dirs := roots(cfg)
	if len(dirs) == 0 || cfg.Auto >= 0 {
		mode := "manual"
		if len(dirs) == 0 {
			mode = "off"
		} else if cfg.Auto > 0 {
			mode = "interval"
		}
		state(mode)
		close(ready)
		if mode == "interval" {
			tick := time.NewTicker(time.Duration(cfg.Auto) * time.Minute)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					if refresh(ctx, nil) != nil {
						state("error")
					} else {
						state(mode)
					}
				}
			}
		}
		return
	}
	q := newQueue()
	if catchUp {
		q.resync()
	}
	var wg sync.WaitGroup
	for i, t := range dirs {
		wg.Go(func() { q.monitor(ctx, i, t) })
	}
	defer wg.Wait()
	q.consume(ctx, len(dirs), refresh, state, ready, defaults)
}

func (q *queue) consume(ctx context.Context, n int, refresh Refresh, state State, ready chan<- struct{}, p policy) {
	pending := make(map[string]struct{})
	statuses := map[int]string{}
	current := ""
	attempts := 0
	var wake, check, retry <-chan time.Time
	var failedPaths []string
	retryTimer := time.NewTimer(time.Hour)
	retryTimer.Stop()
	defer retryTimer.Stop()
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	poll := time.NewTimer(time.Hour)
	poll.Stop()
	defer poll.Stop()
	var first time.Time
	all := false
	announce := func() {
		if len(statuses) < n {
			return
		}
		s := "waiting"
		for _, st := range statuses {
			if st == "fallback" {
				s = "fallback"
				break
			}
			if st == "live" {
				s = "live"
			}
		}
		if attempts > 0 {
			s = "error"
		}
		if s == current {
			return
		}
		if s == "fallback" || s == "error" {
			if check == nil {
				poll.Reset(p.degradedPoll)
				check = poll.C
			}
		} else {
			poll.Stop()
			check = nil
		}
		current = s
		state(s)
	}
	schedule := func() {
		if wake != nil && !first.IsZero() && time.Since(first) >= p.maxDelay {
			return
		}
		if first.IsZero() {
			first = time.Now()
		}
		timer.Reset(min(p.quiet, max(time.Duration(0), p.maxDelay-time.Since(first))))
		wake = timer.C
	}
	// Keep failed batches off the fresh-write path. One locked database
	// must never hold up an unrelated conversation during its backoff.
	apply := func(paths []string, repeated bool) {
		if ctx.Err() != nil {
			return
		}
		err := refresh(ctx, paths)
		if err == nil {
			if attempts == 0 {
				return
			}
			if len(paths) > 0 && !repeated && !slices.Equal(paths, failedPaths) {
				return
			}
			retryTimer.Stop()
			retry = nil
			failedPaths = nil
			attempts = 0
		} else {
			if !repeated && attempts > 0 {
				// A second failure joins the bounded retry, never an
				// unbounded list of paths or a timer per event.
				if !slices.Equal(paths, failedPaths) {
					failedPaths = nil
				}
				return
			}
			failedPaths = paths
			attempts++
			if attempts <= 3 {
				retryTimer.Reset([]time.Duration{1, 3, 10}[attempts-1] * p.timeToRetry)
				retry = retryTimer.C
			}
		}
		announce()
	}
	for {
		select {
		case <-retry:
			retry = nil
			apply(failedPaths, true)
		case <-ctx.Done():
			if ready != nil {
				close(ready)
			}
			return
		case c := <-q.status:
			statuses[c.id] = c.state
			announce()
			if ready != nil && len(statuses) == n {
				close(ready)
				ready = nil
			}
		case path := <-q.files:
			if !all {
				pending[path] = struct{}{}
				if len(pending) > 256 {
					all = true
				}
			}
			schedule()
		case <-q.full:
			all = true
			schedule()
		case <-check:
			all = true
			poll.Reset(p.degradedPoll)
			schedule()
		case <-wake:
			// The caller holds its publication lock while waiting for
			// subscriptions to arm. Queue early notifications until then.
			if ready != nil {
				timer.Reset(p.quiet)
				continue
			}
			wake = nil
			first = time.Time{}
			var paths []string
			if !all {
				for path := range pending {
					paths = append(paths, path)
				}
				sort.Strings(paths)
			}
			all = false
			clear(pending)
			apply(paths, false)
		}
	}
}
