package data

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/tidwall/gjson"
)

var errSkip = errors.New("not an interactive session")

// Filter by the event envelope before allocating large payloads. Tool output
// lines may include multi-megabyte screenshots. Never log lines or parse errors
// containing source data.
func lines(ctx context.Context, path string, keep func([]byte) bool, visit func(int, gjson.Result) error) (lost int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var src io.Reader = f
	if strings.HasSuffix(strings.ToLower(path), ".zst") {
		z, e := zstd.NewReader(f, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true), zstd.WithDecoderMaxMemory(256<<20))
		if e != nil {
			return 0, e
		}
		defer z.Close()
		src = z
	}
	var lineNumber int
	return readLines(ctx, src, &lineNumber, keep, visit)
}

// Include ignored lines in the physical line number. It is the fallback
// identifier on older records, so it must be identical after tail reads.
func readLines(ctx context.Context, src io.Reader, lineNumber *int, keep func([]byte) bool, visit func(int, gjson.Result) error) (lost int, err error) {
	r := bufio.NewReaderSize(src, 64<<10)
	const limit = 64 << 20
	for {
		if e := ctx.Err(); e != nil {
			return lost, e
		}
		line, e := r.ReadSlice('\n')
		if len(line) == 0 && e == io.EOF {
			return lost, nil
		}
		*lineNumber++
		need := keep == nil || keep(line)
		if e == bufio.ErrBufferFull {
			var buf []byte
			if need {
				buf = append(buf, line...)
			}
			for e == bufio.ErrBufferFull {
				if ctx.Err() != nil {
					return lost, ctx.Err()
				}
				line, e = r.ReadSlice('\n')
				if need && len(buf)+len(line) > limit {
					need = false
					lost++
				}
				if need {
					buf = append(buf, line...)
				}
			}
			line = buf
		}
		if e != nil && e != io.EOF {
			return lost, e
		}
		if need {
			line = bytes.TrimSpace(bytes.TrimPrefix(line, []byte{0xef, 0xbb, 0xbf}))
			if len(line) > 0 {
				if !gjson.ValidBytes(line) {
					lost++
				} else if x := visit(*lineNumber, gjson.ParseBytes(line)); x != nil {
					return lost, x
				}
			}
		}
		if e == io.EOF {
			return lost, nil
		}
	}
}
