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

// AntiRoots returns directories containing both brain and conversations.
func AntiRoots(cfg Settings) []string {
	if !cfg.Antigravity {
		return nil
	}
	roots := []string{homeRoot(".gemini/antigravity"), homeRoot(".gemini/antigravity-ide")}
	if cfg.AntiPath != "" {
		roots = []string{cfg.AntiPath}
	}
	for i, root := range roots {
		if base := filepath.Base(root); base == "conversations" || base == "brain" {
			roots[i] = filepath.Dir(root)
		}
	}
	return roots
}

func (AntiAdapter) Discover(cfg Settings) (Source, []Input) {
	s := Source{Name: Anti, Enabled: cfg.Antigravity}
	m := map[string]Input{}
	for _, root := range AntiRoots(cfg) {
		for _, sub := range []string{"brain", "conversations"} {
			base := filepath.Join(root, sub)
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
				key := hash(Anti + "|" + id)
				v := m[key]
				v.ID = key
				v.Client = Anti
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
		if idx.Type != gjson.Number || idx.Int() < 0 {
			bad++
			return nil
		}
		s := step{index: int(idx.Int()), at: timestamp(r.Get("created_at").Str)}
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
				items[s.index] = step{index: s.index, excluded: true}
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
				items[s.index] = step{index: s.index, excluded: true}
				return nil
			}
			s.model = safeModel(r.Get("model").Str)
			s.body = content.Str
			input, output := r.Get("input_tokens"), r.Get("output_tokens")
			if input.Type == gjson.Number && output.Type == gjson.Number {
				token := input.Int() + output.Int() + r.Get("cache_read_tokens").Int() + r.Get("cache_write_tokens").Int()
				if token >= 0 && token < 1<<42 {
					s.tokens = &token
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
func antiFacts(items map[int]step, in Input, out *Result) {
	order := make([]int, 0, len(items))
	for k := range items {
		order = append(order, k)
	}
	sort.Ints(order)
	var turnID string
	var first = -1
	for _, i := range order {
		it := items[i]
		if it.excluded {
			// Subsequent model steps in an implicit task must not be
			// attributed to an earlier human request.
			first = -1
			continue
		}
		idx := in.ID + ":" + strconv.Itoa(i)
		if it.user {
			turnID = hash(idx)
			f := message(it.at, "prompt", it.body, idx+":user", "")
			f.Thread = in.ID
			f.Client = Anti
			f.Turn = turnID
			first = len(out.Events)
			out.Events = append(out.Events, f)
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
			f.Thread = in.ID
			f.Client = Anti
			f.Turn = turnID
			f.Model = it.model
			out.Events = append(out.Events, f)
		}
		if it.tokens != nil {
			out.Events = append(out.Events, Fact{Kind: "usage", At: it.at, Tokens: it.tokens, Thread: in.ID, Client: Anti, Turn: turnID, ID: hash(idx + ":usage"), Model: it.model})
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
	// A valid full transcript already carries usage, user text and step IDs.
	// Do not also add the matching database and truncated transcript.
	if in.DB != "" {
		check := items
		if e != nil {
			check = nil
		}
		rows, lost, err := readSteps(ctx, in.DB, check, &out)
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
				for i, r := range rows {
					if _, ok := items[i]; !ok {
						items[i] = r
					}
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
