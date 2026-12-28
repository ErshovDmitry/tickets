//go:build windows

package index

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func drainWatch(t *testing.T, ch <-chan WatchEvent) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return
			}
			ck(t, ev.Err == nil, "cancel error event %+v", ev)
		case <-deadline:
			t.Fatal("channel not closed")
		}
	}
}
func TestWatch_WindowsEventsRecursive(t *testing.T) {
	root := t.TempDir()
	ck(t, os.Mkdir(filepath.Join(root, "archive"), 0o755) == nil, "mkdir")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := platformWatchEvents(ctx, root)
	ck(t, err == nil && ch != nil, "events: %v", err)
	ck(t, os.WriteFile(filepath.Join(root, "T-0001-a.md"), []byte("x"), 0o644) == nil, "write root")
	ck(t, os.WriteFile(filepath.Join(root, "archive", "T-0002-b.md"), []byte("x"), 0o644) == nil, "write archive")
	want := map[string]bool{"T-0001-a.md": false, filepath.Join("archive", "T-0002-b.md"): false}
	remaining, deadline := len(want), time.After(5*time.Second)
	for remaining > 0 {
		select {
		case ev, ok := <-ch:
			ck(t, ok, "channel closed before events")
			ck(t, ev.Err == nil, "event error: %v", ev.Err)
			if seen, exists := want[ev.Name]; exists && !seen {
				want[ev.Name], remaining = true, remaining-1
			}
		case <-deadline:
			t.Fatalf("missing events: %v", want)
		}
	}
	cancel()
	drainWatch(t, ch)
}
func TestWatch_WindowsOverflowInjected(t *testing.T) {
	sentinel := errors.New("stop")
	calls := 0
	hook(t, &readDirectoryChanges, func(windows.Handle, *byte, uint32, bool, uint32, *uint32, *windows.Overlapped, uintptr) error {
		calls++
		if calls == 1 {
			return windows.ERROR_NOTIFY_ENUM_DIR
		}
		return sentinel
	})
	ch, err := platformWatchEvents(context.Background(), t.TempDir())
	ck(t, err == nil && ch != nil, "events: %v", err)
	ev := <-ch
	ck(t, ev.Overflow && ev.Err == nil, "overflow event %+v", ev)
	ev, ok := <-ch
	ck(t, ok && errors.Is(ev.Err, sentinel), "error event %+v ok=%v", ev, ok)
	_, ok = <-ch
	ck(t, !ok, "channel stayed open")
}
func TestWatch_WindowsZeroLengthIsOverflow(t *testing.T) {
	sentinel := errors.New("stop")
	calls := 0
	hook(t, &readDirectoryChanges, func(_ windows.Handle, _ *byte, _ uint32, _ bool, _ uint32, _ *uint32, ov *windows.Overlapped, _ uintptr) error {
		calls++
		if calls == 1 {
			_ = windows.SetEvent(ov.HEvent)
			return nil
		}
		return sentinel
	})
	hook(t, &getOverlappedResult, func(_ windows.Handle, _ *windows.Overlapped, retlen *uint32, _ bool) error {
		*retlen = 0
		return nil
	})
	ch, err := platformWatchEvents(context.Background(), t.TempDir())
	ck(t, err == nil && ch != nil, "events: %v", err)
	ev := <-ch
	ck(t, ev.Overflow && ev.Err == nil, "zero-length overflow event %+v", ev)
	ev, ok := <-ch
	ck(t, ok && errors.Is(ev.Err, sentinel), "error event %+v ok=%v", ev, ok)
	_, ok = <-ch
	ck(t, !ok, "channel stayed open")
}
func TestWatch_WindowsSubscribeError(t *testing.T) {
	ch, err := platformWatchEvents(context.Background(), filepath.Join(t.TempDir(), "missing"))
	ck(t, ch == nil && err != nil, "missing dir: ch=%v err=%v", ch, err)
	sentinel := errors.New("subscribe failed")
	hook(t, &readDirectoryChanges, func(windows.Handle, *byte, uint32, bool, uint32, *uint32, *windows.Overlapped, uintptr) error {
		return sentinel
	})
	ch, err = platformWatchEvents(context.Background(), t.TempDir())
	ck(t, ch == nil && errors.Is(err, sentinel), "read error: ch=%v err=%v", ch, err)
}
func TestWatch_WindowsCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ch, err := platformWatchEvents(ctx, t.TempDir())
	ck(t, err == nil && ch != nil, "events: %v", err)
	cancel()
	drainWatch(t, ch)
}
