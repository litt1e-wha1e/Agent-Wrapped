package data

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexInteractiveChannels(t *testing.T) {
	cases := []struct{ header, channel string }{
		{meta, Codex},
		{`{"id":"s","source":"vscode","originator":"codex-tui"}`, CodexCLI},
		{`{"id":"s","originator":"codex-tui"}`, CodexCLI},
		{`{"id":"s","source":"exec","originator":"codex-tui"}`, ""},
		{`{"source":"cli","id":"s","originator":"codex_cli_rs","thread_source":"user"}`, CodexCLI},
		{`{"id":"s","originator":"codex_cli_rs"}`, CodexCLI},
		{`{"id":"s","source":"vscode","cli_version":"0.100.0"}`, CodexUnknown},
		{`{"id":"s","source":"app_server","originator":"codex_cli_rs"}`, CodexUnknown},
		{`{"id":"s","source":"cli","agent_path":"child"}`, ""},
		{`{"id":"s","source":"cli","thread_source":"subagent"}`, ""},
		{`{"id":"s","source":"exec","originator":"codex_cli_rs"}`, ""},
		{`{"id":"s","source":"mcp"}`, ""},
	}
	p := filepath.Join(t.TempDir(), "rollout.jsonl")
	for _, c := range cases {
		write(t, p, strings.Replace(baseLog(), meta, c.header, 1))
		r, err := (CodexAdapter{}).Parse(context.Background(), Input{File: p})
		if err != nil {
			t.Fatal(err)
		}
		if c.channel == "" {
			if !r.Filtered || len(r.Events) > 0 {
				t.Fatalf("non-interactive source included %s", c.header)
			}
			continue
		}
		if len(r.Events) != 3 || (c.channel == CodexUnknown && !r.Limited) {
			t.Fatalf("source %s: %+v", c.header, r)
		}
		for _, f := range r.Events {
			if f.Client != c.channel || f.Model != "gpt-a" {
				t.Fatalf("wrong attribution for %s: %+v", c.header, f)
			}
		}
	}
}

func TestCodexCLILiveArchiveAndChannelSwitch(t *testing.T) {
	dir := t.TempDir()
	cfg := Settings{Auto: -1, Codex: true, CodexPath: dir}
	s := testStore(t, cfg)
	p := filepath.Join(dir, "sessions", "rollout-cli.jsonl")
	archive := filepath.Join(dir, "archived_sessions", "rollout-cli.jsonl")
	const cli = `{"source":"cli","id":"terminal","originator":"codex_cli_rs"}`
	raw := strings.Replace(baseLog(), meta, cli, 1)
	write(t, p, raw)
	write(t, archive, raw)
	write(t, filepath.Join(dir, "sessions", "rollout-desktop.jsonl"), baseLog())
	out := watchBatch(t, s, true)
	if len(out.Events) != 6 || out.Sources[0].Sessions != 2 {
		t.Fatal("wrong product or archive totals")
	}
	appendLog(t, p, start("second", "user")+line("turn_context", `{"turn_id":"second","model":"new-model"}`)+line("event_msg", `{"type":"user_message","message":"hi"}`))
	watchBatch(t, s, true, p)
	appendLog(t, p, line("event_msg", `{"type":"agent_message","phase":"final_answer","message":"OK!"}`))
	out = watchBatch(t, s, true, p)
	if len(out.Events) != 8 {
		t.Fatalf("events %d", len(out.Events))
	}
	channels := map[string]int{}
	for _, f := range out.Events {
		channels[f.Client]++
		if f.Model == "new-model" && f.Client != CodexCLI {
			t.Fatal("lost CLI channel on append")
		}
	}
	if channels[Codex] != 3 || channels[CodexCLI] != 5 {
		t.Fatalf("channels: %v", channels)
	}
}

func TestLegacyPrefsDiscoverClaudeAndRespectExplicitDisable(t *testing.T) {
	s := testStore(t, Settings{})
	if _, err := s.db.Exec(`UPDATE meta SET v=? WHERE k='prefs'`, []byte(`{"scheduleVersion":1,"auto":0,"codex":false,"antigravity":false}`)); err != nil {
		t.Fatal(err)
	}
	cfg := s.Config()
	if !cfg.Claude || cfg.Auto != 0 || cfg.Codex || cfg.Antigravity {
		t.Fatalf("migration: %+v", cfg)
	}
	cfg.Claude = false
	if err := s.SetConfig(cfg); err != nil || s.Config().Claude {
		t.Fatal("disabled source restored on startup")
	}
	for _, paths := range []Settings{{ClaudePath: "relative"}, {AntiCLIPath: "relative"}} {
		if err := s.SetConfig(paths); err == nil {
			t.Fatal("relative path allowed")
		}
	}
}
