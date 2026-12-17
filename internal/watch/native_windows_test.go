//go:build windows

package watch

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"agentwrapped/internal/data"
)

func TestWindowsWritesAndIdle(t *testing.T) {
	tmp := t.TempDir()
	cfg := data.Settings{Codex: true, CodexPath: filepath.Join(tmp, "codex"), Antigravity: true, AntiPath: filepath.Join(tmp, "antigravity"), Auto: -1}
	codex := filepath.Join(cfg.CodexPath, "sessions", "2026", "07", "22", "log.jsonl")
	anti := filepath.Join(cfg.AntiPath, "brain", "sample", ".system_generated", "logs", "transcript_full.jsonl")
	wal := filepath.Join(cfg.AntiPath, "conversations", "steps.db-wal")
	for _, p := range []string{codex, anti, wal} {
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready, done := make(chan struct{}), make(chan struct{})
	var total atomic.Int32
	changes := make(chan []string, 12)
	state := make(chan string, 10)
	go func() {
		defer close(done)
		Run(ctx, cfg, func(ctx context.Context, p []string) error {
			total.Add(1)
			changes <- p
			return nil
		}, func(s string) { state <- s }, ready, false)
	}()
	receive(t, ready)
	if got := receive(t, state); got != "live" {
		t.Fatal("unexpected mode", got)
	}
	write := func(path string) {
		f, e := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal(e)
		}
		_, e = f.WriteString("example\n")
		if e != nil {
			t.Fatal(e)
		}
		if e = f.Close(); e != nil {
			t.Fatal(e)
		}
	}
	write(anti + ".tmp")
	write(wal + ".tmp")
	write(codex + ".tmp")
	time.Sleep(850 * time.Millisecond)
	if total.Load() != 0 {
		t.Fatal("unrelated activity caused background scan")
	}
	start := time.Now()
	for range 35 {
		write(codex)
	}
	write(anti)
	write(wal)
	paths := receive(t, changes)
	t.Logf("37 writes across 3 files coalesced in %v", time.Since(start))
	for _, p := range []string{codex, anti, wal} {
		if !slices.Contains(paths, p) {
			t.Fatalf("missing %s, events %d", filepath.Base(p), len(paths))
		}
	}
	time.Sleep(800 * time.Millisecond)
	if total.Load() != 1 {
		t.Fatal("duplicate refresh", total.Load())
	}
	renamed := filepath.Join(filepath.Dir(codex), "new.jsonl.zst")
	if err := os.Rename(codex, renamed); err != nil {
		t.Fatal(err)
	}
	paths = receive(t, changes)
	if !slices.Contains(paths, codex) || !slices.Contains(paths, renamed) {
		t.Fatal("rename pair incomplete")
	}
	if err := os.Remove(anti); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(receive(t, changes), anti) {
		t.Fatal("delete missing")
	}
	cancel()
	receive(t, done)
	if total.Load() != 3 {
		t.Fatal("multiple notifications")
	}
}

func TestWindowsDirectoryRecreated(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sessions")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	cfg := data.Settings{Codex: true, CodexPath: dir, Auto: -1}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready, done := make(chan struct{}), make(chan struct{})
	status := make(chan string, 10)
	go func() {
		defer close(done)
		Run(ctx, cfg, func(context.Context, []string) error { return nil }, func(s string) { status <- s }, ready, false)
	}()
	receive(t, ready)
	if receive(t, status) != "live" {
		t.Fatal("not watching")
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if receive(t, status) == "live" {
		t.Fatal("lost directory went undetected")
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	select {
	case next := <-status:
		if next != "live" {
			t.Fatal(next)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("listener did not recover")
	}
	cancel()
	receive(t, done)
}

func TestWindowsRootReplaced(t *testing.T) {
	tmp := t.TempDir()
	dir, old := filepath.Join(tmp, "sessions"), filepath.Join(tmp, "previous")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	q := newQueue()
	ready, done := make(chan struct{}), make(chan error, 1)
	const interval = 150 * time.Millisecond
	go func() {
		done <- listenWithProbe(ctx, target{dir, "codex"}, func() { close(ready) }, q, interval)
	}()
	defer func() {
		cancel()
		if err := receive(t, done); err != nil && err != context.Canceled {
			t.Errorf("listener exited early: %v", err)
		}
	}()
	receive(t, ready)
	select {
	case <-q.full:
		t.Fatal("idle identity check caused a rescan")
	case <-time.After(interval + interval/3):
	}
	if err := os.Rename(dir, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(root, name string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte("example\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(dir, "before.jsonl")
	receive(t, q.full) // recovers the file written before re-subscription
	write(old, "stale.jsonl")
	write(dir, "after.jsonl")
	if got := filepath.Base(receive(t, q.files)); got != "after.jsonl" {
		t.Fatal("watcher stayed on the previous folder", got)
	}
}
