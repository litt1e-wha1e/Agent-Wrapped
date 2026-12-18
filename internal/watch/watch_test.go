package watch

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"agentwrapped/internal/data"
)

func TestRootsAndLogFiltering(t *testing.T) {
	tmp := t.TempDir()
	cfg := data.Settings{Codex: true, CodexPath: filepath.Join(tmp, "sessions"), Antigravity: true, AntiPath: filepath.Join(tmp, "anti", "brain")}
	if len(roots(cfg)) != 3 || len(roots(data.Settings{})) != 0 {
		t.Fatal("subscription roots")
	}
	for _, c := range []struct {
		kind, name string
		ok         bool
	}{
		{"codex", "2026/01/01/会话.jsonl", true}, {"codex", "d/op.jsonl.zst", true}, {"codex", "d/op.txt", false},
		{"claude", "project/thread.jsonl", true}, {"claude", "project/agent-test.jsonl", false},
		{"claude", "project/session/subagents/agent-other.jsonl", false}, {"claude", "root.jsonl", false},
		{"codex", "../other.jsonl", false}, {"db", "step.db-wal", true}, {"db", "a.pb", true}, {"db", "step.db-shm", false}, {"db", "nested/a.db", false},
		{"brain", "id/.system_generated/logs/transcript_full.jsonl", true}, {"brain", "id/.system_generated/logs/transcript.jsonl", true},
		{"brain", "id/artifact.jsonl", false}, {"brain", "id/.system_generated/logs/transcript_full.jsonl.tmp", false},
	} {
		if (target{kind: c.kind}).matches(c.name) != c.ok {
			t.Errorf("match %s %s", c.kind, c.name)
		}
	}
}

func receive[T any](t *testing.T, c <-chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("timeout")
		var zero T
		return zero
	}
}

func TestDebounceOverflowRetryAndStop(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	q := newQueue()
	done, ready := make(chan struct{}), make(chan struct{})
	result := make(chan []string, 8)
	var calls atomic.Int32
	go func() {
		defer close(done)
		q.consume(ctx, 1, func(_ context.Context, paths []string) error {
			result <- paths
			if calls.Add(1) == 1 {
				return errors.New("transient failure")
			}
			return nil
		}, func(string) {}, ready, policy{20 * time.Millisecond, 120 * time.Millisecond, 8 * time.Millisecond, time.Second})
	}()
	q.status <- condition{0, "live"}
	receive(t, ready)
	for i := 0; i < 18; i++ {
		q.change("b")
		q.change("a")
	}
	for i := 0; i < 2; i++ {
		if got := receive(t, result); !slices.Equal(got, []string{"a", "b"}) {
			t.Fatalf("bad coalescing %v", got)
		}
	}
	q.change("c")
	q.resync()
	if len(receive(t, result)) != 0 {
		t.Fatal("overflow must rediscover")
	}
	cancel()
	receive(t, done)
	if calls.Load() != 3 {
		t.Fatal("unexpected idle I/O")
	}
}

func TestManualAndDisabledModes(t *testing.T) {
	for _, s := range []struct {
		cfg  data.Settings
		want string
	}{
		{data.Settings{Auto: -1}, "off"}, {data.Settings{Codex: true, Auto: 0}, "manual"},
		{data.Settings{Codex: true, Auto: 5}, "interval"},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		ready := make(chan struct{})
		done := make(chan struct{})
		state := ""
		go func() {
			defer close(done)
			Run(ctx, s.cfg, func(context.Context, []string) error { t.Error("unexpected read"); return nil }, func(v string) { state = v }, ready, false)
		}()
		receive(t, ready)
		cancel()
		receive(t, done)
		if state != s.want {
			t.Fatal(state, s.want)
		}
	}
}

func TestBrokenLogDoesNotDelayOtherClient(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	q := newQueue()
	ready := make(chan struct{})
	seen := make(chan []string, 10)
	go q.consume(ctx, 1, func(_ context.Context, paths []string) error {
		seen <- paths
		if slices.Contains(paths, "broken") {
			return errors.New("locked")
		}
		return nil
	}, func(string) {}, ready, policy{time.Millisecond, 10 * time.Millisecond, 40 * time.Millisecond, time.Minute})
	q.status <- condition{0, "live"}
	receive(t, ready)
	q.change("broken")
	for i := 0; i < 4; i++ {
		if got := receive(t, seen); !slices.Equal(got, []string{"broken"}) {
			t.Fatalf("unexpected retry batch %v", got)
		}
		if i == 2 || i == 3 {
			q.change("healthy")
			if got := receive(t, seen); !slices.Equal(got, []string{"healthy"}) {
				t.Fatalf("independent write blocked by retry %v", got)
			}
		}
	}
}
