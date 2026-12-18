package data

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"net/url"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

// The wire paths refer to the documented findings in docs/ANTIGRAVITY.md.
// Unknown fields are skipped. In particular, never recursively look for a
// plausible string in arbitrary serialized data.
type proto []byte

func (p proto) walk(fn func(int, byte, proto, uint64) bool) bool {
	for len(p) > 0 {
		k, n := binary.Uvarint(p)
		if n <= 0 || k < 8 {
			return false
		}
		p = p[n:]
		var value uint64
		var data proto
		wire := byte(k & 7)
		switch wire {
		case 0:
			value, n = binary.Uvarint(p)
			if n <= 0 {
				return false
			}
			p = p[n:]
		case 2:
			size, l := binary.Uvarint(p)
			if l <= 0 || size > uint64(len(p)-l) {
				return false
			}
			p = p[l:]
			data = p[:size]
			p = p[size:]
		case 1:
			if len(p) < 8 {
				return false
			}
			p = p[8:]
		case 5:
			if len(p) < 4 {
				return false
			}
			p = p[4:]
		default:
			return false
		}
		if !fn(int(k>>3), wire, data, value) {
			break
		}
	}
	return true
}
func (p proto) sub(fields ...int) proto {
	for _, k := range fields {
		var result proto
		p.walk(func(i int, w byte, b proto, _ uint64) bool {
			if i == k && w == 2 {
				result = b
				return false
			}
			return true
		})
		p = result
	}
	return p
}
func (p proto) str(keys ...int) string {
	b := p.sub(keys...)
	if !utf8.Valid(b) {
		return ""
	}
	return string(b)
}
func (p proto) num(k int) (uint64, bool) {
	var value uint64
	found := false
	p.walk(func(i int, w byte, _ proto, v uint64) bool {
		if i == k && w == 0 {
			value, found = v, true
			return false
		}
		return true
	})
	return value, found
}
func parseStep(idx, kind int, p proto) (step, bool) {
	meta := p.sub(5)
	if source, ok := meta.num(3); ok && (kind == 14 && source != 4 || kind == 15 && source != 2) {
		// A USER_IMPLICIT or SYSTEM step is also a hard turn boundary.
		return step{index: idx, excluded: true}, true
	}
	t := meta.sub(1)
	sec, ok := t.num(1)
	ns, _ := t.num(2)
	if !ok || ns >= 1e9 || sec >= 4102444800 {
		return step{}, false
	}
	m := step{index: idx, at: time.Unix(int64(sec), int64(ns)).UnixMilli()}
	if !validTime(m.at) {
		return step{}, false
	}
	if kind == 14 {
		u := p.sub(19)
		if u == nil {
			return step{}, false
		}
		m.user = true
		var parts []string
		u.walk(func(i int, w byte, b proto, _ uint64) bool {
			if i == 3 && w == 2 {
				if t := b.str(1); t != "" {
					parts = append(parts, t)
				}
			}
			return true
		})
		raw := u.str(2)
		if len(parts) == 1 {
			m.body = parts[0]
		} else if raw != "" {
			text, valid := request(raw)
			if !valid {
				return step{}, false
			}
			m.body = text
		} else {
			m.body = strings.Join(parts, "")
			m.unknown = len(parts) > 1
		}
	} else if kind == 15 {
		a := p.sub(20)
		if a == nil {
			return step{}, false
		}
		m.body = a.str(1)
		if m.body == "" {
			m.body = a.str(8)
		}
	} else {
		return step{}, false
	}
	return m, true
}
func applyGeneration(items map[int]step, idx int, p proto) {
	var steps []int
	p.walk(func(i int, w byte, b proto, v uint64) bool {
		if i == 2 {
			if w == 0 {
				steps = append(steps, int(v))
			}
			if w == 2 {
				for len(b) > 0 && len(steps) < 100000 {
					n, l := binary.Uvarint(b)
					if l <= 0 {
						break
					}
					steps = append(steps, int(n))
					b = b[l:]
				}
			}
		}
		return true
	})
	if len(steps) == 0 {
		steps = []int{idx}
	}
	chat := p.sub(1)
	model := safeModel(chat.str(21))
	if model == "" {
		model = safeModel(chat.str(19))
	}
	u := chat.sub(4)
	input, iok := u.num(2)
	output, ook := u.num(3)
	write, _ := u.num(4)
	read, _ := u.num(5)
	for _, s := range steps {
		if m, found := items[s]; found && !m.user && !m.excluded {
			m.model = model
			if iok && ook && input < 1<<36 && output < 1<<36 && write < 1<<36 && read < 1<<36 {
				n := int64(input + output + write + read)
				m.tokens = &n
			}
			items[s] = m
			return
		}
	}
}
func sqliteURI(path string) string {
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// A checkpoint can truncate the beginning of even a "full" transcript.
// Match its coverage and usage, not only the last step index.
func coversSteps(ctx context.Context, db *sql.DB, existing map[int]step) bool {
	for _, s := range existing {
		if !s.user && !s.excluded && (s.tokens == nil || s.model == "") {
			return false
		}
	}
	rows, err := db.QueryContext(ctx, "SELECT idx FROM steps WHERE step_type IN (14,15)")
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var idx int
		if rows.Scan(&idx) != nil {
			return false
		}
		if _, ok := existing[idx]; !ok {
			return false
		}
	}
	return rows.Err() == nil
}

