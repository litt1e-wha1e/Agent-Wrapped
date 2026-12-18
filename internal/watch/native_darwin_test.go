//go:build darwin && cgo

package watch

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"agentwrapped/internal/data"
)

func TestMacEventRouting(t *testing.T) {
	q := newQueue()
	w := macWatch{
		target:    target{"/var/Logs/sessions", "codex"},
		canonical: "/private/var/Logs/sessions",
		q:         q, restart: make(chan struct{}, 1),
	}
	w.event("/private/var/logs/sessions/今天/问答.jsonl", 0)
	if got := receive(t, q.files); got != "/var/Logs/sessions/今天/问答.jsonl" {
		t.Fatalf("configured root spelling lost: %s", got)
	}
	w.event(w.canonical+"/a.tmp", 0)
	w.event(w.canonical+"/a.jsonl.tmp", 0)
	if len(q.files)+len(q.full) > 0 {
		t.Fatal("unrelated activity caused a refresh")
	}
	w.event(w.canonical+"-other/secret.jsonl", 0)
	if len(q.files) != 0 {
		t.Fatal("accepted a path outside the configured root")
	}
	receive(t, q.full)
	w.event(w.canonical+"/day", directory|move)
	receive(t, q.full)
	w.event("", dropped)
	receive(t, q.full)
	w.event(w.canonical, rootChange)
	w.event(w.canonical, rootChange)
	receive(t, w.restart)
}

func TestMacFSEventsWrites(t *testing.T) {
	tmp := t.TempDir()
	cfg := data.Settings{Codex: true, CodexPath: filepath.Join(tmp, "codex"),
		Antigravity: true, AntiPath: filepath.Join(tmp, "anti"), Auto: -1}
	paths := []string{
		filepath.Join(cfg.CodexPath, "sessions", "2026", "log.jsonl"),
		filepath.Join(cfg.AntiPath, "brain", "sample", ".system_generated", "logs", "transcript_full.jsonl"),
		filepath.Join(cfg.AntiPath, "conversations", "sample.db-wal"),
	}
	for _, p := range paths {
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	ready, done := make(chan struct{}), make(chan struct{})
	updates := make(chan []string, 16)
	status := make(chan string, 16)
	go func() {
		defer close(done)
		Run(ctx, cfg, func(ctx context.Context, p []string) error {
			select {
			case updates <- p:
			case <-ctx.Done():
			}
			return nil
		}, func(s string) {
			select {
			case status <- s:
			case <-ctx.Done():
			}
		}, ready, false)
	}()
	defer func() {
		cancel()
		receive(t, done)
	}()
	select {
	case <-ready:
	case <-time.After(15 * time.Second):
		t.Fatal("FSEvents failed to initialize")
	}
	if mode := receive(t, status); mode != "live" {
		t.Fatal("FSEvents unavailable", mode)
	}
	pending := make(map[string]bool)
	for _, p := range paths {
		pending[p] = true
		if err := os.WriteFile(p+".tmp", []byte("ignored"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("synthetic"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	timeout := time.After(20 * time.Second)
	for len(pending) > 0 {
		select {
		case batch := <-updates:
			// A new subtree can produce a single rediscovery request
			// instead of individual file events. Check a subsequent write.
			if len(batch) == 0 {
				for p := range pending {
					if err := os.WriteFile(p, []byte("changed"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, p := range batch {
				if filepath.Ext(p) == ".tmp" {
					t.Fatal("temporary file forwarded")
				}
				delete(pending, p)
			}
		case <-timeout:
			t.Fatalf("missing %d live paths", len(pending))
		}
	}
}

func TestMacRetargetedRoot(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "sessions")
	before, after := filepath.Join(tmp, "before"), filepath.Join(tmp, "after")
	for _, path := range []string{before, after} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(before, root); err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(tmp, "next")
	if err := os.Symlink(after, next); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	q := newQueue()
	armed, done := make(chan string, 1), make(chan error, 1)
	go func() {
		done <- listenWithProbe(ctx, target{root, "codex"}, func(path string) {
			select {
			case armed <- path:
			case <-ctx.Done():
			}
		}, q, 200*time.Millisecond)
	}()
	defer func() {
		cancel()
		if err := receive(t, done); err != context.Canceled {
			t.Errorf("unexpected exit: %v", err)
		}
	}()
	receive(t, armed)
	if err := os.Rename(next, root); err != nil {
		t.Fatal(err)
	}
	// A delayed creation event for the original root can also request a
	// rescan. Only the stream callback proves the new root is subscribed.
	resolved, err := filepath.EvalSymlinks(after)
	if err != nil || receive(t, armed) != resolved {
		t.Fatal("new subscription did not follow the configured directory")
	}
	receive(t, q.full)
	want := filepath.Join(root, "new.jsonl")
	if err := os.WriteFile(want, []byte("example"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-q.files:
		if got != want {
			t.Fatalf("expected alias path, got %s", got)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("no events after directory replacement")
	}
}
