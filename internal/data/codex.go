package data

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

type CodexAdapter struct{}

// CodexRoots is shared by discovery and file watching. It includes configured
// locations even before a client creates its first sessions directory.
func CodexRoots(cfg Settings) []string {
	if !cfg.Codex {
		return nil
	}
	roots := []string{homeRoot(".codex")}
	if v := os.Getenv("CODEX_HOME"); v != "" {
		roots = strings.Split(v, ",")
	}
	if cfg.CodexPath != "" {
		roots = []string{cfg.CodexPath}
	}
	selected := make([]string, 0, len(roots))
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root != "" {
			selected = append(selected, root)
		}
	}
	return selected
}

func (CodexAdapter) Discover(cfg Settings) (Source, []Input) {
	s := Source{Name: Codex, Enabled: cfg.Codex}
	chosen := map[string]Input{}
	for _, root := range CodexRoots(cfg) {
		for j, folder := range []string{"archived_sessions", "sessions"} {
			base := filepath.Join(root, folder)
			if filepath.Base(root) == folder {
				base = root
			}
			if !isDir(base) {
				continue
			}
			s.Found = true
			_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					s.Failed++
					return nil
				}
				if d.IsDir() || !d.Type().IsRegular() {
					return nil
				}
				lower := strings.ToLower(d.Name())
				if !strings.HasSuffix(lower, ".jsonl") && !strings.HasSuffix(lower, ".jsonl.zst") {
					return nil
				}
				score := j * 2
				if !strings.HasSuffix(lower, ".zst") {
					score++
				}
				// Same rollout on disk as plain and zstd, or moved to the archive.
				name := strings.TrimSuffix(lower, ".zst")
				cacheID := hash(Codex + "|" + root + "|" + name)
				if old, ok := chosen[cacheID]; !ok || score > old.Priority {
					chosen[cacheID] = Input{ID: cacheID, Client: Codex, File: path, Priority: score}
				}
				return nil
			})
		}
	}
	s.Files = len(chosen)
	return s, inputs(chosen)
}

type turn struct {
	id, model, firstModel  string
	skip, explicit, resume bool
	legacyUncertain        bool
	prompts, replies       [3][]Fact
	usage, legacy          []Fact
}

// Historical UUIDs are retained across rollouts that replay an existing
// branch. Older short identifiers are unique only within a session.
func (t *turn) eventScope(session string) string {
	if len(t.id) == 36 && t.id[8] == '-' && t.id[13] == '-' && t.id[18] == '-' && t.id[23] == '-' {
		return t.id
	}
	return session + "/" + t.id
}