func readSteps(ctx context.Context, path string, existing map[int]step, out *Result, channel *string) (map[int]step, int, error) {
	db, err := sql.Open("sqlite", sqliteURI(path)+"?mode=ro&immutable=1&_pragma=query_only(1)&_pragma=trusted_schema(0)")
	if err != nil {
		return nil, 0, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var n int
	if db.QueryRowContext(ctx, "SELECT COUNT(*) FROM parent_references").Scan(&n) != nil {
		out.Limited = true
	} else if n > 0 {
		return nil, 0, errSkip
	}
	var kind, source int
	if db.QueryRowContext(ctx, "SELECT trajectory_type,source FROM trajectory_meta LIMIT 1").Scan(&kind, &source) != nil {
		out.Limited = true
	} else if kind != 4 {
		return nil, 0, errSkip
	} else {
		// CortexTrajectorySource refers to the producer of the trajectory.
		// Do not classify an SDK, replay or subagent as a CLI conversation.
		switch source {
		case 1:
			*channel = Anti
		case 17:
			*channel = AntiCLI
		case 0:
			out.Limited = true
		default:
			return nil, 0, errSkip
		}
	}
	var trajectory []byte
	if db.QueryRowContext(ctx, "SELECT data FROM trajectory_metadata_blob LIMIT 1").Scan(&trajectory) == nil {
		if depth, ok := proto(trajectory).num(17); ok && depth > 0 {
			return nil, 0, errSkip
		}
	}
	if len(existing) > 0 && out.Lost == 0 && coversSteps(ctx, db, existing) {
		return nil, 0, nil
	}
	rows, err := db.QueryContext(ctx, "SELECT idx,step_type,step_payload FROM steps WHERE step_type IN (14,15) ORDER BY idx")
	if err != nil {
		return nil, 0, err
	}
	items := map[int]step{}
	bad := 0
	for rows.Next() {
		var idx, k int
		var p []byte
		if err := rows.Scan(&idx, &k, &p); err != nil {
			bad++
			continue
		}
		m, ok := parseStep(idx, k, p)
		if !ok {
			if k == 14 {
				items[idx] = step{index: idx, excluded: true, unknown: true}
			}
			bad++
			continue
		}
		if m.unknown {
			bad++
		}
		items[idx] = m
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, bad, err
	}
	if len(items) == 0 {
		return nil, bad, errors.New("no supported step payloads")
	}
	gens, err := db.QueryContext(ctx, "SELECT idx,data FROM gen_metadata ORDER BY idx")
	if err != nil {
		return items, bad + 1, nil
	}
	defer gens.Close()
	for gens.Next() {
		var idx int
		var p []byte
		if gens.Scan(&idx, &p) != nil {
			bad++
			continue
		}
		applyGeneration(items, idx, p)
	}
	if gens.Err() != nil {
		bad++
	}
	return items, bad, nil
}
