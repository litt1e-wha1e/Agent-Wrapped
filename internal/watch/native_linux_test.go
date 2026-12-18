//go:build linux

package watch

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func linuxStart(t *testing.T, root, kind string) *queue {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	ready, done := make(chan struct{}), make(chan error, 1)
	q := newQueue()
	go func() {
		done <- listenWithProbe(ctx, target{root, kind}, func() { close(ready) }, q, 100*time.Millisecond)
	}()
	t.Cleanup(func() {
		cancel()
		if err := receive(t, done); err != context.Canceled {
			t.Errorf("unexpected inotify exit: %v", err)
		}
	})
	receive(t, ready)
	return q
}

func linuxWrite(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestLinuxLogFiltering(t *testing.T) {
	for _, c := range []struct{ kind, log, ignored string }{
		{"codex", "2026/01/01/今天.jsonl", "2026/01/01/draft.tmp"},
		{"db", "sample.db-wal", "nested/ignored.db"},
		{"brain", "one/.system_generated/logs/transcript_full.jsonl", "one/ignored/artifact.jsonl"},
		{"claude", "project/session.jsonl", "project/subagents/agent-test.jsonl"},
	} {
		t.Run(c.kind, func(t *testing.T) {
			root := t.TempDir()
			want, ignored := filepath.Join(root, c.log), filepath.Join(root, c.ignored)
			for _, path := range []string{want, ignored} {
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
			}
			external := t.TempDir()
			if err := os.Symlink(external, filepath.Join(root, "link")); err != nil {
				t.Fatal(err)
			}
			q := linuxStart(t, root, c.kind)
			linuxWrite(t, filepath.Join(external, "outside.jsonl"))
			linuxWrite(t, ignored)
			linuxWrite(t, want)
			if got := receive(t, q.files); got != want || len(q.full) > 0 {
				t.Fatalf("expected only %q, got %q or unexpected rediscovery", want, got)
			}
		})
	}
}

func TestLinuxMovedTree(t *testing.T) {
	tmp := t.TempDir()
	root, staged := filepath.Join(tmp, "sessions"), filepath.Join(tmp, "staged")
	for _, p := range []string{root, filepath.Join(staged, "01/02")} {
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	linuxWrite(t, filepath.Join(staged, "01/02/log.jsonl"))
	q := linuxStart(t, root, "codex")
	year := filepath.Join(root, "2026")
	if err := os.Rename(staged, year); err != nil {
		t.Fatal(err)
	}
	receive(t, q.full)
	want := filepath.Join(year, "01/02/log.jsonl")
	linuxWrite(t, want)
	if got := receive(t, q.files); got != want {
		t.Fatal("moved subtree missing", got)
	}
	if err := os.Rename(year, staged); err != nil {
		t.Fatal(err)
	}
	receive(t, q.full)
	for len(q.files) != 0 {
		<-q.files
	}
	linuxWrite(t, filepath.Join(staged, "01/02/ignored.jsonl"))
	next := filepath.Join(root, "new")
	if err := os.Mkdir(next, 0700); err != nil {
		t.Fatal(err)
	}
	receive(t, q.full)
	want = filepath.Join(next, "next.jsonl.zst")
	linuxWrite(t, want)
	if got := receive(t, q.files); got != want {
		t.Fatal("stale watch after move", got)
	}
}

func TestLinuxRetargetedRoot(t *testing.T) {
	root, next := filepath.Join(t.TempDir(), "sessions"), filepath.Join(t.TempDir(), "next")
	for _, path := range []string{root, next} {
		if err := os.Symlink(t.TempDir(), path); err != nil {
			t.Fatal(err)
		}
	}
	q := linuxStart(t, root, "codex")
	if err := os.Rename(next, root); err != nil {
		t.Fatal(err)
	}
	receive(t, q.full)
	want := filepath.Join(root, "new.jsonl")
	linuxWrite(t, want)
	if got := receive(t, q.files); got != want {
		t.Fatal("configured alias lost", got)
	}
}

func TestLinuxRebuildAfterOverflow(t *testing.T) {
	w := linuxWatch{dirs: map[int32]string{1: "."}}
	event := make([]byte, unix.SizeofInotifyEvent)
	binary.NativeEndian.PutUint32(event, 1)
	binary.NativeEndian.PutUint32(event[4:], unix.IN_Q_OVERFLOW)
	for _, b := range [][]byte{event, event[:2]} {
		if err := w.events(t.Context(), b); err != errRearm {
			t.Fatal("lost events must re-arm directory watches", err)
		}
	}
}
