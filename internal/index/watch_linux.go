//go:build linux

package index

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"path/filepath"

	"golang.org/x/sys/unix"
)

const inotifyMask, inotifyBufSize, inotifyPollMS = unix.IN_MODIFY | unix.IN_CLOSE_WRITE | unix.IN_MOVED_FROM | unix.IN_MOVED_TO | unix.IN_CREATE | unix.IN_DELETE, 64 * 1024, 100

var inotifyAddWatch = unix.InotifyAddWatch

func platformWatchEvents(ctx context.Context, dir string) (<-chan WatchEvent, error) {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	rootWd, err := inotifyAddWatch(fd, dir, inotifyMask)
	if err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	for _, name := range []string{"archive", "deleted"} {
		if _, err := inotifyAddWatch(fd, filepath.Join(dir, name), inotifyMask); err != nil && !errors.Is(err, unix.ENOENT) {
			_ = unix.Close(fd)
			return nil, err
		}
	}
	out := make(chan WatchEvent, 16)
	go runInotify(ctx, fd, dir, rootWd, out)
	return out, nil
}
func runInotify(ctx context.Context, fd int, dir string, rootWd int, out chan<- WatchEvent) {
	defer close(out)
	defer unix.Close(fd)
	buf := make([]byte, inotifyBufSize)
	for ctx.Err() == nil {
		if !waitInotify(ctx, fd, unix.Poll) {
			return
		}
		n, err := unix.Read(fd, buf)
		switch {
		case errors.Is(err, unix.EAGAIN), errors.Is(err, unix.EINTR):
			continue
		}
		if err != nil {
			deliver(ctx, out, WatchEvent{Err: err})
			return
		}
		parseInotify(buf[:n], func(ev unix.InotifyEvent, name string) {
			handleInotifyEvent(ctx, fd, dir, rootWd, out, ev, name)
		})
	}
}

func handleInotifyEvent(ctx context.Context, fd int, dir string, rootWd int, out chan<- WatchEvent, ev unix.InotifyEvent, name string) {
	if ev.Mask&unix.IN_Q_OVERFLOW != 0 {
		deliver(ctx, out, WatchEvent{Overflow: true})
		return
	}
	if ev.Mask&unix.IN_ISDIR != 0 && ev.Mask&(unix.IN_CREATE|unix.IN_MOVED_TO) != 0 && int(ev.Wd) == rootWd && (name == "archive" || name == "deleted") {
		_, _ = inotifyAddWatch(fd, filepath.Join(dir, name), inotifyMask)
	}
	deliver(ctx, out, WatchEvent{Name: name})
}
func deliver(ctx context.Context, out chan<- WatchEvent, ev WatchEvent) {
	select {
	case out <- ev:
	case <-ctx.Done():
	}
}
func waitInotify(ctx context.Context, fd int, poll func([]unix.PollFd, int) (int, error)) bool {
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}} // #nosec G115 -- WHY: kernel file descriptors are int32 on Linux; fd came from InotifyInit1.
	for ctx.Err() == nil {
		_, err := poll(fds, inotifyPollMS)
		if err != nil && !errors.Is(err, unix.EINTR) {
			return false
		}
		if err != nil {
			continue
		}
		if fds[0].Revents&unix.POLLIN != 0 {
			return true
		}
	}
	return false
}
func parseInotify(buf []byte, emit func(unix.InotifyEvent, string)) {
	hdr := unix.SizeofInotifyEvent
	for off := 0; off+hdr <= len(buf); {
		raw := buf[off : off+hdr]
		ev := unix.InotifyEvent{Wd: int32(binary.LittleEndian.Uint32(raw[0:4])), Mask: binary.LittleEndian.Uint32(raw[4:8]), Cookie: binary.LittleEndian.Uint32(raw[8:12]), Len: binary.LittleEndian.Uint32(raw[12:16])} // #nosec G115 -- WHY: the kernel encodes wd as a signed int32 field in the inotify_event header.
		off += hdr
		if uint64(ev.Len) > uint64(len(buf)-off) { // #nosec G115 -- WHY: loop invariant off+hdr <= len(buf) keeps len(buf)-off non-negative.
			return
		}
		emit(ev, string(bytes.TrimRight(buf[off:off+int(ev.Len)], "\x00")))
		off += int(ev.Len)
	}
}
