package data

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

// The desktop Code tab and CLI write into the same transcript tree. Discover
// the tree once, and identify the surface on each human turn, not by filename.
type ClaudeAdapter struct{}

func (ClaudeAdapter) Name() string { return Claude }

// ClaudeRoots returns projects directories, including those not yet created.
func ClaudeRoots(cfg Settings) []string {
	if !cfg.Claude {
		return nil
	}
	root := strings.TrimSpace(cfg.ClaudePath)
	if root == "" {
		root = strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR"))
	}
	if root == "" {
		return []string{homeRoot(".claude/projects"), homeRoot(".config/claude/projects")}
	}
	root = filepath.Clean(root)
	if !strings.EqualFold(filepath.Base(root), "projects") {
		root = filepath.Join(root, "projects")
	}
	return []string{root}
}

func (ClaudeAdapter) Discover(cfg Settings) (Source, []Input) {
	src := Source{Name: Claude, Enabled: cfg.Claude}
	files := map[string]Input{}
	for _, root := range ClaudeRoots(cfg) {
		dirs, err := os.ReadDir(root)
		if err != nil {
			if !os.IsNotExist(err) {
				src.Failed++
			}
			continue
		}
		src.Found = true
		// Only projects/<project>/<session>.jsonl is a primary transcript.
		// Do not descend into tool-results, subagents, or directory symlinks.
		for _, dir := range dirs {
			if !dir.IsDir() {
				continue
			}
			base := filepath.Join(root, dir.Name())
			entries, err := os.ReadDir(base)
			if err != nil {
				src.Failed++
				continue
			}
			for _, entry := range entries {
				name := strings.ToLower(entry.Name())
				if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".jsonl") || strings.HasPrefix(name, "agent-") {
					continue
				}
				path := filepath.Join(base, entry.Name())
				id := hash("claude:file:" + pathKey(path))
				files[id] = Input{ID: id, Client: Claude, File: path}
			}
		}
	}
	src.Files = len(files)
	return src, inputs(files)
}

func (ClaudeAdapter) Parse(ctx context.Context, in Input) (Result, error) {
	d := newClaudeDecoder(in.ID)
	lost, err := lines(ctx, in.File, acceptClaude, d.visit)
	return d.finish(lost, err)
}

func acceptClaude(line []byte) bool {
	switch gjson.GetBytes(line, "type").Str {
	case "user", "assistant", "":
		return true
	}
	return false
}

func claudeClient(row gjson.Result) string {
	if row.Get("remoteSourced").Bool() {
		return ""
	}
	switch row.Get("entrypoint").Str {
	case "claude-desktop", "claude-desktop-3p":
		return Claude
	case "cli":
		return ClaudeCLI
	case "":
		return ClaudeUnknown
	}
	// SDK, -p, editor extensions, Cowork, and other non-target surfaces.
	return ""
}

