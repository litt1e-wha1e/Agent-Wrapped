//go:build windows

package watch

import (
	"context"
	"encoding/binary"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

const native = true

const shareDir = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE

var errRootReplaced = errors.New("watched directory replaced")

// SHARE_DELETE lets clients rotate whole folders. In that case Windows can
// keep delivering events for the old folder indefinitely. Check the identity
// at the configured path without enumerating files or watching its parent.
func checkRoot(path *uint16, bound windows.ByHandleFileInformation) error {
	h, err := windows.CreateFile(path, 0, shareDir, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	var current windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &current); err != nil {
		return err
	}
	if current.VolumeSerialNumber != bound.VolumeSerialNumber ||
		current.FileIndexHigh != bound.FileIndexHigh || current.FileIndexLow != bound.FileIndexLow {
		return errRootReplaced
	}
	return nil
}

func listen(ctx context.Context, t target, started func(), q *queue) error {
	return listenWithProbe(ctx, t, started, q, 15*time.Second)
}

func listenWithProbe(ctx context.Context, t target, started func(), q *queue, interval time.Duration) error {
	for ctx.Err() == nil {
		err := watchHandle(ctx, t, started, q, interval)
		if err != errRootReplaced {
			return err
		}
		// A full scan after re-arming also covers writes during the swap.
		started = q.resync
	}
	return ctx.Err()
}

func watchHandle(ctx context.Context, t target, started func(), q *queue, interval time.Duration) error {
	path, err := windows.UTF16PtrFromString(t.path)
	if err != nil {
		return err
	}
	dir, err := windows.CreateFile(path, windows.FILE_LIST_DIRECTORY, shareDir,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(dir)
	var bound windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(dir, &bound); err != nil {
		return err
	}
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(event)
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(stop)
	done := make(chan struct{})
	cancel := context.AfterFunc(ctx, func() { windows.SetEvent(stop); close(done) })
	defer func() {
		if !cancel() {
			<-done
		}
	}()
	// DWORD alignment is required by ReadDirectoryChangesW. Keep both Go
	// allocations pinned until pending I/O completes, including on cancellation.
	buf := make([]byte, 32<<10)
	op := new(windows.Overlapped)
	var pin runtime.Pinner
	pin.Pin(&buf[0])
	pin.Pin(op)
	defer pin.Unpin()
	mask := uint32(windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE)
	if t.kind != "db" {
		mask |= windows.FILE_NOTIFY_CHANGE_DIR_NAME
	}
	next := time.Now().Add(interval)
	handles := []windows.Handle{stop, event}
	for ctx.Err() == nil {
		*op = windows.Overlapped{HEvent: event}
		if err = windows.ResetEvent(event); err != nil {
			return err
		}
		err = windows.ReadDirectoryChanges(dir, &buf[0], uint32(len(buf)), t.kind != "db", mask, nil, op, 0)
		if err != nil && !errors.Is(err, windows.ERROR_IO_PENDING) {
			return err
		}
		if started != nil {
			started()
			started = nil
		}
		var n uint32
		for {
			// An absolute deadline also detects a replacement when the old
			// directory is busy. A timeout leaves the same read pending.
			wait := max(time.Until(next), 0)
			ms := uint32((wait + time.Millisecond - 1) / time.Millisecond)
			signal, waitErr := windows.WaitForMultipleObjects(handles, false, ms)
			if waitErr == nil && signal != windows.WAIT_OBJECT_0 && !time.Now().Before(next) {
				waitErr = checkRoot(path, bound)
				next = time.Now().Add(interval)
			}
			if waitErr == nil && signal == uint32(windows.WAIT_TIMEOUT) {
				continue
			}
			if waitErr != nil || signal != windows.WAIT_OBJECT_0+1 {
				windows.CancelIoEx(dir, op)
				windows.GetOverlappedResult(dir, op, &n, true)
				return waitErr
			}
			break
		}
		err = windows.GetOverlappedResult(dir, op, &n, false)
		if errors.Is(err, windows.ERROR_NOTIFY_ENUM_DIR) {
			q.resync()
			continue
		}
		if err != nil {
			return err
		}
		if n == 0 || n > uint32(len(buf)) || !decode(t, buf[:n], q) {
			q.resync()
		}
	}
	return ctx.Err()
}

// FILE_NOTIFY_INFORMATION records contain byte lengths and UTF-16LE names.
// A malformed or truncated record is handled like a kernel buffer overflow.
func decode(t target, b []byte, q *queue) bool {
	for len(b) >= 12 {
		next := int(binary.LittleEndian.Uint32(b))
		action := binary.LittleEndian.Uint32(b[4:])
		size := int(binary.LittleEndian.Uint32(b[8:]))
		if size <= 0 || size%2 != 0 || size > len(b)-12 {
			return false
		}
		units := make([]uint16, size/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(b[12+i*2:])
		}
		rel := string(utf16.Decode(units))
		if t.matches(rel) {
			q.change(filepath.Join(t.path, rel))
		} else if t.kind != "db" && action != windows.FILE_ACTION_MODIFIED {
			// A whole populated day/session directory can be moved in one operation.
			// Ignore ordinary assets and scratch files in the brain tree.
			dir := filepath.Ext(rel) == "" || strings.HasSuffix(rel, ".system_generated")
			if dir && (t.kind == "codex" || !strings.Contains(rel, `\`) ||
				strings.HasSuffix(rel, `\.system_generated`) || strings.HasSuffix(rel, `\.system_generated\logs`)) {
				q.resync()
			}
		}
		if next == 0 {
			return true
		}
		if next < size+12 || next > len(b) || next%4 != 0 {
			return false
		}
		b = b[next:]
	}
	return false
}
