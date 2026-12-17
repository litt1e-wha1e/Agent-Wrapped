package data

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDictionaryBoundaries(t *testing.T) {
	words := termCounts("JavaScript Java 试试React吧 build UI reactive code_api API 继续继续")
	if words["java"] != 1 || words["javascript"] != 1 || words["ui"] != 1 || words["react"] != 1 || words["api"] != 1 || words["继续"] != 2 {
		t.Fatal("keyword boundary", words)
	}
}

func TestUsageBaselinesAndRealZero(t *testing.T) {
	raw := line("session_meta", meta) + start("t", "composer") + item("m", "t", "UserMessage", "hi")
	for _, info := range []string{
		`{"total_token_usage":{"total_tokens":1000},"last_token_usage":{"total_tokens":11}}`,
		`{"total_token_usage":{"total_tokens":1000},"last_token_usage":{"total_tokens":11}}`,
		`{"total_token_usage":{"total_tokens":1012}}`,
		`{"total_token_usage":{"total_tokens":2},"last_token_usage":{"input_tokens":1,"output_tokens":1}}`,
		`{"total_token_usage":{"total_tokens":0},"last_token_usage":{"total_tokens":0}}`,
	} {
		raw += line("event_msg", `{"type":"token_count","info":`+info+`}`)
	}
	path := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, path, raw)
	r, e := (CodexAdapter{}).Parse(context.Background(), Input{File: path})
	if e != nil || !r.Limited || len(r.Events) != 5 {
		t.Fatalf("unexpected coverage %v %v %v", e, r.Limited, len(r.Events))
	}
	for i, expected := range []int64{11, 12, 2, 0} {
		if v := r.Events[i+1].Tokens; v == nil || *v != expected {
			t.Errorf("usage %d should be %d", i, expected)
		}
	}
}

func TestShortLocalIdentifiersAndReplays(t *testing.T) {
	dir := t.TempDir()
	var events []Fact
	for i, id := range []string{"abc", "def", "abc"} {
		p := filepath.Join(dir, string(rune('a'+i))+".jsonl")
		write(t, p, strings.Replace(baseLog(), `"id":"s"`, `"id":"`+id+`"`, 1))
		r, err := (CodexAdapter{}).Parse(context.Background(), Input{File: p})
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, r.Events...)
	}
	out := readUnique(events)
	if len(out) != 6 {
		t.Fatalf("wanted two distinct source sessions and one duplicate, got %d events", len(out))
	}
	for _, e := range out {
		if e.ID != "" {
			t.Fatal("dedup key leaked across UI boundary")
		}
	}
}

func TestOlderResponseItemsIgnoreInjectedAndTools(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.jsonl")
	raw := line("session_meta", meta)
	for _, p := range []string{
		`{"type":"message","role":"user","content":[{"type":"input_text","text":"<environment_context>hidden"}]}`,
		`{"type":"message","role":"system","content":"hidden"}`,
		`{"type":"message","role":"user","content":"hi"}`,
		`{"type":"message","role":"assistant","recipient":"shell","content":"private"}`,
		`{"type":"message","role":"assistant","phase":"analysis","content":"private"}`,
		`{"type":"message","role":"assistant","phase":"final_answer","content":"ok"}`,
		`{"type":"message","role":"user","content":"hi"}`,
		`{"type":"message","role":"assistant","content":"👨‍👩‍👦"}`,
	} {
		raw += line("response_item", p)
	}
	write(t, path, raw)
	r, e := (CodexAdapter{}).Parse(context.Background(), Input{File: path})
	if e != nil || len(r.Events) != 4 || !r.Limited || r.Events[0].Turn == r.Events[1].Turn || r.Events[3].Chars != 1 {
		t.Fatalf("%+v %v", r, e)
	}
}

func TestAntiTranscriptOwnershipAndTrailingSteps(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "a.db")
	full := filepath.Join(d, "full.jsonl")
	write(t, full, `{"step_index":0,"created_at":"2026-01-01T00:00:00Z","source":"USER_EXPLICIT","type":"USER_INPUT","content":"hi"}`+"\n")
	db, err := sql.Open("sqlite", sqliteURI(p))
	if err != nil {
		t.Fatal(err)
	}
	at := block(5, block(1, varField(1, 1767225601)))
	reply := append(block(20, block(1, []byte("回答"))), at...)
	_, err = db.Exec(`create table parent_references(p);create table trajectory_meta(trajectory_type,source);
 insert into trajectory_meta values(4,1);create table steps(idx,step_type,step_payload);
 create table gen_metadata(idx,data);insert into steps values(1,15,?)`, reply)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	in := Input{ID: "x", Full: full, DB: p}
	r, err := (AntiAdapter{}).Parse(context.Background(), in)
	if err != nil || len(r.Events) != 2 || r.Events[1].Chars != 2 || !r.Limited {
		t.Fatalf("missing committed step %+v %v", r, err)
	}
	db, err = sql.Open("sqlite", sqliteURI(p))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("insert into parent_references values(1)"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	r, err = (AntiAdapter{}).Parse(context.Background(), in)
	if err != nil || !r.Filtered || len(r.Events) > 0 {
		t.Fatal("child transcript escaped parent filter")
	}
}

func TestAntiImplicitTurnBoundary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, path, `{"step_index":0,"created_at":"2026-01-01T00:00:00Z","source":"USER_EXPLICIT","type":"USER_INPUT","content":"hi"}
{"step_index":1,"created_at":"2026-01-01T00:00:01Z","source":"MODEL","type":"PLANNER_RESPONSE","model":"A","content":"OK"}
{"step_index":2,"created_at":"2026-01-01T00:00:02Z","source":"USER_IMPLICIT","type":"USER_INPUT","content":"skip"}
{"step_index":3,"created_at":"2026-01-01T00:00:03Z","source":"MODEL","type":"PLANNER_RESPONSE","model":"B","content":"skip"}`)
	r, e := (AntiAdapter{}).Parse(context.Background(), Input{ID: "a", Full: path})
	if e != nil || len(r.Events) != 2 || r.Events[0].Model != "A" {
		t.Fatal(r, e)
	}
}

func TestRevocationAndCancelledScan(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions", "x.jsonl")
	write(t, path, baseLog())
	db, err := Open(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cfg := Settings{Codex: true, CodexPath: dir}
	if e := db.SetConfig(cfg); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Scan(context.Background(), false, nil); e != nil {
		t.Fatal(e)
	}
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = db.Scan(stopped, true, nil); err == nil {
		t.Fatal("expected cancelled scan")
	}
	if s, e := db.Read(); e != nil || len(s.Events) != 3 {
		t.Fatal("interrupted scan changed cache")
	}
	cfg.Codex = false
	if e := db.SetConfig(cfg); e != nil {
		t.Fatal(e)
	}
	if s, e := db.Read(); e != nil || len(s.Events) != 0 {
		t.Fatal("disabled source still visible")
	}
	if b, e := os.ReadFile(path); e != nil || string(b) != baseLog() {
		t.Fatal("changed original")
	}
	cfg.CodexPath = `\\example.invalid\history`
	if db.SetConfig(cfg) == nil {
		t.Fatal("UNC path accepted")
	}
}
