package data

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const agyPrompt = `{"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-01-01T00:00:00Z","content":"<USER_REQUEST>\n继续\n</USER_REQUEST><ADDITIONAL_METADATA>hidden</ADDITIONAL_METADATA>"}
`

const agyReply = `{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-01-01T00:00:01Z","content":"好👨‍👩‍👦","model":"gemini","thinking":"ignore","input_tokens":7,"output_tokens":2}
`

const agyNext = `{"step_index":3,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-01-01T01:00:00Z","content":"again"}
{"step_index":4,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-01-01T01:00:01Z","content":"done","model":"other"}
`

func agyPath(root, id, name string) string {
	return filepath.Join(root, "brain", id, ".system_generated", "logs", name+".jsonl")
}

func TestAntiCLIDiscovery(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	root := filepath.Join(home, ".gemini", "antigravity-cli")
	full := agyPath(root, "sample", "transcript_full")
	short := agyPath(root, "sample", "transcript")
	write(t, short, agyPrompt+agyReply)
	write(t, full, agyNext)
	write(t, filepath.Join(root, "history.jsonl"), "ignore")
	write(t, filepath.Join(root, "conversations", "legacy.pb"), "opaque")
	write(t, filepath.Join(home, ".gemini", "tmp", "unrelated.jsonl"), agyNext)

	cfg := Settings{Antigravity: true}
	source, files := (AntiAdapter{}).Discover(cfg)
	if !source.Found || source.Files != 2 || len(files) != 2 {
		t.Fatal("CLI discovery did not group projections")
	}
	cfg.AntiCLIPath = filepath.Join(root, "brain")
	if !reflect.DeepEqual(AntiRoots(cfg), []string{root}) {
		t.Fatal("custom selection was expanded")
	}
	s := testStore(t, cfg)
	snap := watchBatch(t, s, true)
	if len(snap.Events) != 5 || snap.Sources[1].Encrypted != 1 || snap.Sources[1].Sessions != 1 {
		t.Fatal("CLI checkpoints, source totals or encrypted files")
	}
	for _, f := range snap.Events {
		if f.Client != AntiCLI || f.ID != "" {
			t.Fatal("channel or internal ID")
		}
	}
	if snap.Events[0].Chars != 2 || snap.Events[1].Chars != 2 || *snap.Events[2].Tokens != 9 || snap.Events[3].Model != "other" {
		t.Fatal("request wrapping, graphemes or model attribution")
	}
	write(t, full, agyPrompt+agyReply+agyNext)
	watchBatch(t, s, true, full)
	write(t, short, agyNext)
	next, _, err := s.ScanChanged(context.Background(), []string{short}, nil)
	if err != nil || (next.Updated != 0 && len(next.Events) != 5) {
		t.Fatal("window rewrite")
	}
	cfg.AntiPath = filepath.Join(root, "conversations")
	src, files := (AntiAdapter{}).Discover(cfg)
	if src.Files != 2 || files[0].Channel != AntiUnknown {
		t.Fatal("ambiguous folder was attributed or counted twice")
	}
}

func TestAntiCLIResumeDedup(t *testing.T) {
	d, cli := t.TempDir(), t.TempDir()
	write(t, agyPath(d, "original", "transcript_full"), agyPrompt+agyReply)
	copyPath := agyPath(cli, "imported", "transcript_full")
	write(t, copyPath, agyPrompt+agyReply)
	s := testStore(t, Settings{Antigravity: true, AntiPath: d, AntiCLIPath: cli})
	first := watchBatch(t, s, true)
	if len(first.Events) != 3 || first.Events[0].Client != Anti || first.Sources[1].Sessions != 1 {
		t.Fatal("a complete App to CLI import was counted twice")
	}
	appendLog(t, copyPath, agyNext)
	next := watchBatch(t, s, true, copyPath)
	if len(next.Events) != 5 || next.Events[3].Client != AntiCLI || next.Sources[1].Sessions != 2 {
		t.Fatal("CLI continuation after cloned history was lost")
	}
	if saved, err := s.Read(); err != nil || !reflect.DeepEqual(saved, next) {
		t.Fatal("dedup changed after reading the cache")
	}
	// Repeated prompts alone, even simultaneous ones, do not prove a clone.
	write(t, agyPath(cli, "separate", "transcript_full"), agyPrompt+strings.Replace(agyReply, "好", "对", 1))
	write(t, agyPath(cli, "pending", "transcript_full"), agyPrompt)
	write(t, agyPath(cli, "original", "transcript_full"), agyPrompt)
	if all := watchBatch(t, s, true); len(all.Events) != 9 || all.Sources[1].Sessions != 4 {
		t.Fatal("matched an unrelated prompt or retained a same-ID partial mirror")
	}
	if err := os.Remove(copyPath); err != nil {
		t.Fatal(err)
	}
	if all := watchBatch(t, s, true, copyPath); len(all.Events) != 7 {
		t.Fatal("removed import was retained")
	}
}

