package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"agentwrapped/internal/data"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed build/selftest.js
var checks string

// --self-test uses synthetic local records, separate storage and a hidden
// window. No user-specified script, debug port or browser profile is used.
type selfTest struct {
	ctx    context.Context
	done   sync.Once
	failed bool
	dir    string
	cfg    data.Settings
}

func (test *selfTest) prepare(db *data.Store) error {
	codex := filepath.Join(test.dir, "mock", "codex")
	anti := filepath.Join(test.dir, "mock", "anti")
	test.cfg = data.Settings{Codex: true, Antigravity: true, CodexPath: codex, AntiPath: anti, Auto: -1}
	if err := db.SetConfig(test.cfg); err != nil {
		return err
	}
	p := filepath.Join(codex, "sessions", "rollout-test.jsonl")
	q := filepath.Join(anti, "brain", "sample", ".system_generated", "logs", "transcript_full.jsonl")
	for _, f := range []string{p, q} {
		if err := os.MkdirAll(filepath.Dir(f), 0700); err != nil {
			return err
		}
	}
	logs := `{"timestamp":"2026-01-01T12:00:00Z","type":"session_meta","payload":{"id":"s","source":"vscode","originator":"Codex Desktop"}}
{"timestamp":"2026-01-01T12:00:05Z","type":"turn_context","payload":{"turn_id":"t","model":"model-A"}}
{"timestamp":"2026-01-01T12:00:05Z","type":"event_msg","payload":{"type":"item_completed","turn_id":"t","item":{"id":"i","type":"UserMessage","content":[{"type":"text","text":"测试👨‍👩‍👧‍👦"}]}}}
{"timestamp":"2026-01-01T12:00:15Z","type":"event_msg","payload":{"type":"item_completed","turn_id":"t","item":{"id":"o","type":"AgentMessage","content":[{"type":"Text","text":"你好，朋友！"}]}}}
{"timestamp":"2026-01-01T12:00:18Z","type":"token_usage_record","payload":{"response_id":"rid","turn_id":"t","usage":{"total_tokens":123}}}
`
	if err := os.WriteFile(p, []byte(logs), 0600); err != nil {
		return err
	}
	return os.WriteFile(q, []byte(`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-01-01T10:00:00Z","content":"<USER_REQUEST>\n继续\n</USER_REQUEST>"}
{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-01-01T10:00:12Z","model":"model-B","content":"xyz","input_tokens":5,"output_tokens":3}
`), 0600)
}
func (test *selfTest) finish(status string) {
	test.done.Do(func() {
		test.failed = status != "PASS"
		fmt.Fprintln(os.Stdout, "Agent Wrapped self-test:", status)
		go wr.Quit(test.ctx)
	})
}
func (test *selfTest) run(ctx context.Context, app *App) {
	test.ctx = ctx
	// The two test signals append only to these predetermined temporary
	// fixtures. No renderer-controlled path or content is accepted.
	appendExample := func(path, lines string) {
		out, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			test.finish("test file unavailable")
			return
		}
		_, err = out.WriteString(lines)
		if out.Close() != nil || err != nil {
			test.finish("example write failed")
		}
	}
	wr.EventsOnce(ctx, "aw:test-codex", func(...interface{}) {
		appendExample(filepath.Join(test.cfg.CodexPath, "sessions", "rollout-test.jsonl"), `{"timestamp":"2026-01-01T12:05:00Z","type":"turn_context","payload":{"turn_id":"t2","model":"test-model"}}
{"timestamp":"2026-01-01T12:05:01Z","type":"event_msg","payload":{"type":"item_completed","turn_id":"t2","item":{"id":"p2","type":"UserMessage","content":[{"type":"text","text":"hi"}]}}}
{"timestamp":"2026-01-01T12:05:03Z","type":"event_msg","payload":{"type":"item_completed","turn_id":"t2","item":{"id":"r2","type":"AgentMessage","content":[{"type":"Text","text":"hey"}]}}}
`)
	})
	wr.EventsOnce(ctx, "aw:test-anti", func(...interface{}) {
		appendExample(filepath.Join(test.cfg.AntiPath, "brain", "sample", ".system_generated", "logs", "transcript_full.jsonl"), `{"step_index":2,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-01-01T12:06:00Z","content":"再试"}
{"step_index":3,"source":"MODEL","type":"PLANNER_RESPONSE","model":"model-B","created_at":"2026-01-01T12:06:07Z","content":"好的","input_tokens":6,"output_tokens":4}
`)
	})
	wr.EventsOnce(ctx, "aw:self-test", func(args ...interface{}) {
		if len(args) == 1 {
			if s, ok := args[0].(string); ok && len(s) < 180 {
				if s == "PASS" && runtime.GOOS == "darwin" && !app.tray.available.Load() {
					s = "FAIL macOS menu bar did not initialize"
				}
				test.finish(s)
				return
			}
		}
		test.finish("bad test result")
	})
	time.AfterFunc(60*time.Second, func() { test.finish("timed out") })
	wr.WindowExecJS(ctx, checks)
}

var errSelfTest = errors.New("desktop self-test failed")
