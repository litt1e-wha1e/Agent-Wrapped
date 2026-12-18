//go:build linux

package watch

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const native = true

const inotifyMask = unix.IN_ONLYDIR | unix.IN_EXCL_UNLINK |
	unix.IN_CREATE | unix.IN_DELETE | unix.IN_MODIFY | unix.IN_CLOSE_WRITE |
	unix.IN_MOVED_FROM | unix.IN_MOVED_TO | unix.IN_MOVE_SELF | unix.IN_DELETE_SELF

var errRearm = errors.New("inotify tree changed")

type linuxWatch struct {
	target
	root *os.Root
	fd   int
	dirs map[int32]string
	q    *queue
}

// A watch is needed only on a directory that could contain a transcript or
// another relevant directory. Never descend into project artifacts or agents.
func (w *linuxWatch) directory(rel string) bool {
	if rel == "." {
		return true
	}
	switch w.kind {
	case "db":
		return false
	case "claude":
		return !strings.Contains(rel, "/")
	case "brain":
		_, rest, ok := strings.Cut(rel, "/")
		return !ok || rest == ".system_generated" || rest == ".system_generated/logs"
	default:
		return true
	}
}

// Subscribe before enumerating children. Pin the directory via /proc/self/fd
// so a concurrent rename or symlink swap can't redirect the kernel watch.
func (w *linuxWatch) addTree(ctx context.Context, rel string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d, err := w.root.OpenFile(rel, os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
	if err != nil {
		if rel != "." && (os.IsNotExist(err) || errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP)) {
			return nil
		}
		return err
	}
	defer d.Close()
	wd, err := unix.InotifyAddWatch(w.fd, "/proc/self/fd/"+strconv.Itoa(int(d.Fd())), inotifyMask)
	if err != nil {
		return err
	}
	if old, ok := w.dirs[int32(wd)]; ok {
		if old != rel {
			// A bind mount can expose the same inode through two paths.
			// Fall back to discovery instead of retrying in a tight loop.
			return errors.New("ambiguous inotify directory")
		}
		return nil
	}
	w.dirs[int32(wd)] = rel
	if w.kind == "db" || w.kind == "claude" && rel != "." ||
		w.kind == "brain" && strings.HasSuffix(rel, "/.system_generated/logs") {
		return nil
	}
	for {
		children, err := d.ReadDir(256)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, child := range children {
			if !child.IsDir() {
				continue
			}
			next := filepath.Join(rel, child.Name())
			if w.directory(next) {
				if err := w.addTree(ctx, next); err != nil {
					return err
				}
			}
		}
	}
}

func (w *linuxWatch) events(ctx context.Context, b []byte) error {
	for len(b) > 0 {
		if len(b) < unix.SizeofInotifyEvent {
			return errRearm
		}
		wd := int32(binary.NativeEndian.Uint32(b))
		mask := binary.NativeEndian.Uint32(b[4:])
		n := int(binary.NativeEndian.Uint32(b[12:]))
		b = b[unix.SizeofInotifyEvent:]
		parent, ok := w.dirs[wd]
		if !ok || n <= 0 || n > len(b) || mask&(unix.IN_Q_OVERFLOW|unix.IN_IGNORED|
			unix.IN_UNMOUNT|unix.IN_MOVE_SELF|unix.IN_DELETE_SELF) != 0 {
			// A lost event may also be a lost directory subscription.
			return errRearm
		}
		name := unix.ByteSliceToString(b[:n])
		b = b[n:]
		if name == "" || name == "." || name == ".." || strings.Contains(name, "/") {
			return errRearm
		}
		rel := filepath.Join(parent, name)
		if mask&unix.IN_ISDIR != 0 {
			if !w.directory(rel) {
				continue
			}
			if mask&(unix.IN_DELETE|unix.IN_MOVED_FROM) != 0 {
				// Drop all now-stale descendants, including moved-out watches.
				return errRearm
			}
			if mask&(unix.IN_CREATE|unix.IN_MOVED_TO) != 0 {
				if err := w.addTree(ctx, rel); err != nil {
					return err
				}
				// Also covers files created before the new watch was armed.
				w.q.resync()
			}
		} else if w.matches(rel) {
			w.q.change(filepath.Join(w.path, rel))
		}
	}
	return nil
}

func listen(ctx context.Context, t target, started func(), q *queue) error {
	return listenWithProbe(ctx, t, started, q, 15*time.Second)
}

func listenWithProbe(ctx context.Context, t target, started func(), q *queue, period time.Duration) error {
	for ctx.Err() == nil {
		err := watchTree(ctx, t, started, q, period)
		if err != errRearm {
			return err
		}
		started = q.resync
	}
	return ctx.Err()
}

func watchTree(ctx context.Context, t target, started func(), q *queue, period time.Duration) error {
	root, err := os.OpenRoot(t.path)
	if err != nil {
		return err
	}
	defer root.Close()
	bound, err := root.Stat(".")
	if err != nil {
		return err
	}
	if top, err := os.Stat("/"); err != nil || os.SameFile(bound, top) {
		return errors.New("invalid watch directory")
	}
	fd, err := unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC)
	if err != nil {
		return err
	}
	stream := os.NewFile(uintptr(fd), "inotify")
	defer stream.Close()
	w := linuxWatch{target: t, root: root, fd: fd, dirs: map[int32]string{}, q: q}
	if err := w.addTree(ctx, "."); err != nil {
		return err
	}

	// Let Go's poller park the reader until a write, shutdown, or a cheap
	// directory identity check (covers retargeted links and ancestor moves).
	stop := context.AfterFunc(ctx, func() { stream.SetReadDeadline(time.Unix(1, 0)) })
	defer stop()
	buf := make([]byte, 32<<10)
	next := time.Now().Add(period)
	if err := stream.SetReadDeadline(next); err != nil {
		return err
	}
	started()
	for ctx.Err() == nil {
		n, err := stream.Read(buf)
		if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
			return err
		}
		if !time.Now().Before(next) {
			now, err := os.Stat(t.path)
			if err != nil {
				return err
			}
			if !os.SameFile(bound, now) {
				return errRearm
			}
			next = time.Now().Add(period)
			if err := stream.SetReadDeadline(next); err != nil {
				return err
			}
		}
		if err := w.events(ctx, buf[:n]); err != nil {
			return err
		}
	}
	return ctx.Err()
}