func claudeInjected(s string) bool {
	s = strings.TrimSpace(s)
	for _, prefix := range []string{
		"<local-command-", "<command-name>", "<command-message>", "<command-args>",
		"<bash-input>", "<bash-stdout>", "<bash-stderr>",
		"<system-reminder>", "<teammate-message", "<task-notification>", "<fork-boilerplate>",
		"[Request interrupted by user", "This session is being continued from a previous conversation that ran out of context.",
	} {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

// Only top-level text is visible. In particular, do not recurse into tool
// results, thinking, images, or documents. Attachments carry no text credit.
func claudeText(content gjson.Result, user bool) (body string, media, tool bool) {
	if content.Type == gjson.String {
		if !user || !claudeInjected(content.Str) {
			body = content.Str
		}
		return
	}
	if !content.IsArray() {
		return
	}
	var b strings.Builder
	content.ForEach(func(_, block gjson.Result) bool {
		switch block.Get("type").Str {
		case "text":
			s := block.Get("text").Str
			if !user || !claudeInjected(s) {
				b.WriteString(s)
			}
		case "image", "document":
			media = true
		case "tool_result":
			if user {
				tool = true
				return false
			}
		}
		return true
	})
	return b.String(), media, tool
}

// Anthropic reports new, cache-written and cache-read input separately.
// cache_creation's per-TTL breakdown is already included in its parent counter.
func claudeTokens(u gjson.Result) (int64, bool) {
	var sum int64
	for i, k := range []string{"input_tokens", "output_tokens", "cache_creation_input_tokens", "cache_read_input_tokens"} {
		v := u.Get(k)
		if i >= 2 && (!v.Exists() || v.Type == gjson.Null) {
			continue
		}
		if v.Type != gjson.Number {
			return 0, false
		}
		n, err := strconv.ParseInt(v.Raw, 10, 64)
		if err != nil || n < 0 || n > (1<<53-1)-sum {
			return 0, false
		}
		sum += n
	}
	return sum, true
}

type claudeTurn struct {
	prompt Fact
	facts  []Fact
	slots  map[string]int
}

// Append checkpoints contain only counters, hashes, and safe model labels.
type claudeDecoder struct {
	sourceID   string
	turns      map[string]*claudeTurn
	order      []*claudeTurn
	current    *claudeTurn
	lost, rows int
	limited    bool
}

func newClaudeDecoder(sourceID string) *claudeDecoder {
	return &claudeDecoder{sourceID: sourceID, turns: map[string]*claudeTurn{}}
}

func (d *claudeDecoder) retainable() bool {
	return len(d.order) <= maxRetainedTurns && d.rows <= maxRetainedFacts
}

func (d *claudeDecoder) visit(n int, row gjson.Result) error {
	role := row.Get("type").Str
	user := role == "user"
	if !user && role != "assistant" {
		return nil
	}
	if row.Get("isSidechain").Bool() || row.Get("agentId").Str != "" {
		return nil
	}
	client := claudeClient(row)
	if client == "" {
		if user {
			d.current = nil
		}
		return nil
	}
	if user {
		if row.Get("toolUseResult").Exists() || row.Get("sourceToolAssistantUUID").Str != "" {
			return nil
		}
		// Don't attach a background job's answer to the preceding human turn.
		origin, trigger := row.Get("origin.kind").Str, row.Get("turnOrigin").Str
		source := row.Get("promptSource").Str
		legacyJob := source == "sdk" && row.Get("isMeta").Bool() && row.Get("queueSkipAttachments").Bool()
		if (origin != "" && origin != "human") || (trigger != "" && trigger != "human") || source == "system" || legacyJob {
			d.current = nil
			return nil
		}
	} else if d.current == nil || row.Get("isApiErrorMessage").Bool() {
		return nil
	}
	if row.Get("isMeta").Bool() || row.Get("isCompactSummary").Bool() || row.Get("isVirtual").Bool() ||
		row.Get("isVisibleInTranscriptOnly").Bool() || row.Get("renderedRole").Str == "system" {
		return nil
	}
	m := row.Get("message")
	if r := m.Get("role").Str; r != "" && r != role {
		return nil
	}
	if m.Get("model").Str == "<synthetic>" {
		return nil
	}
	body, media, tool := claudeText(m.Get("content"), user)
	if tool {
		return nil
	}
	if user && !media && strings.TrimSpace(body) == "" {
		// Keep compaction metadata above transparent, but don't let a command
		// or an unlabelled task notification start an attributed answer.
		d.current = nil
		return nil
	}
	at := timestamp(row.Get("timestamp").Str)
	if at == 0 {
		d.lost++
		if user {
			d.current = nil
		}
		return nil
	}
	// Branches copy UUIDs, sometimes with an explicit original identity.
	// A UUID deliberately has no channel or session prefix in the dedup key.
	uuid := field(row, "forkedFrom.messageUuid", "uuid")
	if uuid == "" {
		uuid = d.sourceID + ":" + strconv.Itoa(n)
		d.limited = true
	}
	if user {
		turn := hash("claude:turn:" + uuid)
		if old := d.turns[turn]; old != nil {
			d.current = old
			return nil
		}
		session := field(row, "forkedFrom.sessionId", "sessionId")
		if session == "" {
			session = d.sourceID
			d.limited = true
		}
		p := message(at, "prompt", body, "claude:prompt:"+uuid, "")
		p.Client, p.Thread, p.Turn = client, hash("claude:thread:"+session), turn
		d.current = &claudeTurn{prompt: p, slots: map[string]int{}}
		d.turns[turn] = d.current
		d.order = append(d.order, d.current)
		return nil
	}
	t := d.current
	if t.prompt.Client == ClaudeUnknown {
		t.prompt.Client = client
	}
	model := safeModel(m.Get("model").Str)
	if t.prompt.Model == "" {
		t.prompt.Model = model
	}
	requestID, messageID := row.Get("requestId").Str, m.Get("id").Str
	key := requestID + "|" + messageID
	if requestID == "" && messageID == "" {
		key = uuid
	}
	request := hash("claude:request:" + t.prompt.Turn + ":" + key)
	if strings.TrimSpace(body) != "" {
		event := "claude:reply:" + uuid
		if block := row.Get("apiBlockIndex"); block.Type == gjson.Number {
			event = "claude:block:" + request + ":" + block.Raw
		}
		f := message(at, "reply", body, event, "")
		f.Model = model
		d.upsert(f)
	}
	if usage := m.Get("usage"); usage.Exists() && usage.Type != gjson.Null {
		if total, ok := claudeTokens(usage); ok {
			d.upsert(Fact{At: at, Kind: "usage", Model: model, Tokens: &total, ID: request})
		} else {
			d.limited = true
		}
	}
	return nil
}

// One response can generate multiple stream blocks and usage snapshots.
// Retain all distinct visible blocks, and the largest usage once per request.
func (d *claudeDecoder) upsert(f Fact) {
	t := d.current
	if i, ok := t.slots[f.ID]; ok {
		prev := t.facts[i]
		if f.Kind == "usage" && *f.Tokens > *prev.Tokens || f.Kind == "reply" && f.Chars > prev.Chars {
			t.facts[i] = f
		}
		return
	}
	t.slots[f.ID] = len(t.facts)
	t.facts = append(t.facts, f)
	d.rows++
}

func (d *claudeDecoder) finish(lost int, err error) (Result, error) {
	if err != nil {
		return Result{}, err
	}
	d.lost += lost
	out := Result{Lost: d.lost, Limited: d.limited, Filtered: len(d.order) == 0}
	for _, t := range d.order {
		p := t.prompt
		if p.Client == ClaudeUnknown || p.Model == "" {
			out.Limited = true
		}
		out.Events = append(out.Events, p)
		for _, f := range t.facts {
			f.Client, f.Thread, f.Turn = p.Client, p.Thread, p.Turn
			if f.Model == "" {
				f.Model = p.Model
			}
			out.Events = append(out.Events, f)
		}
	}
	sortFacts(out.Events)
	return out, nil
}
