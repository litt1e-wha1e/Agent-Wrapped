package data

import (
	"context"
	"crypto/sha256"
	"io"
	"os"
	"time"

	"github.com/tidwall/gjson"
)

// Only active plain JSONL streams can be tailed. Limit both the number of
// decoders and their retained turn state; giant sessions remain readable by
// falling back to a normal group parse. No file is held open between batches.
const (
	maxLiveDecoders  = 3
	maxRetainedTurns = 256
	maxRetainedFacts = 4096
)

type streamDecoder interface {
	visit(int, gjson.Result) error
	finish(int, error) (Result, error)
	retainable() bool
}

type jsonlTails map[string]*jsonlTail
type jsonlTail struct {
	decoder  streamDecoder
	file     os.FileInfo
	lines    int
	edge     [sha256.Size]byte
	lastUsed time.Time
	result   Result
}

func (d *codexDecoder) retainable() bool {
	if len(d.session) > 160 || len(d.order) > maxRetainedTurns || len(d.seen) > maxRetainedFacts {
		return false
	}
	count := len(d.seen)
	for _, t := range d.order {
		if len(t.id) > 320 {
			return false
		}
		count += len(t.legacy)
	}
	return count <= maxRetainedFacts
}

// Always validate the previous file boundary, including the trailing newline.
// Only a digest survives the read. A replacement, truncation or rewritten
// header/boundary invalidates incremental state.
func edgeSignature(f *os.File, size int64) ([sha256.Size]byte, bool) {
	var buf [8192]byte
	n := min(size, int64(len(buf)))
	if n == 0 {
		return [sha256.Size]byte{}, false
	}
	head := min(n, int64(len(buf)/2))
	if _, err := f.ReadAt(buf[:head], 0); err != nil {
		return [sha256.Size]byte{}, false
	}
	if n > head {
		if _, err := f.ReadAt(buf[head:n], size-n+head); err != nil {
			return [sha256.Size]byte{}, false
		}
	}
	return sha256.Sum256(buf[:n]), buf[n-1] == '\n'
}

func (c *jsonlTail) canResume(f *os.File, info os.FileInfo) bool {
	if c == nil || info.Size() <= c.file.Size() || !os.SameFile(c.file, info) {
		return false
	}
	sig, ok := edgeSignature(f, c.file.Size())
	return ok && sig == c.edge
}

func (tails jsonlTails) parse(ctx context.Context, in Input) (Result, error) {
	f, err := os.Open(in.File)
	if err != nil {
		return Result{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Result{}, err
	}
	c := tails[in.ID]
	// A cancelled/failed read must never leave a half-mutated decoder reusable.
	delete(tails, in.ID)
	offset := int64(0)
	accept := acceptCodex
	if in.Client == Claude {
		accept = acceptClaude
	}
	if c.canResume(f, info) {
		offset = c.file.Size()
	} else if in.Client == Claude {
		c = &jsonlTail{decoder: newClaudeDecoder(in.ID)}
	} else {
		c = &jsonlTail{decoder: newCodexDecoder(in.ID)}
	}
	// Freeze the initial length so a concurrent append is handled exactly once
	// by the next batch. A partial last line is never a resumable checkpoint.
	reader := io.NewSectionReader(f, offset, info.Size()-offset)
	visited := false
	lost, readErr := readLines(ctx, reader, &c.lines, accept, func(n int, row gjson.Result) error {
		visited = true
		return c.decoder.visit(n, row)
	})
	if readErr == errSkip {
		return Result{Filtered: true}, nil
	}
	if readErr != nil {
		return Result{}, readErr
	}
	sig, complete := edgeSignature(f, info.Size())
	if !complete && lost > 0 {
		return Result{}, ErrPendingWrite
	}
	if visited || lost > 0 || offset == 0 {
		c.result, err = c.decoder.finish(lost, nil)
		if err != nil {
			return Result{}, err
		}
	}
	if complete && c.decoder.retainable() {
		c.file = info
		c.edge = sig
		c.lastUsed = time.Now()
		if len(tails) >= maxLiveDecoders {
			var oldest string
			for id, other := range tails {
				if oldest == "" || other.lastUsed.Before(tails[oldest].lastUsed) {
					oldest = id
				}
			}
			delete(tails, oldest)
		}
		tails[in.ID] = c
	}
	return c.result, nil
}
