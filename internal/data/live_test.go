package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func testStore(t testing.TB, cfg Settings) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err = s.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	return s
}
func TestRefreshSettingMigration(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Config().Auto != -1 {
		t.Fatal("new install must use live mode")
	}
	for _, value := range []int{0, 1, 5, 15, 60} {
		old := Settings{Codex: true, Tray: true, Auto: value}
		raw, _ := json.Marshal(old)
		if _, err = s.db.Exec("INSERT OR REPLACE INTO meta VALUES('prefs',?)", raw); err != nil {
			t.Fatal(err)
		}
		expected := old
		if value == 5 {
			expected.Auto = -1
		}
		if got := s.Config(); got != expected {
			t.Fatalf("legacy %d: got %+v want %+v", value, got, expected)
		}
		if err = s.SetConfig(old); err != nil {
			t.Fatal(err)
		}
		if got := s.Config(); got != old {
			t.Fatalf("explicit interval overwritten: %+v", got)
		}
	}
	if s.SetConfig(Settings{Auto: -2}) == nil {
		t.Error("invalid negative refresh interval accepted")
	}
}
func TestSharedDiscoveryRoots(t *testing.T) {
	d := t.TempDir()
	c1, c2 := filepath.Join(d, "c1"), filepath.Join(d, "c2")
	t.Setenv("CODEX_HOME", c1+", ,"+c2)
	if CodexRoots(Settings{}) != nil || AntiRoots(Settings{}) != nil {
		t.Fatal("disabled roots")
	}
	if !reflect.DeepEqual(CodexRoots(Defaults()), []string{c1, c2}) {
		t.Fatal("configured root list ignored")
	}
	for _, folder := range []string{"conversations", "brain"} {
		cfg := Settings{Antigravity: true, AntiPath: filepath.Join(d, folder), Codex: true, CodexPath: c1}
		if !reflect.DeepEqual(AntiRoots(cfg), []string{d}) || !reflect.DeepEqual(CodexRoots(cfg), []string{c1}) {
			t.Fatal("custom roots ignored")
		}
	}
}

func watchBatch(t *testing.T, s *Store, want bool, paths ...string) Snapshot {
	t.Helper()
	snap, changed, err := s.ScanChanged(context.Background(), paths, nil)
	if err != nil || changed != want {
		t.Fatalf("changed=%v wanted=%v err=%v", changed, want, err)
	}
	if !changed && (snap.Updated != 0 || len(snap.Events) != 0) {
		t.Fatal("stale snapshot published")
	}
	return snap
}

