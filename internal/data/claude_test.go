package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestClaudeDiscoveryBounds(t *testing.T) {
	root := t.TempDir()
	projects := filepath.Join(root, "projects")
	t.Setenv("CLAUDE_CONFIG_DIR", root)
	if ClaudeRoots(Settings{}) != nil {
		t.Fatal("disabled source")
	}
	cfg := Settings{Claude: true}
	if !reflect.DeepEqual(ClaudeRoots(cfg), []string{projects}) {
		t.Fatal("CLAUDE_CONFIG_DIR not honored")
	}
	for _, name := range []string{"history.jsonl", "projects/a/agent-side.jsonl", "projects/a/main/subagents/agent-side.jsonl", "projects/a/main/tool-results/log.jsonl", "projects/a/sessions-index.json", "projects/a/main.jsonl", "projects/b/other.jsonl"} {
		write(t, filepath.Join(root, name), "")
	}
	for _, dir := range []string{"", root, projects} {
		cfg.ClaudePath = dir
		src, jobs := (ClaudeAdapter{}).Discover(cfg)
		if !src.Enabled || !src.Found || src.Failed != 0 || src.Files != 2 || len(jobs) != 2 || jobs[0].ID == jobs[1].ID {
			t.Fatalf("unexpected discovery %+v", src)
		}
	}
	cfg.ClaudePath = t.TempDir()
	if src, files := (ClaudeAdapter{}).Discover(cfg); src.Found || src.Failed != 0 || len(files) != 0 {
		t.Fatal("manual location did not override environment")
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	if roots := ClaudeRoots(Defaults()); len(roots) != 2 || filepath.Base(roots[0]) != "projects" {
		t.Fatal("bad defaults")
	}
}

// Synthetic envelopes mirror the public transcript examples in docs/CLAUDE.md.
const claudePrompt = `{"type":"user","uuid":"user-1","entrypoint":"claude-desktop","sessionId":"synthetic-session","timestamp":"2026-07-01T00:00:01Z","origin":{"kind":"human"},"promptSource":"sdk","turnOrigin":"human","message":{"role":"user","content":[{"type":"text","text":"<system-reminder>filtered</system-reminder>"},{"type":"image","source":{"data":"secret-image"}},{"type":"text","text":"继续👨‍👩‍👧‍👦"}]}}` + "\n"
const claudeAnswer = `{"type":"assistant","uuid":"answer-1","entrypoint":"claude-desktop","sessionId":"synthetic-session","timestamp":"2026-07-01T00:00:02Z","requestId":"request-a","apiBlockIndex":1,"message":{"role":"assistant","model":"claude-a","id":"message-a","content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":1,"output_tokens":8,"cache_creation_input_tokens":5,"cache_read_input_tokens":7,"cache_creation":{"ephemeral_5m_input_tokens":5}}}}` + "\n"
const claudeNext = `{"type":"user","uuid":"user-2","entrypoint":"cli","sessionId":"synthetic-session","timestamp":"2026-07-01T00:00:04Z","message":{"role":"user","content":"继续"}}` + "\n"

func decodeClaude(t *testing.T, raw string) Result {
	t.Helper()
	p := filepath.Join(t.TempDir(), "conversation.jsonl")
	write(t, p, raw)
	r, err := (ClaudeAdapter{}).Parse(context.Background(), Input{File: p, Client: Claude, ID: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestClaudeChannelsUsageAndPrivacy(t *testing.T) {
	raw := claudePrompt + claudePrompt + `{"type":"assistant","uuid":"thought","entrypoint":"claude-desktop","timestamp":"2026-07-01T00:00:01.5Z","requestId":"request-a","apiBlockIndex":0,"message":{"role":"assistant","model":"claude-a","id":"message-a","content":[{"type":"thinking","thinking":"secret-reasoning"},{"type":"tool_use","input":{"text":"secret-tool"}}],"usage":{"input_tokens":1,"output_tokens":1}}}
{"type":"user","uuid":"tool","timestamp":"2026-07-01T00:00:01.8Z","message":{"role":"user","content":[{"type":"tool_result","content":[{"type":"text","text":"secret-output"}]}]}}
{"type":"user","isCompactSummary":true,"message":{"role":"user","content":"secret-summary"}}
{"type":"assistant","isApiErrorMessage":true,"message":{"role":"assistant","content":"secret-error"}}
{"type":"assistant","message":{"role":"assistant","model":"<synthetic>","content":"secret-error"}}
{"type":"assistant","isSidechain":true,"message":{"role":"assistant","content":"secret-agent"}}
{"type":"system","message":{"role":"user","content":"secret-system"}}
` + claudeAnswer + claudeAnswer + strings.Replace(claudeAnswer, "answer-1", "copy", 1) +
		`{"type":"assistant","uuid":"answer-2","timestamp":"2026-07-01T00:00:03Z","requestId":"request-a","apiBlockIndex":2,"message":{"role":"assistant","model":"claude-a","id":"message-a","content":[{"type":"text","text":"\u0060ab\u0060"}]}}
` + claudeNext + `{"type":"assistant","uuid":"answer-3","timestamp":"2026-07-01T00:00:05Z","entrypoint":"cli","requestId":"request-b","message":{"role":"assistant","model":"claude-b","id":"message-b","content":"🦊","usage":{"input_tokens":2,"output_tokens":3}}}`
	r := decodeClaude(t, raw)
	e := r.Events
	if r.Lost != 0 || r.Limited || r.Filtered || len(e) != 7 {
		t.Fatalf("bad transcript %+v", r)
	}
	for i, f := range e {
		want, model, turn := Claude, "claude-a", e[0].Turn
		if i >= 4 {
			want, model, turn = ClaudeCLI, "claude-b", e[4].Turn
		}
		if f.Client != want || f.Model != model || f.Thread != e[0].Thread || f.Turn != turn {
			t.Fatalf("bad attribution %+v", f)
		}
	}
	if e[0].Turn == e[4].Turn || e[0].Kind != "prompt" || e[0].Words["继续"] != 1 || e[0].Chars != 3 || e[1].Chars != 2 || *e[2].Tokens != 21 || e[3].Code != 2 || e[4].Chars != 2 || e[5].Chars != 1 || *e[6].Tokens != 5 {
		t.Fatalf("bad totals %+v", e)
	}
	summary, _ := json.Marshal(r)
	for _, s := range []string{"secret-", "synthetic-session", "user-1", "request-a", "message-a", "👨"} {
		if strings.Contains(string(summary), s) {
			t.Fatalf("sensitive field retained %q", s)
		}
	}
}

func TestClaudeExcludeOtherSurfacesAndAutomation(t *testing.T) {
	for _, row := range []string{
		`"entrypoint":"sdk-cli"`, `"entrypoint":"sdk-ts"`, `"entrypoint":"claude-vscode"`,
		`"entrypoint":"local-agent"`, `"entrypoint":"cli","remoteSourced":true`, `"turnOrigin":"scheduled"`,
		`"origin":{"kind":"task-notification"}`, `"isMeta":true,"promptSource":"system"`,
		`"isMeta":true,"queueSkipAttachments":true,"promptSource":"sdk"`,
	} {
		injected := `{"type":"user","uuid":"auto","timestamp":"2026-07-01T00:00:06Z","message":{"role":"user","content":"ignore"},` + row + "}\n"
		r := decodeClaude(t, claudePrompt+injected+claudeAnswer)
		if len(r.Events) != 1 || r.Events[0].Model != "" {
			t.Fatalf("contamination after %s: %+v", row, r)
		}
	}
	for _, row := range []string{`"agentId":"worker"`, `"isSidechain":true`, `"isMeta":true`, `"isVirtual":true`, `"isVisibleInTranscriptOnly":true`, `"renderedRole":"system"`} {
		r := decodeClaude(t, strings.Replace(claudePrompt, `"entrypoint":"claude-desktop"`, row, 1)+claudeAnswer)
		if !r.Filtered || len(r.Events) > 0 {
			t.Fatalf("unexpected %s", row)
		}
	}
	for _, text := range []string{"<command-name>/clear", "<task-notification>", "<teammate-message>", "[Request interrupted by user]", "<local-command-stdout>", "<bash-input>date", "<bash-stdout>"} {
		r := decodeClaude(t, strings.Replace(claudeNext, "继续", text, 1)+claudeAnswer)
		if !r.Filtered || len(r.Events) > 0 {
			t.Fatalf("unexpected %s", text)
		}
	}
}

func TestClaudeUnknownAndInvalidCounters(t *testing.T) {
	raw := strings.ReplaceAll(claudePrompt+claudeAnswer, `"entrypoint":"claude-desktop",`, "")
	for _, invalid := range []string{"-1", "1.2", "9007199254740992", "null", "\"5\""} {
		r := decodeClaude(t, strings.Replace(raw, `"input_tokens":1`, `"input_tokens":`+invalid, 1)+"{bad row}\n"+strings.Replace(claudeNext, "2026-07-01", "0000-00-00", 1))
		if !r.Limited || r.Lost != 2 || len(r.Events) != 2 || r.Events[0].Client != ClaudeUnknown || r.Events[1].Client != ClaudeUnknown {
			t.Fatalf("invalid counter %s %+v", invalid, r)
		}
	}
	r := decodeClaude(t, strings.Replace(claudePrompt, `"entrypoint":"claude-desktop",`, "", 1)+claudeAnswer)
	if r.Limited || r.Events[0].Client != Claude {
		t.Fatal("failed to use response metadata")
	}
	r = decodeClaude(t, strings.Replace(claudePrompt, "claude-desktop", "claude-desktop-3p", 1))
	if !r.Limited || r.Events[0].Client != Claude || r.Events[0].Model != "" {
		t.Fatal("unknown model not preserved")
	}
}

func TestClaudeForkAndTailParity(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "projects", "alpha", "main.jsonl")
	write(t, p, claudePrompt)
	s := testStore(t, Settings{Claude: true, ClaudePath: d, Auto: -1})
	before := watchBatch(t, s, true)
	// The first live change after a cold scan seeds the bounded decoder.
	appendLog(t, p, `{"type":"progress"}`+"\n")
	watchBatch(t, s, false, p)
	tail := s.live.tails[s.live.jobs[0].input.ID]
	if tail == nil {
		t.Fatal("no checkpoint")
	}
	appendLog(t, p, claudeAnswer)
	after := watchBatch(t, s, true, p)
	if s.live.tails[s.live.jobs[0].input.ID] != tail || len(after.Events) != 3 || after.Events[0].Model != "claude-a" || before.Events[0].Model != "" {
		t.Fatal("append did not safely backfill model")
	}
	appendLog(t, p, claudeAnswer+`{"type":"api-request-blob","data":"hidden"}`+"\n")
	watchBatch(t, s, false, p)
	fork := filepath.Join(d, "projects", "alpha", "branch.jsonl")
	copied := strings.ReplaceAll(claudePrompt+claudeAnswer+claudeNext, "synthetic-session", "fork")
	for _, id := range []string{"user-1", "answer-1"} {
		copied = strings.Replace(copied, fmt.Sprintf(`"uuid":"%s"`, id), fmt.Sprintf(`"uuid":"new-%s","forkedFrom":{"sessionId":"synthetic-session","messageUuid":"%s"}`, id, id), 1)
	}
	write(t, fork, copied)
	changed := watchBatch(t, s, true, fork)
	if len(changed.Events) != 4 || changed.Events[0].Thread == changed.Events[3].Thread || changed.Events[3].Client != ClaudeCLI {
		t.Fatalf("fork was counted twice %+v", changed.Events)
	}
	cold, err := s.Scan(context.Background(), true, nil)
	if err != nil || !reflect.DeepEqual(changed.Events, cold.Events) {
		t.Fatalf("tail divergence %v", err)
	}
	cached, err := s.Read()
	if err != nil || !reflect.DeepEqual(cold.Events, cached.Events) {
		t.Fatal("cache divergence")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (ClaudeAdapter{}).Parse(ctx, Input{File: p}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation ignored")
	}
}
