package data

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

type AntiAdapter struct{}

type antiOrigin struct {
	path, channel string
}

func antiOrigins(cfg Settings) []antiOrigin {
	if !cfg.Antigravity {
		return nil
	}
	if cfg.AntiPath == "" && cfg.AntiCLIPath == "" {
		return []antiOrigin{
			{homeRoot(".gemini/antigravity"), Anti},
			{homeRoot(".gemini/antigravity-ide"), Anti},
			{homeRoot(".gemini/antigravity-cli"), AntiCLI},
		}
	}
	// An explicit selection is a scope restriction. Never add a default
	// directory to a custom selection, even when one field is left blank.
	var roots []antiOrigin
	for _, v := range []antiOrigin{{cfg.AntiPath, Anti}, {cfg.AntiCLIPath, AntiCLI}} {
		if v.path == "" {
			continue
		}
		v.path = filepath.Clean(v.path)
		if base := filepath.Base(v.path); base == "conversations" || base == "brain" {
			v.path = filepath.Dir(v.path)
		}
		if len(roots) > 0 && pathKey(v.path) == pathKey(roots[0].path) {
			roots[0].channel = AntiUnknown
			continue
		}
		roots = append(roots, v)
	}
	return roots
}

// AntiRoots provides the same directory set to discovery and live watches.
func AntiRoots(cfg Settings) []string {
	var roots []string
	for _, v := range antiOrigins(cfg) {
		roots = append(roots, v.path)
	}
	return roots
}

func (AntiAdapter) Discover(cfg Settings) (Source, []Input) {
	s := Source{Name: Anti, Enabled: cfg.Antigravity}
	m := map[string]Input{}
	for _, root := range antiOrigins(cfg) {
		for _, sub := range []string{"brain", "conversations"} {
			base := filepath.Join(root.path, sub)
			entries, e := os.ReadDir(base)
			if e != nil {
				if !os.IsNotExist(e) {
					s.Failed++
				}
				continue
			}
			s.Found = true
			for _, entry := range entries {
				if entry.Type()&os.ModeSymlink != 0 {
					continue
				}
				id := entry.Name()
				path := filepath.Join(base, id)
				ext := filepath.Ext(id)
				if sub == "conversations" {
					if entry.IsDir() || !(ext == ".db" || ext == ".pb") {
						continue
					}
					id = strings.TrimSuffix(id, ext)
				} else if !entry.IsDir() {
					continue
				}
				// Keep independently growing App and CLI files in separate
				// cache entries, but retain a shared original conversation ID.
				key := hash(Anti+"|"+id) + "." + hash(root.channel)
				v := m[key]
				v.ID = key
				v.Client = Anti
				v.Channel = root.channel
				if v.Channel == Anti {
					v.Priority = 1 // Prefer the original over a CLI /resume copy.
				}
				if sub == "brain" {
					logs := filepath.Join(path, ".system_generated", "logs")
					full, short := filepath.Join(logs, "transcript_full.jsonl"), filepath.Join(logs, "transcript.jsonl")
					if v.Full == "" && fileExists(full) {
						v.Full = full
					}
					if v.Transcript == "" && fileExists(short) {
						v.Transcript = short
					}
					if v.Full == "" && v.Transcript == "" {
						continue
					}
				} else if ext == ".db" && v.DB == "" {
					v.DB = path
				} else if ext == ".pb" {
					v.Legacy = path
				}
				m[key] = v
			}
		}
	}
	s.Files = len(m)
	return s, inputs(m)
}

type step struct {
	index                   int
	at                      int64
	user, unknown, excluded bool
	body, model             string
	tokens                  *int64
}

