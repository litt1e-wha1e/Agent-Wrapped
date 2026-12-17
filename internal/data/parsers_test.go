package data

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0600); err != nil {
		t.Fatal(err)
	}
}
func line(tag, payload string) string {
	return fmt.Sprintf(`{"timestamp":"2026-09-01T09:03:01.000Z","type":"%s","payload":%s}`+"\n", tag, payload)
}
func item(id, tid, kind, text string) string {
	b, _ := json.Marshal(text)
	return line("event_msg", fmt.Sprintf(`{"type":"item_completed","turn_id":"%s","item":{"id":"%s","type":"%s","content":[{"type":"Text","text":%s}]}}`, tid, id, kind, b))
}
func start(id, trigger string) string {
	return line("event_msg", fmt.Sprintf(`{"type":"task_started","turn_id":"%s","turn_attribution":{"turn_trigger":"%s"}}`, id, trigger))
}

const meta = `{"id":"s","source":"vscode","thread_source":"user","originator":"Codex Desktop"}`

func baseLog() string {
	return line("session_meta", meta) + start("one", "composer") +
		line("turn_context", `{"turn_id":"one","model":"gpt-a"}`) +
		line("response_item", `{"type":"message","role":"user","content":[{"type":"input_text","text":"exclude duplicate"}]}`) +
		item("i", "one", "UserMessage", "继续🐈‍⬛") +
		item("i", "one", "UserMessage", "继续🐈‍⬛") +
		line("response_item", `{"type":"reasoning","summary":"private"}`) +
		line("event_msg", `{"type":"item_completed","turn_id":"one","item":{"type":"CommandExecution","aggregated_output":"excluded"}}`) +
		line("event_msg", `{"type":"token_count","info":{"total_token_usage":{"total_tokens":200}}}`) +
		line("token_usage_record", `{"turn_id":"one","response_id":"id","usage":{"total_tokens":200}}`) +
		line("token_usage_record", `{"turn_id":"one","response_id":"id","usage":{"total_tokens":200}}`) +
		item("r", "one", "AgentMessage", "回复!") +
		line("event_msg", `{"type":"agent_message","message":"reply duplicate"}`) +
		line("event_msg", `{"type":"task_complete","last_agent_message":"exclude duplicate"}`)
}
func TestGraphemesAndCode(t *testing.T) {
	for s, want := range map[string]int{"中文,😀": 4, "👍🏿👨‍👩‍👧‍👦🇨🇳e\u0301": 4, "a\r\nb\n": 4, "中  English\n": 11, "": 0} {
		if v := chars(s); v != want {
			t.Errorf("got %d, want %d", v, want)
		}
	}
	if x := codeChars("说明 `ab`\n```go\n中🙂\n```\n"); x != 5 {
		t.Errorf("got %d code characters", x)
	}
	if codeChars("plain\n") != 0 || codeChars("~~~\nabc\n~~~") != 4 {
		t.Fatal("fence error")
	}
	if safeModel("sk-secret") != "" || safeModel("=x") != "" || safeModel("Gemini 4 (High)") == "" {
		t.Fatal("model sanitation")
	}
}
func TestCodexNewDesktop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	raw := baseLog() + start("next", "composer") + line("turn_context", `{"turn_id":"next","model":"gpt-b"}`) +
		item("i", "next", "UserMessage", "继续") + "{notjson}\n" + item("j", "next", "UserMessage", "继续") +
		item("r", "next", "AgentMessage", "答") +
		start("again", "resume_interrupted_task") + item("n", "again", "AgentMessage", "续") +
		start("auto", "automation_heartbeat_scheduled") + item("i", "auto", "UserMessage", "skip") +
		item("j", "auto", "AgentMessage", "skip")
	write(t, path, raw)
	res, err := (CodexAdapter{}).Parse(context.Background(), Input{File: path})
	if err != nil || res.Lost != 1 || len(res.Events) != 7 {
		t.Fatalf("events=%d lost=%d err=%v", len(res.Events), res.Lost, err)
	}
	prompts, out, tokens := 0, 0, int64(0)
	turns := map[string]bool{}
	for _, f := range res.Events {
		turns[f.Turn] = true
		switch f.Kind {
		case "prompt":
			prompts += f.Chars
			if f.Words["继续"] != 1 {
				t.Fatal("missing lexicon count")
			}
		case "reply":
			out += f.Chars
		case "usage":
			tokens += *f.Tokens
		}
		if f.Turn == hash("one") && f.Model != "gpt-a" {
			t.Fatal("context mismatch")
		}
		if f.Turn == hash("next") && f.ID != hash("codex:reply:s/again:n:0") && f.Model != "gpt-b" {
			t.Fatal("model switch")
		}
	}
	if prompts != 7 || out != 5 || tokens != 200 || len(turns) != 2 {
		t.Fatalf("totals %v %v %v %v", prompts, out, tokens, len(turns))
	}
}
func TestCodexLegacyAndSkip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "small.jsonl")
	for _, s := range []string{`{"source":{"subagent":{"thread_spawn":{}}}}`, `{"source":"exec"}`, `{"source":"vscode","thread_source":"automation"}`, `{"source":"vscode","agent_role":"worker"}`} {
		write(t, p, line("session_meta", s)+baseLog())
		r, err := (CodexAdapter{}).Parse(context.Background(), Input{File: p})
		if err != nil || !r.Filtered || len(r.Events) != 0 {
			t.Fatal("unexpected child data")
		}
	}
	write(t, p, line("session_meta", meta)+
		line("turn_context", `{"model":"old"}`)+line("event_msg", `{"type":"user_message","message":"你好"}`)+
		line("event_msg", `{"type":"agent_message","message":"我在"}`)+
		line("event_msg", `{"type":"token_count","info":{"total_token_usage":{"total_tokens":12}}}`)+
		line("event_msg", `{"type":"token_count","info":{"total_token_usage":{"total_tokens":12}}}`)+
		line("event_msg", `{"type":"token_count","info":{"total_token_usage":{"total_tokens":22}}}`))
	r, err := (CodexAdapter{}).Parse(context.Background(), Input{File: p})
	if err != nil || len(r.Events) != 4 || !r.Limited || *r.Events[3].Tokens != 10 {
		t.Fatalf("legacy %+v %v", r, err)
	}
}
func TestCompressedDiscoveryCacheAndPrivacy(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sessions", "old.jsonl.zst")
	enc, _ := zstd.NewWriter(nil)
	write(t, p, string(enc.EncodeAll([]byte(baseLog()), nil)))
	enc.Close()
	write(t, filepath.Join(dir, "archived_sessions", "old.jsonl"), baseLog())
	db, err := Open(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.SetConfig(Settings{Codex: true, CodexPath: dir}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	scan := func() Snapshot {
		snap, e := db.Scan(ctx, false, nil)
		if e != nil {
			t.Fatal(e)
		}
		return snap
	}
	s := scan()
	if len(s.Events) != 3 || s.Sources[0].Files != 1 || s.Sources[0].Indexed != 1 {
		t.Fatalf("%+v", s.Sources)
	}
	if scan().Sources[0].Cached != 1 {
		t.Fatal("not cached")
	}
	secret := "test-secret-never-store-anywhere"
	data := baseLog() + item("new", "one", "UserMessage", secret)
	write(t, strings.TrimSuffix(p, ".zst"), data)
	if s = scan(); len(s.Events) != 4 || s.Sources[0].Cached != 0 {
		t.Fatal("plain precedence or invalidation")
	}
	persist, e := db.Read()
	if e != nil || len(persist.Events) != 4 {
		t.Fatal("cache read")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "data", "wrapped.sqlite"))
	if strings.Contains(string(b), secret) {
		t.Fatal("prompt text in cache")
	}
	if err = db.Clear(); err != nil {
		t.Fatal(err)
	}
	snap, _ := db.Read()
	if len(snap.Events) != 0 {
		t.Fatal("clear")
	}
	orig, _ := os.ReadFile(strings.TrimSuffix(p, ".zst"))
	if string(orig) != data {
		t.Fatal("source was modified")
	}
}
func TestAntiRolesAndMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transcript_full.jsonl")
	w := func(i int, source, typ, rest string) string {
		return fmt.Sprintf(`{"step_index":%d,"source":"%s","type":"%s","created_at":"2026-12-01T05:00:00Z",%s}`+"\n", i, source, typ, rest)
	}
	raw := w(0, "SYSTEM", "SYSTEM_MESSAGE", `"content":"ignore"`) + w(1, "USER_EXPLICIT", "USER_INPUT", `"content":"<USER_REQUEST>\n你好\n</USER_REQUEST><ADDITIONAL_METADATA>path"`) +
		w(2, "MODEL", "PLANNER_RESPONSE", `"model":"gemini","thinking":"private","input_tokens":14,"output_tokens":6,"cache_read_tokens":48`) +
		w(3, "MODEL", "PLANNER_RESPONSE", `"model":"gemini","content":"原始"`) + w(3, "MODEL", "PLANNER_RESPONSE", `"model":"gemini","content":"AI!"`) +
		w(4, "MODEL", "GENERIC", `"content":"tool"`) + w(5, "USER_IMPLICIT", "USER_INPUT", `"content":"injection"`)
	write(t, path, raw)
	s, e := (AntiAdapter{}).Parse(context.Background(), Input{ID: "a", Full: path, Transcript: path})
	if e != nil || len(s.Events) != 3 || s.Events[0].Chars != 2 || s.Events[0].Model != "gemini" || s.Events[1].Chars != 3 || *s.Events[2].Tokens != 68 {
		t.Fatalf("%+v %v", s, e)
	}
	s, e = (AntiAdapter{}).Parse(context.Background(), Input{ID: "a", Legacy: "not-readable.pb"})
	if e != nil || !s.Encrypted || len(s.Events) > 0 {
		t.Fatal("encrypted source must not be guessed")
	}
}
func varField(num int, n uint64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, uint64(num<<3)), n)
}
func block(num int, p ...[]byte) []byte {
	var b []byte
	for _, s := range p {
		b = append(b, s...)
	}
	return append(binary.AppendUvarint(binary.AppendUvarint(nil, uint64((num<<3)|2)), uint64(len(b))), b...)
}
func TestAntiSQLiteFallback(t *testing.T) {
	p := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", sqliteURI(p))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("create table steps(idx,step_type,step_payload);create table gen_metadata(idx,data)")
	if err != nil {
		t.Fatal(err)
	}
	at := block(5, block(1, varField(1, uint64(time.Now().Unix()))))
	user := append(block(19, block(3, block(1, []byte("提示")))), at...)
	reply := append(block(20, block(1, []byte("答")), block(3, []byte("hide"))), at...)
	meta := append(block(1, block(21, []byte("alpha")), block(4, varField(2, 100), varField(3, 3), varField(5, 7))), block(2, []byte{3})...)
	if _, err = db.Exec("insert into steps values(1,14,?),(3,15,?)", user, reply); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("insert into gen_metadata values(100,?)", meta); err != nil {
		t.Fatal(err)
	}
	db.Close()
	r, e := (AntiAdapter{}).Parse(context.Background(), Input{ID: "one", DB: p})
	if e != nil || len(r.Events) != 3 || r.Events[0].Model != "alpha" || r.Events[1].Chars != 1 || *r.Events[2].Tokens != 110 {
		t.Fatalf("%+v %v", r, e)
	}
	if fileExists(p+"-wal") || fileExists(p+"-shm") {
		t.Fatal("source sidecar was created")
	}
}
