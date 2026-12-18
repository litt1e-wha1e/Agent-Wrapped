package data

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func appendLog(t testing.TB, p, raw string) {
	t.Helper()
	f, e := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0600)
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.WriteString(raw)
	if closeErr := f.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if e != nil {
		t.Fatal(e)
	}
}

func assertColdEquivalent(t *testing.T, s *Store, path string) {
	t.Helper()
	stored, e := s.Read()
	if e != nil {
		t.Fatal(e)
	}
	r, e := (CodexAdapter{}).Parse(context.Background(), Input{File: path})
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(readUnique(r.Events), stored.Events) || r.Lost != stored.Sources[0].Lost || r.Limited != (stored.Sources[0].Limited > 0) {
		t.Fatalf("tail and full results diverged, rows=%d/%d", len(stored.Events), len(r.Events))
	}
}

func TestLiveTailMatchesColdReplay(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sessions", "r.jsonl")
	write(t, p, line("session_meta", meta))
	s := testStore(t, Settings{Auto: -1, Codex: true, CodexPath: dir})
	watchBatch(t, s, true)
	var decoder streamDecoder
	push := func(change bool, raw string) {
		t.Helper()
		appendLog(t, p, raw)
		watchBatch(t, s, change, p)
		assertColdEquivalent(t, s, p)
		current := s.live.tails[s.live.jobs[0].input.ID]
		if current == nil || decoder != nil && decoder != current.decoder {
			t.Fatal("lost a valid append checkpoint")
		}
		decoder = current.decoder
	}
	const phrase = "synthetic never keep this message"
	push(true, start("one", "composer")+line("turn_context", `{"turn_id":"one","model":"A"}`)+line("response_item", `{"type":"message","role":"user","content":"mirror"}`))
	push(true, item("i", "one", "UserMessage", phrase))
	push(false, item("i", "one", "UserMessage", phrase))
	push(true, item("i2", "one", "UserMessage", phrase))
	push(false, line("response_item", `{"type":"function_call_output","output":"`+strings.Repeat("x", 100000)+`"}`))
	push(true, line("event_msg", `{"type":"agent_message","message":"first visible"}`))
	push(true, item("r", "one", "AgentMessage", "answer"))
	push(true, line("event_msg", `{"type":"token_count","info":{"total_token_usage":{"total_tokens":20}}}`))
	push(false, line("event_msg", `{"type":"token_count","info":{"total_token_usage":{"total_tokens":20}}}`))
	use := line("token_usage_record", `{"turn_id":"one","response_id":"usage1","usage":{"total_tokens":21}}`)
	push(true, use)
	push(false, use)
	push(true, start("retry", "resume_interrupted_task")+item("rr", "retry", "AgentMessage", "more"))
	push(true, start("two", "composer")+line("turn_context", `{"turn_id":"two","model":"B"}`)+item("i", "two", "UserMessage", "hi"))
	push(true, line("event_msg", `{"type":"token_count","info":{"total_token_usage":{"total_tokens":40}}}`))
	push(false, start("auto", "automation_heartbeat_scheduled")+item("m", "auto", "UserMessage", "ignore"))
	snap, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	var prompts, outputs, tokens int
	for _, f := range snap.Events {
		switch f.Kind {
		case "prompt":
			prompts++
		case "reply":
			outputs++
		case "usage":
			tokens += int(*f.Tokens)
		}
	}
	if prompts != 3 || outputs != 2 || tokens != 41 {
		t.Fatalf("unexpected counts %d,%d,%d", prompts, outputs, tokens)
	}
	for _, r := range decoder.(*codexDecoder).order {
		if strings.Contains(fmt.Sprintf("%+v", r), phrase) {
			t.Fatal("raw user input retained in tail state")
		}
	}
}