func request(s string) (string, bool) {
	// Keep the user's whitespace. Remove just the wrapper's own newline pair.
	const left = "<USER_REQUEST>"
	const right = "</USER_REQUEST>"
	start := strings.Index(s, left)
	if start < 0 {
		if strings.Contains(s, "<ADDITIONAL_METADATA>") {
			return "", false
		}
		return s, true
	}
	s = s[start+len(left):]
	end := strings.LastIndex(s, right)
	if end < 0 {
		return "", false
	}
	s = s[:end]
	if strings.HasPrefix(s, "\r\n") {
		s = s[2:]
	} else {
		s = strings.TrimPrefix(s, "\n")
	}
	if strings.HasSuffix(s, "\r\n") {
		s = s[:len(s)-2]
	} else {
		s = strings.TrimSuffix(s, "\n")
	}
	return s, true
}
func readTranscript(ctx context.Context, path string) (map[int]step, int, error) {
	items := map[int]step{}
	bad := 0
	missing, lerr := lines(ctx, path, func(line []byte) bool {
		t := gjson.GetBytes(line, "type").Str
		return t == "" || t == "USER_INPUT" || t == "PLANNER_RESPONSE"
	}, func(n int, r gjson.Result) error {
		idx := r.Get("step_index")
		index, err := strconv.ParseUint(idx.Raw, 10, 31)
		if idx.Type != gjson.Number || err != nil {
			bad++
			return nil
		}
		s := step{index: int(index), at: timestamp(r.Get("created_at").Str)}
		if r.Get("type").Str == "USER_INPUT" {
			// A missing/corrupt prompt must not attach the next reply to
			// the previous user. A valid SQLite copy may replace this marker.
			items[s.index] = step{index: s.index, at: s.at, excluded: true, unknown: true}
		}
		source := r.Get("source").Str
		content := r.Get("content")
		if content.Exists() && content.Type != gjson.String && content.Type != gjson.Null {
			bad++
			return nil
		}
		if strings.Contains(r.Get("truncated_fields").Raw, "content") {
			bad++
			return nil
		}
		switch r.Get("type").Str {
		case "USER_INPUT":
			if source != "USER_EXPLICIT" && source != "USER" {
				items[s.index] = step{index: s.index, at: s.at, excluded: true}
				return nil
			}
			text, ok := request(content.Str)
			if !ok {
				bad++
				return nil
			}
			s.user = true
			s.body = text
		case "PLANNER_RESPONSE":
			if source != "MODEL" {
				items[s.index] = step{index: s.index, at: s.at, excluded: true}
				return nil
			}
			s.model = safeModel(r.Get("model").Str)
			s.body = content.Str
			if r.Get("input_tokens").Exists() && r.Get("output_tokens").Exists() {
				var total int64
				s.tokens = &total
				for _, field := range []string{"input_tokens", "output_tokens", "cache_read_tokens", "cache_write_tokens"} {
					v := r.Get(field)
					if !v.Exists() {
						continue
					}
					n, err := strconv.ParseUint(v.Raw, 10, 36)
					if v.Type != gjson.Number || err != nil {
						s.tokens = nil
						break
					}
					total += int64(n)
				}
			}
		default:
			return nil
		}
		if !validTime(s.at) {
			bad++
			return nil
		}
		items[s.index] = s
		return nil
	})
	return items, bad + missing, lerr
}

// Union the available steps by index. Some agy releases omit the model
// and usage in JSONL even though gen_metadata describes those same steps.
func supplementAnti(items, extra map[int]step, fromDB bool) bool {
	if !fromDB {
		// The rolling transcript may still describe a previous checkpoint.
		// A reused step number with a different time invalidates the join.
		for i, row := range extra {
			if current, ok := items[i]; ok && current.at > 0 && row.at > 0 && !antiSameTime(current.at, row.at) {
				return true
			}
		}
	}
	added := false
	for i, row := range extra {
		current, ok := items[i]
		switch {
		case !ok || current.excluded && current.unknown && !row.excluded:
			items[i] = row
			added = true
		case fromDB && !current.excluded && row.excluded && !row.unknown:
			// Only a verified DB exclusion can override a complete step.
			// Older rolling logs can omit the source on valid messages.
			items[i] = row
			added = true
		case !current.excluded && !row.excluded && !current.user && !row.user && antiSameTime(current.at, row.at):
			if current.model == "" {
				current.model = row.model
			}
			if current.tokens == nil {
				current.tokens = row.tokens
			}
			items[i] = current
		}
	}
	return added
}

func antiSameTime(a, b int64) bool {
	// The transcript can truncate the protobuf timestamp to whole seconds.
	// Never join two different subsecond times on that basis alone.
	return a == b || a/1000 == b/1000 && (a%1000 == 0 || b%1000 == 0)
}