func TestLiveSingleGroupAndRecovery(t *testing.T) {
	dir := t.TempDir()
	x, y := filepath.Join(dir, "sessions", "x.jsonl"), filepath.Join(dir, "sessions", "y.jsonl")
	rawY := strings.Replace(baseLog(), `"id":"s"`, `"id":"y"`, 1)
	write(t, x, baseLog())
	write(t, y, rawY)
	s := testStore(t, Settings{Auto: -1, Codex: true, CodexPath: dir})
	before := watchBatch(t, s, true, x)
	if len(before.Events) != 6 {
		t.Fatal(len(before.Events))
	}
	original, _ := json.Marshal(before)
	changes := func() int {
		var count int
		if err := s.db.QueryRow("SELECT total_changes()").Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	total := changes()
	watchBatch(t, s, false, x, x, y)
	watchBatch(t, s, false, filepath.Join(dir, "prefs.tmp"))
	write(t, x, baseLog()+line("event_msg", `{"type":"exec_command_end","output":"ignore me"}`))
	watchBatch(t, s, false, x)
	watchBatch(t, s, false)
	if total != changes() {
		t.Fatal("unchanged facts wrote the database")
	}
	cached, e := s.Read()
	if e != nil || cached.Updated != before.Updated {
		t.Fatal("unchanged timestamp advanced")
	}
	// y also changed but its notification was deliberately omitted.
	write(t, x, baseLog()+item("r2", "one", "AgentMessage", "extra for x"))
	write(t, y, rawY+item("r2", "one", "AgentMessage", "extra for y"))
	var jobs int
	snap, changed, e := s.ScanChanged(context.Background(), []string{x, x}, func(p Progress) { jobs = p.Total })
	if e != nil || !changed || jobs != 1 || len(snap.Events) != 7 || snap.Sources[0].Cached != 1 || snap.Sources[0].Indexed != 1 {
		t.Fatalf("unexpected targeted scan: %v %v %d %d", e, changed, jobs, len(snap.Events))
	}
	if snap.Updated <= before.Updated {
		t.Fatal("snapshot timestamp must advance")
	}
	again := watchBatch(t, s, true)
	if len(again.Events) != 8 || again.Updated <= snap.Updated {
		t.Fatal("missing changes after rediscovery")
	}
	watchBatch(t, s, false, x, y)
	stable, _ := json.Marshal(before)
	if string(stable) != string(original) {
		t.Fatal("earlier snapshot mutated")
	}
	cached, e = s.Read()
	if e != nil || !reflect.DeepEqual(cached, again) {
		t.Fatal("persisted snapshot mismatch")
	}
}
func TestLiveDiscoveryArchiveDeleteAndRevoke(t *testing.T) {
	dir := t.TempDir()
	cfg := Settings{Codex: true, CodexPath: dir, Auto: -1}
	s := testStore(t, cfg)
	active := filepath.Join(dir, "sessions", "rollout.jsonl")
	archived := filepath.Join(dir, "archived_sessions", "rollout.jsonl")
	if snap := watchBatch(t, s, true); len(snap.Events) != 0 {
		t.Fatal("unexpected events")
	}
	write(t, active, baseLog())
	if snap := watchBatch(t, s, true, active); len(snap.Events) != 3 {
		t.Fatal("new session not indexed")
	}
	if err := os.MkdirAll(filepath.Dir(archived), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(active, archived); err != nil {
		t.Fatal(err)
	}
	if snap := watchBatch(t, s, true, active, archived); len(snap.Events) != 3 || snap.Sources[0].Sessions != 1 {
		t.Fatal("archive rotation")
	}
	write(t, active, baseLog()+item("r2", "one", "AgentMessage", "extra"))
	if snap := watchBatch(t, s, true, active); len(snap.Events) != 4 {
		t.Fatal("archive should not mask a live session")
	}
	if err := os.Remove(active); err != nil {
		t.Fatal(err)
	}
	if snap := watchBatch(t, s, true, active); len(snap.Events) != 3 {
		t.Fatal("missing archive fallback")
	}
	if err := s.Clear(); err != nil || s.live != nil {
		t.Fatal("active index retained after clear")
	}
	if snap := watchBatch(t, s, true, archived); len(snap.Events) != 3 {
		t.Fatal("rebuild")
	}
	cfg.Codex = false
	if err := s.SetConfig(cfg); err != nil || s.live != nil {
		t.Fatal("active index retained after revoke")
	}
	if snap := watchBatch(t, s, true, archived); len(snap.Events) != 0 {
		t.Fatal("disabled source visible")
	}
	cfg.Codex = true
	if err := s.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	watchBatch(t, s, true)
	if err := os.Remove(archived); err != nil {
		t.Fatal(err)
	}
	if snap := watchBatch(t, s, true, archived); len(snap.Events) != 0 || snap.Sources[0].Sessions != 0 {
		t.Fatal("stale session after deletion")
	}
	if restored, err := s.Read(); err != nil || len(restored.Events) != 0 {
		t.Fatal("deleted session persisted")
	}
}

func TestLiveAntiAndCodexInOneBatch(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "brain", "id", ".system_generated", "logs")
	full := filepath.Join(root, "transcript_full.jsonl")
	short := filepath.Join(root, "transcript.jsonl")
	db := filepath.Join(dir, "conversations", "id.db")
	codex := filepath.Join(dir, "sessions", "a.jsonl")
	prompt := `{"step_index":1,"created_at":"2026-09-01T12:00:00Z","type":"USER_INPUT","source":"USER_EXPLICIT","content":"hi"}` + "\n"
	reply := `{"step_index":2,"created_at":"2026-09-01T12:00:05Z","type":"PLANNER_RESPONSE","source":"MODEL","model":"B","content":"abc"}` + "\n"
	write(t, short, prompt)
	write(t, codex, baseLog())
	write(t, db, "unrecognized")
	s := testStore(t, Settings{Codex: true, Antigravity: true, CodexPath: dir, AntiPath: dir, Auto: -1})
	snap, err := s.Scan(context.Background(), false, nil)
	if err != nil || len(snap.Events) != 4 {
		t.Fatal("initial full scan")
	}
	write(t, full, prompt+reply)
	if snap := watchBatch(t, s, true, full); len(snap.Events) != 5 {
		t.Fatal("full transcript not selected")
	}
	write(t, db+"-wal", strings.Repeat("x", 36))
	watchBatch(t, s, false, db+"-wal", db, full, short)
	write(t, full, prompt+reply+strings.Replace(prompt, `"step_index":1`, `"step_index":3`, 1))
	write(t, codex, baseLog()+item("r2", "one", "AgentMessage", "more"))
	var count int
	next, changed, e := s.ScanChanged(context.Background(), []string{db + "-wal", full, codex, db, short, full, codex}, func(p Progress) { count = p.Total })
	if e != nil || !changed || count != 2 || len(next.Events) != 7 || next.Sources[1].Indexed != 1 {
		t.Fatalf("batch: groups %d, changed %v, events %d, err %v", count, changed, len(next.Events), e)
	}
	if err = os.Remove(db + "-wal"); err != nil {
		t.Fatal(err)
	}
	watchBatch(t, s, false, db+"-wal")
}
func TestLiveCancelledAndInterruptedWrites(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sessions", "a.jsonl")
	write(t, p, baseLog())
	s := testStore(t, Settings{Auto: -1, Codex: true, CodexPath: dir})
	prev := watchBatch(t, s, true)
	write(t, p, `{"timestamp":`)
	if _, changed, e := s.ScanChanged(context.Background(), []string{p}, nil); !errors.Is(e, ErrPendingWrite) || changed {
		t.Fatal("should retry partial rewrite")
	}
	if current, e := s.Read(); e != nil || !reflect.DeepEqual(current, prev) {
		t.Fatal("partial rewrite dropped previous data")
	}
	write(t, p, baseLog()+item("r2", "one", "AgentMessage", "recovered"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, changed, e := s.ScanChanged(ctx, []string{p}, func(Progress) { cancel() }); !errors.Is(e, context.Canceled) || changed {
		t.Fatal("cancelled scan committed")
	}
	if recovered := watchBatch(t, s, true, p); len(recovered.Events) != 4 {
		t.Fatal("failed to recover after cancellation")
	}
}
func TestLivePartialSuccessAcrossClients(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	codex := filepath.Join(dir, "sessions", "a.jsonl")
	transcript := filepath.Join(dir, "brain", "id", ".system_generated", "logs", "transcript_full.jsonl")
	prompt := func(n int) string {
		return fmt.Sprintf(`{"step_index":%d,"created_at":"2026-09-01T12:00:00Z","type":"USER_INPUT","source":"USER_EXPLICIT","content":"hi"}`+"\n", n)
	}
	write(t, codex, baseLog())
	write(t, transcript, prompt(1))
	s := testStore(t, Settings{Codex: true, Antigravity: true, CodexPath: dir, AntiPath: dir, Auto: -1})
	initial := watchBatch(t, s, true)
	write(t, codex, `{"timestamp":`)
	previous := initial
	for i := 2; i <= 7; i++ {
		appendLog(t, transcript, prompt(i))
		paths := []string{codex, transcript}
		if i%2 == 0 {
			paths = nil // degraded polling and directory rediscovery
		}
		snap, changed, err := s.ScanChanged(ctx, paths, nil)
		if !errors.Is(err, ErrPendingWrite) || !changed || len(snap.Events) != 3+i || snap.Updated <= previous.Updated {
			t.Fatalf("mixed batch %d did not preserve Codex + commit Antigravity, updated=%v err=%v rows=%d", i, changed, err, len(snap.Events))
		}
		if _, changed, err = s.ScanChanged(ctx, []string{codex}, nil); changed || !errors.Is(err, ErrPendingWrite) {
			t.Fatal("failed-only retry must not publish an update")
		}
		if saved, err := s.Read(); err != nil || !reflect.DeepEqual(saved, snap) {
			t.Fatal("partial success missing from cache")
		}
		previous = snap
	}
	appendLog(t, transcript, prompt(8))
	if snap := watchBatch(t, s, true, transcript); len(snap.Events) != 11 {
		t.Fatal("independent client blocked by corrupt file")
	}
	write(t, codex, baseLog()+item("next", "one", "AgentMessage", "recovered"))
	write(t, transcript, `{"step_index":`)
	snap, changed, err := s.ScanChanged(ctx, []string{codex, transcript}, nil)
	if !changed || !errors.Is(err, ErrPendingWrite) || len(snap.Events) != 12 {
		t.Fatal("Codex recovery blocked by Antigravity")
	}
	write(t, transcript, prompt(1))
	if recovered := watchBatch(t, s, true); len(recovered.Events) != 5 {
		t.Fatal("missed recovery")
	}
	watchBatch(t, s, false)
}

func TestLiveInitialFailureRetriesUnchangedStamp(t *testing.T) {
	for _, cold := range []bool{false, true} {
		t.Run(fmt.Sprintf("cold=%t", cold), func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "sessions", "a.jsonl")
			s := testStore(t, Settings{Codex: true, CodexPath: dir, Auto: -1})
			if !cold {
				watchBatch(t, s, true)
			}
			// Simulate the same metadata before and after an exclusive writer
			// releases its handle. There may be no further notifications.
			write(t, path, strings.Repeat(" ", len(baseLog())))
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			snap, changed, err := s.ScanChanged(context.Background(), []string{path}, nil)
			if !changed || !errors.Is(err, ErrPendingWrite) || snap.Sources[0].Failed != 1 {
				t.Fatal("unreadable new log should be retried")
			}
			if _, changed, err = s.ScanChanged(context.Background(), nil, nil); changed || !errors.Is(err, ErrPendingWrite) {
				t.Fatal("unreadable group lost retry state")
			}
			write(t, path, baseLog())
			if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
				t.Fatal(err)
			}
			if recovered := watchBatch(t, s, true); len(recovered.Events) != 3 || recovered.Sources[0].Failed != 0 {
				t.Fatal("retry skipped unlocked log")
			}
		})
	}
}

func BenchmarkLiveDuplicate(b *testing.B) {
	dir := b.TempDir()
	s := testStore(b, Settings{Auto: -1, Codex: true, CodexPath: dir})
	p := filepath.Join(dir, "sessions", "a.jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(baseLog()), 0600); err != nil {
		b.Fatal(err)
	}
	if _, err := s.Scan(context.Background(), false, nil); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, changed, err := s.ScanChanged(context.Background(), []string{p}, nil); err != nil || changed {
			b.Fatal(changed, err)
		}
	}
}
