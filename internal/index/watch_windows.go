//go:build windows

package index

import (
	"context"
	"encoding/binary"
	"errors"

	"golang.org/x/sys/windows"
)

const (
	fileNotifyHeaderSize = 12
	windowsWatchMask     = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME | windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE
)

var (
	watchBufferSize      uint32 = 64 * 1024
	readDirectoryChanges        = windows.ReadDirectoryChanges
	getOverlappedResult         = windows.GetOverlappedResult
)

type windowsWatch struct {
	handle            windows.Handle
	event             windows.Handle
	overlapped        windows.Overlapped
	buf               []byte
	out               chan WatchEvent
	pending, overflow bool
	retlen            uint32
}

func platformWatchEvents(ctx context.Context, dir string) (<-chan WatchEvent, error) {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(path, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, err
	}
	event, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(handle)
		return nil, err
	}
	w := &windowsWatch{handle: handle, event: event, buf: make([]byte, int(watchBufferSize)), out: make(chan WatchEvent, 16)}
	w.overlapped.HEvent = event
	if err := w.start(); err != nil {
		_ = windows.CloseHandle(event)
		_ = windows.CloseHandle(handle)
		return nil, err
	}
	go w.run(ctx)
	return w.out, nil
}
func (w *windowsWatch) run(ctx context.Context) {
	done, cancelDone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(cancelDone)
		select {
		case <-ctx.Done():
			_ = windows.CancelIoEx(w.handle, &w.overlapped)
		case <-done:
		}
	}()
	defer func() {
		close(done)
		<-cancelDone
		close(w.out)
		_ = windows.CloseHandle(w.event)
		_ = windows.CloseHandle(w.handle)
	}()
	retlen, err := w.wait(ctx)
	for ctx.Err() == nil {
		if err != nil {
			if !errors.Is(err, windows.ERROR_NOTIFY_ENUM_DIR) {
				if ctx.Err() == nil || !errors.Is(err, windows.ERROR_OPERATION_ABORTED) {
					deliverWindows(ctx, w.out, WatchEvent{Err: err})
				}
				return
			}
			deliverWindows(ctx, w.out, WatchEvent{Overflow: true})
		} else if retlen == 0 {
			// WHY: on buffer overflow ReadDirectoryChangesW still returns success but discards the buffer and reports lpBytesReturned = 0 (MS Learn), so this is an overflow signal, not a fatal error.
			deliverWindows(ctx, w.out, WatchEvent{Overflow: true})
		} else if names, perr := parseWindowsNotify(w.buf[:retlen]); perr != nil {
			deliverWindows(ctx, w.out, WatchEvent{Err: perr})
			return
		} else {
			for _, name := range names {
				deliverWindows(ctx, w.out, WatchEvent{Name: name})
			}
		}
		if err = w.start(); err == nil {
			retlen, err = w.wait(ctx)
		}
	}
}
func deliverWindows(ctx context.Context, out chan<- WatchEvent, ev WatchEvent) {
	select {
	case out <- ev:
	case <-ctx.Done():
	}
}
func (w *windowsWatch) start() error {
	_ = windows.ResetEvent(w.event)
	w.retlen = 0
	w.pending, w.overflow = false, false
	err := readDirectoryChanges(w.handle, &w.buf[0], uint32(len(w.buf)), true, windowsWatchMask, nil, &w.overlapped, 0)
	switch {
	case err == nil, errors.Is(err, windows.ERROR_IO_PENDING):
		w.pending = true
		return nil
	case errors.Is(err, windows.ERROR_NOTIFY_ENUM_DIR):
		w.overflow = true
		return nil
	default:
		return err
	}
}
func (w *windowsWatch) wait(ctx context.Context) (uint32, error) {
	if w.overflow {
		return 0, windows.ERROR_NOTIFY_ENUM_DIR
	}
	if w.pending {
		if ctx.Err() != nil {
			_ = windows.CancelIoEx(w.handle, &w.overlapped)
		}
		_, werr := windows.WaitForSingleObject(w.event, windows.INFINITE)
		if werr == nil {
			werr = getOverlappedResult(w.handle, &w.overlapped, &w.retlen, true)
		}
		if werr != nil {
			return 0, werr
		}
	}
	if w.retlen > uint32(len(w.buf)) {
		return 0, errors.New("watch buffer length overflow")
	}
	return w.retlen, nil
}
func parseWindowsNotify(buf []byte) ([]string, error) {
	var names []string
	for off := 0; ; {
		if off+fileNotifyHeaderSize > len(buf) {
			return nil, errors.New("malformed file notify buffer")
		}
		next := binary.LittleEndian.Uint32(buf[off:])
		nameLen := binary.LittleEndian.Uint32(buf[off+8:])
		if nameLen%2 != 0 || uint64(nameLen) > uint64(len(buf)-off-fileNotifyHeaderSize) {
			return nil, errors.New("malformed file notify name length")
		}
		raw := buf[off+fileNotifyHeaderSize : off+fileNotifyHeaderSize+int(nameLen)]
		u16 := make([]uint16, nameLen/2)
		for i := range u16 {
			u16[i] = binary.LittleEndian.Uint16(raw[2*i:])
		}
		names = append(names, windows.UTF16ToString(u16))
		if next == 0 {
			return names, nil
		}
		if next < fileNotifyHeaderSize+nameLen || uint64(next) > uint64(len(buf)-off-fileNotifyHeaderSize) {
			return nil, errors.New("malformed file notify offset")
		}
		off += int(next)
	}
}