func TestAntiCLIMirrorSupplementsFollowPrompt(t *testing.T) {
	withoutUsage := strings.Replace(agyReply, `,"model":"gemini","thinking":"ignore","input_tokens":7,"output_tokens":2`, "", 1)
	for _, tc := range []struct{ name, copyID, desktopReply string }{
		{"copied-turn-missing-usage", "import", withoutUsage},
		{"same-id-pending-turn", "original", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, cli := t.TempDir(), t.TempDir()
			desktop := agyPath(d, "original", "transcript_full")
			write(t, desktop, agyPrompt+tc.desktopReply)
			write(t, agyPath(cli, tc.copyID, "transcript_full"), agyPrompt+agyReply+agyNext)
			s := testStore(t, Settings{Antigravity: true, AntiPath: d, AntiCLIPath: cli})
			snap := watchBatch(t, s, true)
			if len(snap.Events) != 5 || snap.Events[2].Tokens == nil || *snap.Events[2].Tokens != 9 {
				t.Fatal("missing or duplicated usage")
			}
			for _, event := range snap.Events[:3] {
				if event.Client != Anti || event.Thread != snap.Events[0].Thread || event.Turn != snap.Events[0].Turn || event.Model != "gemini" {
					t.Fatal("supplementary metadata escaped the retained desktop turn")
				}
			}
			if snap.Events[3].Client != AntiCLI || snap.Events[4].Client != AntiCLI || snap.Events[3].Turn == snap.Events[0].Turn {
				t.Fatal("CLI continuation merged into desktop turn")
			}
			if saved, err := s.Read(); err != nil || !reflect.DeepEqual(saved, snap) {
				t.Fatal("cache changed attribution")
			}
			if err := os.Remove(desktop); err != nil {
				t.Fatal(err)
			}
			restored := watchBatch(t, s, true, desktop)
			if len(restored.Events) != 5 || restored.Events[0].Client != AntiCLI || restored.Events[2].Client != AntiCLI {
				t.Fatal("removing the desktop mirror did not restore local CLI ownership")
			}
		})
	}
}

func TestAntiCLIRollingLogCannotReplaceFull(t *testing.T) {
	root := t.TempDir()
	in := Input{ID: "mock", Channel: AntiCLI, Full: agyPath(root, "mock", "transcript_full"), Transcript: agyPath(root, "mock", "transcript")}
	write(t, in.Full, agyPrompt+agyReply)
	for name, short := range map[string]string{
		"missing-input-source": strings.Replace(agyPrompt, `"source":"USER_EXPLICIT",`, "", 1),
		"missing-reply-source": strings.Replace(agyReply, `"source":"MODEL",`, "", 1),
		"old-checkpoint":       strings.Replace(agyPrompt, "2026-01-01", "2025-12-31", 1) + agyNext,
	} {
		t.Run(name, func(t *testing.T) {
			write(t, in.Transcript, short)
			r, err := (AntiAdapter{}).Parse(context.Background(), in)
			if err != nil || len(r.Events) != 3 || r.Events[0].Kind != "prompt" || r.Events[1].Kind != "reply" || r.Events[2].Kind != "usage" {
				t.Fatal("rolling transcript clobbered the complete projection")
			}
		})
	}
}

func TestAntiCLISQLite(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "conversation.db")
	full := filepath.Join(dir, "transcript_full.jsonl")
	write(t, full, agyPrompt+strings.Replace(agyReply, `,"model":"gemini","thinking":"ignore","input_tokens":7,"output_tokens":2`, "", 1))
	db, err := sql.Open("sqlite", sqliteURI(p))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sqlExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	sqlExec(`CREATE TABLE trajectory_meta(trajectory_type,source); INSERT INTO trajectory_meta VALUES(4,17);
CREATE TABLE parent_references(idx,data); CREATE TABLE trajectory_metadata_blob(id,data);
CREATE TABLE steps(idx,step_type,step_payload); CREATE TABLE gen_metadata(idx,data)`)
	stepData := func(i, source int, body []byte) []byte {
		at := block(1, varField(1, uint64(1767225600+i)), varField(2, 785000000))
		return append(block(5, at, varField(3, uint64(source))), body...)
	}
	sqlExec("INSERT INTO steps VALUES(1,14,?),(2,15,?),(3,14,?),(4,15,?)",
		stepData(0, 4, block(19, block(2, []byte("继续")))),
		stepData(1, 2, block(20, block(1, []byte("好👨‍👩‍👦")))),
		stepData(2, 3, block(19, block(2, []byte("implicit")))),
		stepData(3, 2, block(20, block(1, []byte("ignore")))))
	meta := append(block(1, block(19, []byte("gemini-test")), block(4, varField(2, 77), varField(3, 8), varField(5, 10))), block(2, []byte{2})...)
	sqlExec("INSERT INTO gen_metadata VALUES(0,?)", meta)
	in := Input{ID: "fake", Channel: Anti, Full: full, DB: p}
	parse := func() Result {
		t.Helper()
		r, err := (AntiAdapter{}).Parse(context.Background(), in)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := parse(); len(r.Events) != 3 || r.Events[0].Client != AntiCLI || r.Events[0].Model != "gemini-test" || *r.Events[2].Tokens != 95 {
		t.Fatal("explicit CLI database identity and usage should augment JSONL")
	}
	in.Full = ""
	if r := parse(); len(r.Events) != 3 || r.Events[1].Chars != 2 {
		t.Fatal("implicit database steps")
	}
	sqlExec("UPDATE trajectory_meta SET source=1")
	in.Channel = AntiCLI
	if r := parse(); r.Events[0].Client != Anti {
		t.Fatal("explicit App source not honored")
	}
	sqlExec("UPDATE trajectory_meta SET source=16")
	in.Full = full
	if r := parse(); !r.Filtered || len(r.Events) != 0 {
		t.Fatal("child projection leaked")
	}
	sqlExec("UPDATE trajectory_meta SET source=17")
	sqlExec("INSERT INTO trajectory_metadata_blob VALUES('main',?)", varField(17, 1))
	if r := parse(); !r.Filtered || len(r.Events) != 0 {
		t.Fatal("nested trajectory leaked")
	}
	if fileExists(p+"-wal") || fileExists(p+"-shm") {
		t.Fatal("modified source directory")
	}
}