func antiFacts(items map[int]step, in Input, out *Result) {
	order := make([]int, 0, len(items))
	for k := range items {
		order = append(order, k)
	}
	sort.Ints(order)
	thread, _, _ := strings.Cut(in.ID, ".")
	if in.Channel == "" || in.Channel == AntiUnknown {
		in.Channel = AntiUnknown
		out.Limited = true
	}
	var turnID string
	var pair string
	var first = -1
	for pos, i := range order {
		it := items[i]
		if it.excluded {
			// Subsequent model steps in an implicit task must not be
			// attributed to an earlier human request.
			first = -1
			continue
		}
		idx := thread + ":" + strconv.Itoa(i)
		if it.user {
			if in.Channel != AntiUnknown {
				pair = antiPairKey(it, items, order[pos+1:])
			}
			turnID = hash(idx)
			f := message(it.at, "prompt", it.body, idx+":user", "")
			f.Thread = thread
			f.Client = in.Channel
			f.Turn = turnID
			first = len(out.Events)
			out.Events = append(out.Events, it.identify(f, pair))
			continue
		}
		if first < 0 {
			continue
		}
		if out.Events[first].Model == "" {
			out.Events[first].Model = it.model
		}
		if it.unknown {
			out.Limited = true
		}
		if strings.TrimSpace(it.body) != "" {
			f := message(it.at, "reply", it.body, idx+":ai", "")
			f.Thread = thread
			f.Client = in.Channel
			f.Turn = turnID
			f.Model = it.model
			out.Events = append(out.Events, it.identify(f, pair))
		}
		if it.tokens != nil {
			f := Fact{Kind: "usage", At: it.at, Tokens: it.tokens, Thread: thread, Client: in.Channel, Turn: turnID, ID: hash(idx + ":usage"), Model: it.model}
			out.Events = append(out.Events, it.identify(f, pair))
		}
	}
	for _, e := range out.Events {
		if e.Model == "" {
			out.Limited = true
			break
		}
	}
	sortFacts(out.Events)
}
func (AntiAdapter) Parse(ctx context.Context, in Input) (Result, error) {
	var out Result
	var items map[int]step
	var e error
	if in.Full != "" {
		items, out.Lost, e = readTranscript(ctx, in.Full)
	}
	// Ownership checks and missing usage can require the DB even when the
	// transcript exists. Merge matching projections instead of adding totals.
	if in.DB != "" {
		check := items
		if e != nil {
			check = nil
		}
		rows, lost, err := readSteps(ctx, in.DB, check, &out, &in.Channel)
		if err == errSkip {
			return Result{Filtered: true}, nil
		}
		if err != nil {
			out.Limited = true
		} else if len(rows) > 0 {
			if len(items) == 0 || e != nil {
				items = rows
				out.Lost = lost
			} else {
				if supplementAnti(items, rows, true) || lost > 0 {
					out.Limited = true
				}
			}
			e = nil
		}
		if st, statErr := os.Stat(in.DB + "-wal"); statErr == nil && st.Size() > 32 {
			out.Limited = true
		}
	}
	if (e != nil || len(items) == 0) && in.Transcript != "" {
		items, out.Lost, e = readTranscript(ctx, in.Transcript)
		out.Limited = true
	} else if in.Channel == AntiCLI && in.Transcript != "" && in.Transcript != in.Full {
		// agy rewrites both projections at checkpoints. The shorter-named
		// log can retain intact earlier steps missing from the full log.
		other, lost, err := readTranscript(ctx, in.Transcript)
		if err == nil && (supplementAnti(items, other, false) || lost > 0) {
			out.Limited = true
		}
	}
	if len(items) == 0 && in.Legacy != "" {
		out.Encrypted = true
		return out, nil
	}
	if e != nil {
		return Result{}, e
	}
	if len(items) == 0 {
		return Result{}, errors.New("no recognized conversation steps")
	}
	antiFacts(items, in, &out)
	if len(out.Events) == 0 {
		out.Filtered = true
	}
	return out, nil
}