func (t *turn) add(f Fact, tier int) {
	if f.Kind == "prompt" {
		t.prompts[tier] = append(t.prompts[tier], f)
	} else {
		t.replies[tier] = append(t.replies[tier], f)
	}
}
func best(rows [3][]Fact) []Fact {
	for _, group := range rows {
		if len(group) > 0 {
			return group
		}
	}
	return nil
}
func (t *turn) emit(res *Result, session, previous, channel string) {
	if t.skip {
		return
	}
	prompts := best(t.prompts)
	if t.resume {
		// No extra human prompt was sent for this retry. Preserve the
		// original submission and this retry's own response model/time.
		prompts = nil
	}
	if len(prompts) == 0 && (!t.resume || previous == "") {
		// Some interrupted desktop threads retain a visible final answer
		// with no user event. Don't invent a prompt or a response latency.
		if previous == "" || len(t.replies[0]) == 0 {
			return
		}
		res.Limited = true
	}
	if !t.resume && len(t.prompts[0]) == 0 {
		res.Limited = true
	}
	replies := best(t.replies)
	if len(replies) > 0 && len(t.replies[0]) == 0 {
		res.Limited = true
	}
	u := t.usage
	if len(u) == 0 {
		u = t.legacy
		if t.legacyUncertain {
			res.Limited = true
		}
	}
	model := t.firstModel
	if model == "" {
		model = t.model
	}
	if model == "" {
		res.Limited = true
	}
	tid := hash(t.id)
	if t.resume {
		tid = hash(previous)
	}
	for _, list := range [][]Fact{prompts, replies, u} {
		for _, f := range list {
			if !validTime(f.At) {
				res.Lost++
				continue
			}
			if f.Model == "" {
				f.Model = model
			}
			f.Client = channel
			f.Thread = session
			f.Turn = tid
			res.Events = append(res.Events, f)
		}
	}
}
func field(x gjson.Result, paths ...string) string {
	for _, p := range paths {
		if v := x.Get(p); v.Type == gjson.String && v.Str != "" {
			return v.Str
		}
	}
	return ""
}
func typed(x gjson.Result) (string, bool) {
	if x.Type == gjson.String {
		return x.Str, false
	}
	var text strings.Builder
	media := false
	if x.IsArray() {
		x.ForEach(func(_, v gjson.Result) bool {
			switch strings.ToLower(v.Get("type").Str) {
			case "input_text", "output_text", "text":
				text.WriteString(v.Get("text").Str)
			case "image", "input_image", "local_image":
				media = true
			}
			return true
		})
	}
	return text.String(), media
}
func injected(s string) bool {
	s = strings.TrimSpace(s)
	for _, prefix := range []string{
		"<environment_context>", "<permissions instructions>", "<collaboration_mode>", "<turn_aborted>", "<subagent_notification>", "<agent_message>", "<system-reminder>", "<user_instructions>", "<task-notification>", "<local-command-", "# AGENTS.md instructions", "<skills_instructions>", "<developer_instructions>", "<app-context>", "<proposed_plan>", "<context_compaction>", "<agents_", "<system_message>", "[automated]", "[Subagent Context]", "<automation_context>", "<current_time_reminder>", "<command_sessions>", "<image name=",
	} {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}
func roleText(a gjson.Result) (string, string, bool) {
	switch strings.ToLower(a.Get("type").Str) {
	case "usermessage", "user_message":
		body, media := typed(a.Get("content"))
		if body == "" {
			body = field(a, "message", "text")
		}
		return "prompt", body, media
	case "agentmessage", "agent_message":
		body, _ := typed(a.Get("content"))
		if body == "" {
			body = field(a, "message", "text")
		}
		return "reply", body, false
	}
	return "", "", false
}
func tokenTotal(x gjson.Result) (int64, bool) {
	if t := x.Get("total_tokens"); t.Type == gjson.Number && t.Int() >= 0 {
		return t.Int(), true
	}
	i, o := x.Get("input_tokens"), x.Get("output_tokens")
	if i.Type == gjson.Number && o.Type == gjson.Number && i.Int() >= 0 && o.Int() >= 0 {
		return i.Int() + o.Int(), true
	}
	return 0, false
}

func acceptCodex(line []byte) bool {
	tag := gjson.GetBytes(line, "type").Str
	switch tag {
	case "event_msg":
		switch gjson.GetBytes(line, "payload.type").Str {
		case "item_completed":
			t := gjson.GetBytes(line, "payload.item.type").Str
			return t == "" || strings.EqualFold(t, "UserMessage") || strings.EqualFold(t, "AgentMessage")
		case "task_started", "turn_started", "task_complete", "turn_completed", "turn_aborted", "user_message", "agent_message", "thread_settings_applied", "token_count", "":
			return true
		}
		return false
	case "response_item":
		t := gjson.GetBytes(line, "payload.type").Str
		if t != "message" && t != "" {
			return false
		}
		r := gjson.GetBytes(line, "payload.role").Str
		return r == "user" || r == "assistant" || r == ""
	case "session_meta", "turn_context", "token_usage_record", "":
		return true
	}
	return false
}

// codexDecoder contains counters, ID keys and message summaries only. The
// same decoder serves cold scans and verified append-only live reads. String
// fields are detached from JSON buffers before retaining them.
type codexDecoder struct {
	sourceID                                    string
	turns                                       map[string]*turn
	order                                       []*turn
	current                                     *turn
	session, configModel, channel               string
	previousTotal                               int64
	hasTotal, started, closed, hasMeta, limited bool
	turnIndex, lost                             int
	seen                                        map[string]bool
}

func newCodexDecoder(id string) *codexDecoder {
	return &codexDecoder{sourceID: id, turns: map[string]*turn{}, seen: map[string]bool{}}
}
func (CodexAdapter) Parse(ctx context.Context, in Input) (Result, error) {
	d := newCodexDecoder(in.ID)
	lost, err := lines(ctx, in.File, acceptCodex, d.visit)
	return d.finish(lost, err)
}

func (d *codexDecoder) getTurn(id string) *turn {
	if id == "" && d.current != nil {
		return d.current
	}
	if id == "" {
		d.turnIndex++
		id = d.session + ":" + strconv.Itoa(d.turnIndex)
	}
	if d.turns[id] == nil {
		id = strings.Clone(id)
		d.turns[id] = &turn{id: id, model: d.configModel}
		d.order = append(d.order, d.turns[id])
	}
	return d.turns[id]
}
func (d *codexDecoder) visit(n int, r gjson.Result) error {
	tag, p := r.Get("type").Str, r.Get("payload")
	kind := p.Get("type").Str
	at := timestamp(r.Get("timestamp").Str)
	if tag == "session_meta" {
		if d.hasMeta {
			return nil
		}
		d.hasMeta = true
		d.session = strings.Clone(field(p, "id", "session_id"))
		if d.session == "" {
			d.session = d.sourceID
			d.limited = true
		}
		source := p.Get("source")
		threadSource := p.Get("thread_source")
		origin := strings.ToLower(p.Get("originator").Str)
		if source.IsObject() || p.Get("agent_path").Str != "" || p.Get("agent_role").Str != "" || p.Get("agent_nickname").Str != "" || threadSource.IsObject() {
			return errSkip
		}
		switch strings.ToLower(threadSource.Str) {
		case "", "user", "interactive":
		default:
			return errSkip
		}
		switch strings.ToLower(source.Str) {
		case "cli":
			d.channel = CodexCLI
		case "desktop", "codex_desktop":
			d.channel = Codex
		case "vscode", "appserver", "app_server", "", "unknown":
			// The desktop app shares "vscode" with IDE integrations.
			// Never use cli_version or the storage path as a CLI signal.
			switch {
			case origin == "codex-tui":
				// The Windows CLI can write "vscode" as its session source.
				d.channel = CodexCLI
			case strings.Contains(origin, "desktop"):
				d.channel = Codex
			case (source.Str == "" || source.Str == "unknown") && origin == "codex_cli_rs":
				d.channel, d.limited = CodexCLI, true
			case (source.Str == "" || source.Str == "unknown") && origin != "" && !strings.Contains(origin, "vscode"):
				return errSkip
			default:
				d.channel, d.limited = CodexUnknown, true
			}
		default:
			return errSkip
		}
		d.configModel = safeModel(field(p, "model"))
		return nil
	}
	if !d.hasMeta {
		return nil
	}
	id := p.Get("turn_id").Str
	// Replayed context belongs to another rollout. Keep neither its prompts
	// nor its usage in the derived one.
	if owner := p.Get("thread_id").Str; owner != "" && owner != d.session {
		return nil
	}
	if tag == "event_msg" {
		switch kind {
		case "thread_settings_applied":
			d.configModel = safeModel(p.Get("thread_settings.model").Str)
			return nil
		case "task_started", "turn_started":
			if id == "" {
				d.current = nil
			}
			d.current = d.getTurn(id)
			d.started = true
			d.closed = false
			trigger := p.Get("turn_attribution.turn_trigger").Str
			switch trigger {
			case "composer", "queue", "edit_user_message", "artifact_comment", "send_user_message_async_question", "user":
				d.current.explicit = true
			case "resume_interrupted_task", "capacity_retry_manual", "capacity_retry_automatic":
				d.current.resume = true
			case "", "unknown":
			default:
				d.current.skip = true
			}
			return nil
		case "task_complete", "turn_completed", "turn_aborted":
			d.closed = true
			return nil
		}
	}
	if tag == "turn_context" {
		d.current = d.getTurn(id)
		if m := safeModel(p.Get("model").Str); m != "" {
			d.current.model = m
		}
		d.closed = false
		return nil
	}
	if tag == "event_msg" && kind == "user_message" && !d.started && id == "" && d.current != nil && (d.closed || len(d.current.prompts[1]) > 0) {
		d.current = nil
	}
	if tag == "response_item" && kind == "message" && p.Get("role").Str == "user" && !d.started && d.current != nil && len(d.current.replies[2]) > 0 {
		d.current = nil
	}
	t := d.getTurn(id)
	if d.current == nil {
		d.current = t
	}
	if tag == "token_usage_record" {
		v, ok := tokenTotal(p.Get("usage"))
		if !ok {
			return nil
		}
		tokenID := p.Get("response_id").Str
		if tokenID == "" {
			tokenID = strconv.Itoa(n)
		}
		eid := hash("codex-usage:" + t.eventScope(d.session) + ":" + tokenID)
		if d.seen[eid] {
			return nil
		}
		d.seen[eid] = true
		model := safeModel(p.Get("model").Str)
		if t.firstModel == "" && model != "" {
			t.firstModel = model
		}
		t.usage = append(t.usage, Fact{Kind: "usage", Tokens: &v, At: at, ID: eid, Model: model})
		return nil
	}
	if tag == "event_msg" && kind == "token_count" {
		v, ok := tokenTotal(p.Get("info.total_token_usage"))
		last, lk := tokenTotal(p.Get("info.last_token_usage"))
		if ok {
			if d.hasTotal && v == d.previousTotal {
				return nil
			}
			switch {
			case !d.hasTotal && lk:
				// The first complete counter may include inherited context.
				// Only its explicitly reported last response is attributable.
				if last != v {
					t.legacyUncertain = true
				}
			case !d.hasTotal || v > d.previousTotal:
				last = v - d.previousTotal
				lk = true
			default:
				// Counter reset. A new baseline alone is not an increment.
				t.legacyUncertain = true
			}
			d.previousTotal = v
			d.hasTotal = true
		}
		if lk {
			t.legacy = append(t.legacy, Fact{Kind: "usage", At: at, Tokens: &last, ID: hash("legacy:" + t.eventScope(d.session) + ":" + strconv.Itoa(n))})
		}
		return nil
	}
	if t.skip {
		return nil
	}
	var role, text, phase, itemID string
	var media bool
	tier := 0
	if tag == "event_msg" && kind == "item_completed" {
		item := p.Get("item")
		role, text, media = roleText(item)
		itemID = field(item, "id", "client_id")
		phase = field(item, "phase")
		if tm := p.Get("completed_at_ms").Int(); validTime(tm) {
			at = tm
		}
		if role == "prompt" {
			if tm := p.Get("started_at_ms").Int(); validTime(tm) {
				at = tm
			}
		}
	} else if tag == "event_msg" && (kind == "user_message" || kind == "agent_message") {
		role, text, media = roleText(p)
		tier = 1
		phase = field(p, "phase")
		itemID = field(p, "id")
	} else if tag == "response_item" && kind == "message" {
		role = map[string]string{"user": "prompt", "assistant": "reply"}[p.Get("role").Str]
		if role == "" {
			return nil
		}
		if d.started && d.closed {
			return nil
		}
		if p.Get("recipient").Str != "" && p.Get("recipient").Str != "all" {
			return nil
		}
		phase = field(p, "phase")
		if phase == "analysis" || phase == "reasoning" {
			return nil
		}
		tier = 2
		itemID = field(p, "id")
		text, media = typed(p.Get("content"))
	} else {
		return nil
	}
	if role == "" || (!media && strings.TrimSpace(text) == "") {
		return nil
	}
	if role == "prompt" && injected(text) && !(tier == 0 && t.explicit) {
		return nil
	}
	if tier == 2 && role == "prompt" && strings.Contains(text, "<environment_context>") {
		return nil
	}
	if role == "reply" && phase != "" && phase != "commentary" && phase != "final_answer" && phase != "final" {
		return nil
	}
	if itemID == "" {
		itemID = strconv.Itoa(n)
	}
	eid := "codex:" + role + ":" + t.eventScope(d.session) + ":" + itemID + ":" + strconv.Itoa(tier)
	key := hash(eid)
	if d.seen[key] {
		return nil
	}
	d.seen[key] = true
	if role == "prompt" {
		phase = ""
	}
	t.add(message(at, role, text, eid, phase), tier)
	return nil
}

// Re-emit the active file's facts after each batch so a higher-priority
// desktop message can replace its earlier mirror, including across writes.
func (d *codexDecoder) finish(lost int, err error) (Result, error) {
	if err == errSkip {
		return Result{Filtered: true}, nil
	}
	if err != nil {
		return Result{}, err
	}
	d.lost += lost
	if !d.hasMeta {
		return Result{}, errors.New("no Codex session header")
	}
	out := Result{Lost: d.lost, Limited: d.limited}
	previous := ""
	sessionKey := hash("codex:" + d.session)
	for _, t := range d.order {
		t.emit(&out, sessionKey, previous, d.channel)
		if t.skip {
			previous = ""
		} else if !t.resume && len(best(t.prompts)) > 0 {
			previous = t.id
		}
	}
	if len(out.Events) == 0 {
		out.Filtered = true
	}
	sortFacts(out.Events)
	return out, nil
}