func TestLiveTailRewriteSplitAndReplace(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "sessions", "r.jsonl")
	write(t, p, baseLog())
	s := testStore(t, Settings{Auto: -1, Codex: true, CodexPath: d})
	watchBatch(t, s, true)
	appendLog(t, p, item("s", "one", "AgentMessage", "more"))
	before := watchBatch(t, s, true, p)
	raw := item("split", "one", "AgentMessage", "回复")
	cut := strings.Index(raw, "回") + 1 // split a UTF-8 character across two writes
	appendLog(t, p, raw[:cut])
	if _, changed, err := s.ScanChanged(context.Background(), []string{p}, nil); !errors.Is(err, ErrPendingWrite) || changed {
		t.Fatal("partial line should be retried")
	}
	if cached, err := s.Read(); err != nil || !reflect.DeepEqual(cached, before) {
		t.Fatal("partial event was committed")
	}
	appendLog(t, p, raw[cut:])
	watchBatch(t, s, true, p)
	assertColdEquivalent(t, s, p)
	first := s.live.tails[s.live.jobs[0].input.ID]
	// Rewrite in-place with a larger file. Its beginning no longer agrees.
	replacement := strings.Replace(baseLog(), `"id":"s"`, `"id":"m"`, 1) + item("rr", "one", "AgentMessage", strings.Repeat("different", 1024))
	write(t, p, replacement)
	watchBatch(t, s, true, p)
	assertColdEquivalent(t, s, p)
	if first == s.live.tails[s.live.jobs[0].input.ID] {
		t.Fatal("cursor reused after rewrite")
	}
	write(t, p, baseLog())
	watchBatch(t, s, true, p)
	assertColdEquivalent(t, s, p)
	tmp := filepath.Join(d, "replacement.tmp")
	write(t, tmp, replacement)
	if err := os.Rename(tmp, p); err != nil {
		t.Fatal(err)
	}
	watchBatch(t, s, true, p)
	assertColdEquivalent(t, s, p)
	appendLog(t, p, strings.TrimSuffix(item("last", "one", "AgentMessage", "valid no newline"), "\n"))
	watchBatch(t, s, true, p)
	assertColdEquivalent(t, s, p)
	if len(s.live.tails) != 0 {
		t.Fatal("unterminated lines cannot be resumed")
	}
	appendLog(t, p, "\n")
	watchBatch(t, s, false, p)
	assertColdEquivalent(t, s, p)
}
func TestLiveCompressedRotation(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sessions", "r.jsonl")
	write(t, p, baseLog())
	s := testStore(t, Settings{Auto: -1, Codex: true, CodexPath: dir})
	watchBatch(t, s, true)
	appendLog(t, p, item("x", "one", "AgentMessage", "more"))
	watchBatch(t, s, true, p)
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	zipped := p + ".zst"
	write(t, zipped, string(enc.EncodeAll([]byte(baseLog()), nil)))
	if err = os.Remove(p); err != nil {
		t.Fatal(err)
	}
	watchBatch(t, s, true, zipped, p)
	assertColdEquivalent(t, s, zipped)
	if len(s.live.tails) != 0 {
		t.Fatal("compressed file retained a tail")
	}
	write(t, zipped, string(enc.EncodeAll([]byte(baseLog()+item("r3", "one", "AgentMessage", "more")), nil)))
	watchBatch(t, s, true, zipped)
	assertColdEquivalent(t, s, zipped)
}
func TestLiveDecoderLimits(t *testing.T) {
	d := t.TempDir()
	s := testStore(t, Settings{Auto: -1, Codex: true, CodexPath: d})
	names := make([]string, maxLiveDecoders+1)
	for i := range names {
		names[i] = filepath.Join(d, "sessions", fmt.Sprintf("%d.jsonl", i))
		write(t, names[i], strings.Replace(baseLog(), `"id":"s"`, fmt.Sprintf(`"id":"s%d"`, i), 1))
	}
	watchBatch(t, s, true)
	for _, p := range names {
		appendLog(t, p, item("r2", "one", "AgentMessage", "more"))
		watchBatch(t, s, true, p)
	}
	if len(s.live.tails) != maxLiveDecoders {
		t.Fatal("unexpected tail cache size")
	}
	p := names[len(names)-1]
	var more strings.Builder
	for j := range maxRetainedTurns + 1 {
		more.WriteString(start(fmt.Sprint(j), "composer"))
	}
	appendLog(t, p, more.String())
	watchBatch(t, s, false, p)
	if len(s.live.tails) != maxLiveDecoders-1 {
		t.Fatal("very long decoder history retained")
	}
}

// Compare processing identical, non-user-visible appends to a synthetic 8 MiB
// history. Includes writing the update, but excludes discovery, SQLite and UI.
func BenchmarkCodexLiveAppend(b *testing.B) {
	base := baseLog() + strings.Repeat(line("response_item", `{"type":"function_call_output","output":"`+strings.Repeat("x", 8192)+`"}`), 1024)
	chunk := line("response_item", `{"type":"function_call_output","output":"ignored"}`)
	for _, method := range []string{"full", "tail"} {
		b.Run(method, func(b *testing.B) {
			in := Input{ID: "bench", File: filepath.Join(b.TempDir(), "r.jsonl")}
			if err := os.WriteFile(in.File, []byte(base), 0600); err != nil {
				b.Fatal(err)
			}
			parse := (CodexAdapter{}).Parse
			if method == "tail" {
				parse = make(jsonlTails).parse
			}
			ctx := context.Background()
			if _, err := parse(ctx, in); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				appendLog(b, in.File, chunk)
				if r, err := parse(ctx, in); err != nil || len(r.Events) != 3 {
					b.Fatal(err, len(r.Events))
				}
			}
		})
	}
}
