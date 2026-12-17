package data

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"time"
)

// The path map stays in memory. Its values are the sanitized per-conversation
// results already decoded during the initial scan, never raw log entries.
type liveIndex struct {
	origins []Source
	jobs    []*job
	byPath  map[string]int
	byID    map[string]int
	tails   codexTails
}

func pathKey(path string) string {
	if !filepath.IsAbs(path) {
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
	}
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

func discoverIndex(cfg Settings) *liveIndex {
	index := &liveIndex{byPath: make(map[string]int), byID: make(map[string]int), tails: make(codexTails)}
	for i, a := range adapters() {
		origin, files := a.Discover(cfg)
		index.origins = append(index.origins, origin)
		for _, in := range files {
			n := len(index.jobs)
			index.jobs = append(index.jobs, &job{source: i, input: in, adapter: a})
			index.byID[in.ID] = n
			for _, p := range in.paths() {
				if p != "" {
					index.byPath[pathKey(p)] = n
				}
			}
		}
	}
	return index
}

// Paths are hints only. An unknown path may request rediscovery, but can
// never itself be handed to a parser. Rediscovery selects source priority
// again after archive moves, plaintext/zstd rotation and transcript creation.
func (idx *liveIndex) affected(paths []string) (map[int]struct{}, bool) {
	if len(paths) == 0 {
		return nil, true
	}
	ids := make(map[int]struct{})
	for _, p := range paths {
		if p == "" {
			return nil, true
		}
		k := pathKey(p)
		n, ok := idx.byPath[k]
		if !ok {
			name := strings.ToLower(filepath.Base(k))
			switch {
			case strings.HasSuffix(name, ".jsonl"), strings.HasSuffix(name, ".jsonl.zst"), strings.HasSuffix(name, ".db"), strings.HasSuffix(name, ".db-wal"), strings.HasSuffix(name, ".pb"), filepath.Ext(name) == "", name == ".system_generated":
				return nil, true
			}
			continue
		}
		// WAL is transient and can disappear between any two callbacks.
		if !strings.HasSuffix(k, "-wal") && !fileExists(p) {
			return nil, true
		}
		ids[n] = struct{}{}
	}
	return ids, false
}

// ErrPendingWrite asks the watcher to retry an incomplete batch. Other
// conversations in that batch may still have been successfully committed.
var ErrPendingWrite = errors.New("conversation temporarily unreadable")

// ScanChanged consumes a batch of absolute paths. Empty paths request a
// rediscovery after overflow or a missed event. A false changed flag means
// there is nothing to publish, and Updated has not advanced. All returned
// snapshots remain valid across subsequent updates and cache invalidation.
// Always publish a changed snapshot, even when err is ErrPendingWrite.
func (s *Store) ScanChanged(ctx context.Context, paths []string, notify func(Progress)) (Snapshot, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Snapshot{}, false, err
	}
	prev := s.live
	if prev == nil {
		out, err := s.scan(ctx, false, notify)
		if err == nil && len(paths) > 0 {
			// Only retry paths requested by this notification. A cold scan
			// can also encounter unrelated, permanently unsupported files.
			for _, path := range paths {
				if i, ok := s.live.byPath[pathKey(path)]; ok && s.live.jobs[i].failed {
					s.live.jobs[i].pending = true
					err = ErrPendingWrite
				}
			}
			return out, true, err
		}
		return out, err == nil, err
	}
	ids, full := prev.affected(paths)
	if !full && len(ids) == 0 {
		return Snapshot{}, false, nil
	}
	next := *prev
	changed := false
	var retry error
	if full {
		next = *discoverIndex(s.Config())
		changed = !slices.Equal(prev.origins, next.origins) || len(prev.jobs) != len(next.jobs)
	}
	var progress time.Time
	done, total := 0, len(ids)
	if full {
		total = len(next.jobs)
	}
	// Copy the job pointer table lazily, and never modify a previously
	// published fact. A duplicate notification only stats its file group.
	copied := full
	refresh := func(n int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		j := next.jobs[n]
		done++
		if notify != nil && (done == total || time.Since(progress) > 150*time.Millisecond) {
			notify(Progress{Name: j.input.Client, Done: done, Total: total})
			progress = time.Now()
		}
		var old *job
		if ix, ok := prev.byID[j.input.ID]; ok {
			old = prev.jobs[ix]
		}
		stamp := fingerprint(j.input)
		if old != nil && old.input == j.input && !old.pending && (!old.failed || full) && old.fingerprint == stamp {
			if full {
				next.jobs[n] = old
			}
			return nil
		}
		fresh := &job{input: j.input, source: j.source, adapter: j.adapter, fingerprint: stamp}
		execute(ctx, fresh, next.tails)
		if err := ctx.Err(); err != nil {
			return err
		}
		if fresh.failed || old != nil && !old.failed && fresh.result.Lost > old.result.Lost && len(fresh.result.Events) < len(old.result.Events) {
			// A writer may hold the first file handle exclusively or still
			// be replacing an existing log. Keep the last good group without
			// persisting its results under a new stamp. Do not block healthy
			// updates, even if one conversation remains unreadable forever.
			retry = ErrPendingWrite
			fresh.pending = true
			if old != nil && !old.failed {
				fresh.result, fresh.failed, fresh.cached = old.result, false, true
			}
		}
		if old == nil || old.input != j.input || old.failed != fresh.failed || !reflect.DeepEqual(old.result, fresh.result) {
			changed = true
		} else {
			// Tool output, WAL churn and metadata touches can change file
			// stamps without changing any statistics or coverage. Advance
			// the in-memory stamp without forcing a DB write or UI event.
			fresh.cached = true
			fresh.result = old.result
		}
		if !copied {
			next.jobs = slices.Clone(prev.jobs)
			copied = true
		}
		next.jobs[n] = fresh
		return nil
	}
	if full {
		for i := range next.jobs {
			if err := refresh(i); err != nil {
				return Snapshot{}, false, err
			}
		}
	} else {
		for i := range ids {
			if err := refresh(i); err != nil {
				return Snapshot{}, false, err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return Snapshot{}, false, err
	}
	if !changed {
		if copied {
			s.live = &next
		}
		return Snapshot{}, false, retry
	}
	out, err := s.commit(ctx, &next, full)
	if err != nil {
		return Snapshot{}, false, err
	}
	return out, true, retry
}
