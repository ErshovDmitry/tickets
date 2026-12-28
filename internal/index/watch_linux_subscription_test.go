//go:build linux

package index

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestWatch_InotifyInitialSubscription(t *testing.T) {
	t.Run("existing", func(t *testing.T) {
		root := t.TempDir()
		ck(t, os.Mkdir(filepath.Join(root, "archive"), 0o755) == nil && os.Mkdir(filepath.Join(root, "deleted"), 0o755) == nil, "mkdir")
		ctx, cancel := context.WithCancel(context.Background())
		ch, err := platformWatchEvents(ctx, root)
		ck(t, err == nil && ch != nil, "events: %v", err)
		cancel()
		select {
		case _, ok := <-ch:
			ck(t, !ok, "channel stayed open")
		case <-time.After(3 * time.Second):
			t.Fatal("channel not closed")
		}
	})
	t.Run("archive_error", func(t *testing.T) {
		sentinel := errors.New("denied")
		hook(t, &inotifyAddWatch, func(_ int, path string, _ uint32) (int, error) {
			if filepath.Base(path) == "archive" {
				return -1, sentinel
			}
			return 1, nil
		})
		root := t.TempDir()
		ck(t, os.Mkdir(filepath.Join(root, "archive"), 0o755) == nil, "mkdir")
		ch, err := platformWatchEvents(context.Background(), root)
		ck(t, ch == nil && errors.Is(err, sentinel), "got %v, %v", ch, err)
		synced := false
		hook(t, &watchSync, func(string, bool) SyncResult { synced = true; return SyncResult{} })
		werr := Watch(context.Background(), root, time.Minute, func(WatchUpdate) {})
		ck(t, !synced && errors.Is(werr, sentinel), "watch: %v synced=%v", werr, synced)
	})
}

func TestWatch_InotifyPoll(t *testing.T) {
	calls := 0
	ok := waitInotify(context.Background(), -1, func(fds []unix.PollFd, _ int) (int, error) {
		calls++
		if calls == 1 {
			return 0, unix.EINTR
		}
		fds[0].Revents = unix.POLLIN
		return 1, nil
	})
	ck(t, ok && calls == 2, "EINTR: ok=%v calls=%d", ok, calls)
	calls = 0
	ok = waitInotify(context.Background(), -1, func([]unix.PollFd, int) (int, error) {
		calls++
		return 0, errors.New("poll failed")
	})
	ck(t, !ok && calls == 1, "error: ok=%v calls=%d", ok, calls)
}
