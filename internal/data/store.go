package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const cacheFormat = "aw-clients-v1.3.0.1"

type Store struct {
	db      *sql.DB
	mu      sync.Mutex
	live    *liveIndex
	updated int64
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", sqliteURI(filepath.Join(dir, "wrapped.sqlite"))+"?_pragma=busy_timeout(4000)&_pragma=trusted_schema(0)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`PRAGMA secure_delete = ON;
 CREATE TABLE IF NOT EXISTS meta(k TEXT PRIMARY KEY,v BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS cache(id TEXT PRIMARY KEY,version TEXT NOT NULL,data BLOB NOT NULL,priority INTEGER NOT NULL);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.live = nil
	return s.db.Close()
}
func (s *Store) setting(k string, v any) error {
	var b []byte
	err := s.db.QueryRow("SELECT v FROM meta WHERE k=?", k).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// Keep the migration marker local to the database. The UI only sees Settings.
type preferences struct {
	Settings
	ScheduleVersion int `json:"scheduleVersion"`
}

func (s *Store) Config() Settings {
	p := preferences{Settings: Defaults()}
	_ = s.setting("prefs", &p)
	// Legacy versions had no way to distinguish an untouched default from
	// a deliberate choice of five minutes. New choices are always preserved.
	if p.ScheduleVersion == 0 && p.Auto == 5 {
		p.Auto = -1
	}
	return p.Settings
}
func (s *Store) SetConfig(cfg Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch cfg.Auto {
	case -1, 0, 1, 5, 15, 60:
	default:
		return errors.New("invalid refresh interval")
	}
	for _, dir := range []string{cfg.CodexPath, cfg.AntiPath, cfg.AntiCLIPath, cfg.ClaudePath} {
		if dir != "" && (!filepath.IsAbs(dir) || strings.HasPrefix(dir, `\\`) || strings.HasPrefix(dir, "//")) {
			return errors.New("local folders only")
		}
	}
	prev := s.Config()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	reset := cfg.SourcesChanged(prev)
	if reset {
		// Revoke visibility immediately, including across an interrupted rescan.
		if _, err = tx.Exec("DELETE FROM cache; DELETE FROM meta WHERE k='scan'"); err != nil {
			return err
		}
	}
	b, err := json.Marshal(preferences{Settings: cfg, ScheduleVersion: 1})
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT OR REPLACE INTO meta VALUES('prefs',?)", b); err != nil {
		return err
	}
	if err = tx.Commit(); err == nil && reset {
		s.live = nil
	}
	return err
}
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.live = nil
	_, err := s.db.Exec("DELETE FROM cache; DELETE FROM meta WHERE k='scan'; VACUUM")
	return err
}
func readUnique(all []Fact) []Fact {
	all = mergeAntiCopies(all)
	sortFacts(all)
	result := all[:0]
	seen := map[string]bool{}
	for _, e := range all {
		if seen[e.ID] && e.ID != "" {
			continue
		}
		seen[e.ID] = true
		e.ID = ""
		result = append(result, e)
	}
	return result
}
func (s *Store) Read() (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := Snapshot{Sources: []Source{}, Events: []Fact{}}
	if err := s.setting("scan", &out); err != nil {
		return out, err
	}
	s.updated = max(s.updated, out.Updated)
	out.Settings = s.Config()
	rows, err := s.db.Query("SELECT data FROM cache ORDER BY priority DESC,id")
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		var r Result
		if err := rows.Scan(&b); err != nil {
			return out, err
		}
		if json.Unmarshal(b, &r) != nil {
			return out, errors.New("invalid cache row")
		}
		out.Events = append(out.Events, r.Events...)
	}
	out.Events = readUnique(out.Events)
	return out, rows.Err()
}
func (in Input) paths() [6]string {
	paths := [6]string{in.File, in.Full, in.Transcript, in.DB, in.Legacy}
	if in.DB != "" {
		paths[5] = in.DB + "-wal"
	}
	return paths
}

func fingerprint(in Input) string {
	var b strings.Builder
	b.WriteString(cacheFormat)
	b.WriteString(in.Channel)
	for _, path := range in.paths() {
		if path == "" {
			continue
		}
		if st, err := os.Stat(path); err == nil {
			fmt.Fprintf(&b, "|%s:%d:%d", path, st.Size(), st.ModTime().UnixNano())
		}
	}
	return hash(b.String())
}

type job struct {
	source         int
	input          Input
	adapter        Adapter
	fingerprint    string
	result         Result
	cached, failed bool
	pending        bool // retry a live read even if the file stamp is unchanged
}

func execute(ctx context.Context, j *job, tails jsonlTails) {
	defer func() {
		if recover() != nil {
			j.failed = true
		}
	}()
	var r Result
	var err error
	if tails != nil && (j.input.Client == Codex || j.input.Client == Claude) && strings.HasSuffix(strings.ToLower(j.input.File), ".jsonl") {
		r, err = tails.parse(ctx, j.input)
	} else {
		r, err = j.adapter.Parse(ctx, j.input)
	}
	if err != nil {
		j.failed = true
		return
	}
	j.result = r
}
func (s *Store) Scan(ctx context.Context, force bool, notify func(Progress)) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scan(ctx, force, notify)
}

func (s *Store) scan(ctx context.Context, force bool, notify func(Progress)) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if notify != nil {
		notify(Progress{Name: "正在查找本地记录"})
	}
	next := discoverIndex(s.Config())
	jobs := next.jobs
	// Every worker writes to its own job. One goroutine consumes completions;
	// display progress is throttled to avoid flooding the webview.
	workers := min(3, max(1, runtime.GOMAXPROCS(0)-1))
	queue := make(chan *job)
	complete := make(chan *job, workers)
	go func() {
		defer close(queue)
		for _, j := range jobs {
			queue <- j
		}
	}()
	for range workers {
		go func() {
			for j := range queue {
				if ctx.Err() == nil {
					j.fingerprint = fingerprint(j.input)
					var b []byte
					if !force && s.db.QueryRowContext(ctx, "SELECT data FROM cache WHERE id=? AND version=?", j.input.ID, j.fingerprint).Scan(&b) == nil && json.Unmarshal(b, &j.result) == nil {
						j.cached = true
					} else {
						execute(ctx, j, nil)
					}
				}
				complete <- j
			}
		}()
	}
	var updated time.Time
	for i := range jobs {
		j := <-complete
		if notify != nil && (time.Since(updated) > 150*time.Millisecond || i+1 == len(jobs)) {
			notify(Progress{Done: i + 1, Total: len(jobs), Name: j.input.Client})
			updated = time.Now()
		}
	}
	return s.commit(ctx, next, true)
}

// commit publishes immutable file groups only after their SQLite transaction
// succeeds. An event targeting existing files never rewrites the live-ID table.
func (s *Store) commit(ctx context.Context, next *liveIndex, complete bool) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	jobs := next.jobs
	n := 0
	for _, j := range jobs {
		n += len(j.result.Events)
	}
	out := Snapshot{Settings: s.Config(), Sources: append([]Source(nil), next.origins...), Events: make([]Fact, 0, n)}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if complete {
		if _, err = tx.Exec("CREATE TEMP TABLE IF NOT EXISTS live(id TEXT PRIMARY KEY); DELETE FROM live"); err != nil {
			return out, err
		}
	}
	for _, j := range jobs {
		src := &out.Sources[j.source]
		if j.failed {
			src.Failed++
			if !complete && !j.cached {
				if _, err = tx.Exec("DELETE FROM cache WHERE id=?", j.input.ID); err != nil {
					return out, err
				}
			}
			continue
		}
		r := j.result
		if j.cached {
			src.Cached++
		} else {
			src.Indexed++
			b, e := json.Marshal(r)
			if e != nil {
				return out, e
			}
			if _, err = tx.Exec("INSERT OR REPLACE INTO cache VALUES(?,?,?,?)", j.input.ID, j.fingerprint, b, j.input.Priority); err != nil {
				return out, err
			}
		}
		if complete {
			if _, err = tx.Exec("INSERT OR IGNORE INTO live VALUES(?)", j.input.ID); err != nil {
				return out, err
			}
		}
		if r.Filtered {
			src.Filtered++
		}
		if r.Encrypted {
			src.Encrypted++
		}
		if r.Limited {
			src.Limited++
		}
		src.Lost += r.Lost
		out.Events = append(out.Events, r.Events...)
	}
	if complete {
		if _, err = tx.Exec("DELETE FROM cache WHERE id NOT IN (SELECT id FROM live)"); err != nil {
			return out, err
		}
	}
	out.Events = readUnique(out.Events)
	for i := range out.Sources {
		src := &out.Sources[i]
		threads := map[string]bool{}
		for _, f := range out.Events {
			if f.Kind == "prompt" && ClientFamily(f.Client) == src.Name {
				threads[f.Thread] = true
			}
		}
		src.Sessions = len(threads)
		if src.Failed > 0 && src.Sessions == 0 {
			src.Error = "无法识别会话或读取目录。检查位置和访问权限后重新索引。"
		}
	}
	out.Updated = max(time.Now().UnixMilli(), s.updated+1)
	b, err := json.Marshal(Snapshot{Sources: out.Sources, Updated: out.Updated, Events: []Fact{}})
	if err != nil {
		return out, err
	}
	if _, err = tx.Exec("INSERT OR REPLACE INTO meta VALUES('scan',?)", b); err != nil {
		return out, err
	}
	if err = tx.Commit(); err != nil {
		return out, err
	}
	for _, j := range jobs {
		j.cached = true
	}
	s.live = next
	s.updated = out.Updated
	return out, nil
}
func Today(events []Fact, now time.Time) string {
	y, m, d := now.Date()
	ids := map[string]bool{}
	in, out := 0, 0
	for _, e := range events {
		yy, mm, dd := time.UnixMilli(e.At).In(now.Location()).Date()
		if yy != y || mm != m || dd != d {
			continue
		}
		if e.Kind == "prompt" {
			in += e.Chars
			ids[e.Thread+e.Turn] = true
		} else if e.Kind == "reply" {
			out += e.Chars
		}
	}
	return "今日 " + strconv.Itoa(len(ids)) + " 轮 · 输入 " + strconv.Itoa(in) + " 字 · 回复 " + strconv.Itoa(out) + " 字"
}
