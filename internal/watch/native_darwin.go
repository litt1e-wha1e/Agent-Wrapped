//go:build darwin && cgo

package watch

/*
#cgo LDFLAGS: -framework CoreServices -framework CoreFoundation
#include <CoreServices/CoreServices.h>
#include <stdint.h>
#include <stdlib.h>
struct aw_stream *awStartWatch(const char *path, uintptr_t handle);
void awStopWatch(struct aw_stream *s);
*/
import "C"

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime/cgo"
	"strings"
	"time"
	"unsafe"
)

const native = true

const (
	dropped = C.kFSEventStreamEventFlagMustScanSubDirs |
		C.kFSEventStreamEventFlagUserDropped | C.kFSEventStreamEventFlagKernelDropped |
		C.kFSEventStreamEventFlagEventIdsWrapped
	rootChange = C.kFSEventStreamEventFlagRootChanged | C.kFSEventStreamEventFlagUnmount
	directory  = C.kFSEventStreamEventFlagItemIsDir
	move       = C.kFSEventStreamEventFlagItemRenamed | C.kFSEventStreamEventFlagItemRemoved |
		C.kFSEventStreamEventFlagItemCreated
)

type macWatch struct {
	target
	canonical string
	q         *queue
	restart   chan struct{}
}

//export awMacWatchEvent
func awMacWatchEvent(id C.uintptr_t, path *C.char, flags C.uint32_t) {
	w := cgo.Handle(id).Value().(*macWatch)
	w.event(C.GoString(path), uint32(flags))
}

// Callbacks must not block the dispatch queue, even during shutdown.
func (w *macWatch) event(name string, flags uint32) {
	switch {
	case flags&rootChange != 0:
		select {
		case w.restart <- struct{}{}:
		default:
		}
		return
	case flags&dropped != 0 || flags&C.kFSEventStreamEventFlagMount != 0:
		w.q.resync()
		return
	}
	// FSEvents uses the physical root (e.g. /private/var in place of
	// /var). Reconstruct the configured spelling used by the data index.
	name = filepath.Clean(name)
	root := w.canonical
	if strings.EqualFold(name, root) {
		if flags&move != 0 {
			w.q.resync()
		}
		return
	}
	prefix := root + "/"
	if len(name) <= len(prefix) || !strings.EqualFold(name[:len(prefix)], prefix) {
		// APFS can supply a different Unicode normalization. Request
		// rediscovery without forwarding a path outside the selected root.
		w.q.resync()
		return
	}
	rel := name[len(prefix):]
	if flags&directory != 0 {
		// A populated directory may arrive with just one rename event.
		if flags&move != 0 && (w.kind == "codex" || w.kind == "claude" && !strings.Contains(rel, "/") || w.kind == "brain" &&
			(!strings.Contains(rel, "/") || strings.HasSuffix(rel, "/.system_generated") ||
				strings.HasSuffix(rel, "/.system_generated/logs"))) {
			w.q.resync()
		}
		return
	}
	if w.matches(rel) {
		w.q.change(filepath.Join(w.path, rel))
	}
}

func listen(ctx context.Context, t target, started func(), q *queue) error {
	return listenWithProbe(ctx, t, func(string) { started() }, q, 15*time.Second)
}

func listenWithProbe(ctx context.Context, t target, started func(string), q *queue, period time.Duration) error {
	first := true
	armed := func(root string) {
		// Changes between closing the old stream and arming this one are
		// recovered by rediscovery, independent of queued events from it.
		if !first {
			q.resync()
		}
		first = false
		started(root)
	}
	for ctx.Err() == nil {
		if err := watchStream(ctx, t, armed, q, period); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func watchStream(ctx context.Context, t target, started func(string), q *queue, period time.Duration) error {
	root, err := filepath.EvalSymlinks(t.path)
	if err != nil {
		return err
	}
	bound, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !bound.IsDir() || root == "/" {
		return errors.New("invalid watch directory")
	}
	w := &macWatch{target: t, canonical: root, q: q, restart: make(chan struct{}, 1)}
	handle := cgo.NewHandle(w)
	defer handle.Delete()
	path := C.CString(root)
	stream := C.awStartWatch(path, C.uintptr_t(handle))
	C.free(unsafe.Pointer(path))
	if stream == nil {
		return errors.New("FSEvents unavailable")
	}
	defer C.awStopWatch(stream)
	started(root)
	// WatchRoot tracks physical parents. Check identity as well to
	// detect a retargeted symlink without enumerating any directory.
	check := time.NewTicker(period)
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-w.restart:
			return nil
		case <-check.C:
			now, err := os.Stat(t.path)
			if err != nil {
				return err
			}
			if !os.SameFile(bound, now) {
				return nil
			}
		}
	}
}
