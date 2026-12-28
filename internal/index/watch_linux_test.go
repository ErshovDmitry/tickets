//go:build linux

package index

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func inotifyRaw(wd int32, mask uint32, name string) []byte {
	b := make([]byte, unix.SizeofInotifyEvent+len(name))
	binary.LittleEndian.PutUint32(b[0:4], uint32(wd))
	binary.LittleEndian.PutUint32(b[4:8], mask)
	binary.LittleEndian.PutUint32(b[12:16], uint32(len(name)))
	copy(b[unix.SizeofInotifyEvent:], name)
	return b
}
func inotifyEvents(buf []byte) []WatchEvent {
	ch := make(chan WatchEvent, 16)
	parseInotify(buf, func(ev unix.InotifyEvent, name string) {
		ch <- WatchEvent{Name: name, Overflow: ev.Mask&unix.IN_Q_OVERFLOW != 0}
	})
	close(ch)
	var out []WatchEvent
	for ev := range ch {
		out = append(out, ev)
	}
	return out
}
func TestWatch_InotifyBuffer(t *testing.T) {
	trunc := inotifyRaw(1, unix.IN_MODIFY, "T-0001-open.md")[:unix.SizeofInotifyEvent+4]
	badLen := inotifyRaw(1, unix.IN_MODIFY, "")[:unix.SizeofInotifyEvent]
	binary.LittleEndian.PutUint32(badLen[12:16], ^uint32(0))
	cases := []struct {
		name string
		buf  []byte
		want []WatchEvent
	}{
		{"overflow", inotifyRaw(-1, unix.IN_Q_OVERFLOW, ""), []WatchEvent{{Overflow: true}}},
		{"short header", inotifyRaw(1, unix.IN_MODIFY, "")[:unix.SizeofInotifyEvent-1], nil},
		{"truncated name", trunc, nil},
		{"max name len", badLen, nil},
		{"two events", append(inotifyRaw(1, unix.IN_MODIFY, "a.md"), inotifyRaw(2, unix.IN_CREATE, "b.md")...), []WatchEvent{{Name: "a.md"}, {Name: "b.md"}}},
		{"trailing nuls", inotifyRaw(1, unix.IN_MODIFY, "a.md\x00\x00"), []WatchEvent{{Name: "a.md"}}},
	}
	for _, tc := range cases {
		if got := inotifyEvents(tc.buf); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
func FuzzWatch_InotifyBuffer(f *testing.F) {
	trunc := inotifyRaw(1, unix.IN_MODIFY, "T-0001-open.md")[:unix.SizeofInotifyEvent+4]
	badLen := inotifyRaw(1, unix.IN_MODIFY, "")[:unix.SizeofInotifyEvent]
	binary.LittleEndian.PutUint32(badLen[12:16], ^uint32(0))
	for _, seed := range [][]byte{inotifyRaw(-1, unix.IN_Q_OVERFLOW, ""), inotifyRaw(1, unix.IN_CREATE, "a.md\x00"), trunc, badLen, {}} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, buf []byte) {
		parseInotify(buf, func(unix.InotifyEvent, string) {})
	})
}
func TestWatch_InotifyLateDirectorySubscription(t *testing.T) {
	root := t.TempDir()
	var paths []string
	var masks []uint32
	hook(t, &inotifyAddWatch, func(_ int, path string, mask uint32) (int, error) {
		paths, masks = append(paths, path), append(masks, mask)
		return 1, nil
	})
	cases := []struct {
		name string
		mask uint32
		dir  string
		want int
	}{
		{"create archive", unix.IN_CREATE | unix.IN_ISDIR, "archive", 1},
		{"create deleted", unix.IN_CREATE | unix.IN_ISDIR, "deleted", 1},
		{"move archive", unix.IN_MOVED_TO | unix.IN_ISDIR, "archive", 1},
		{"move deleted", unix.IN_MOVED_TO | unix.IN_ISDIR, "deleted", 1},
		{"other create", unix.IN_CREATE | unix.IN_ISDIR, "other", 0},
		{"archive modify", unix.IN_MODIFY, "archive", 0},
		{"archive file create", unix.IN_CREATE, "archive", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			paths, masks = nil, nil
			out := make(chan WatchEvent, 4)
			handleInotifyEvent(context.Background(), 3, root, 7, out, unix.InotifyEvent{Wd: 7, Mask: tc.mask}, tc.dir)
			ck(t, (<-out).Name == tc.dir && len(paths) == tc.want, "paths %v", paths)
			if tc.want == 1 {
				ck(t, paths[0] == filepath.Join(root, tc.dir) && masks[0] == inotifyMask, "call %s %d", paths[0], masks[0])
			}
		})
	}
}
func waitName(t *testing.T, ch <-chan WatchUpdate, name string) {
	for timeout := time.After(3 * time.Second); ; {
		select {
		case u := <-ch:
			if u.Reason == WatchFileEvent && u.Name == name {
				return
			}
		case <-timeout:
			t.Fatalf("timeout waiting for update %q", name)
		}
	}
}
func waitLoaded(t *testing.T, root, term string) {
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		if snap, st, err := Load(root); err == nil && st == StateOK && snap != nil && len(Search(snap.Records, BuildPostings(snap.Records), Query{Terms: []string{term}})) > 0 {
			return
		}
	}
	t.Fatalf("timeout waiting for load %s", term)
}
func TestWatch_RealInotify(t *testing.T) {
	root := t.TempDir()
	wr(t, filepath.Join(root, "T-0000-open.md"), "# T-0000 · BUG: base\n\n- Status: open\n\n## Details\ninitialtermzero\n")
	ctx, cancel := context.WithCancel(context.Background())
	updates, done := make(chan WatchUpdate, 16), make(chan error, 1)
	go func() { done <- Watch(ctx, root, time.Hour, func(u WatchUpdate) { updates <- u }) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			ck(t, err == nil, "watch err %v", err)
		case <-time.After(3 * time.Second):
			t.Fatal("watch did not stop")
		}
	})
	waitLoaded(t, root, "initialtermzero")
	wr(t, filepath.Join(root, "T-0001-open.md"), "# T-0001 · BUG: base\n\n- Status: open\n\n## Details\nuniquetermone\n")
	waitName(t, updates, "T-0001-open.md")
	waitLoaded(t, root, "uniquetermone")
	ck(t, os.Mkdir(filepath.Join(root, "archive"), 0o755) == nil, "mkdir archive")
	waitName(t, updates, "archive")
	wr(t, filepath.Join(root, "archive", "T-0003-open.md"), "# T-0003 · BUG: arch\n\n- Status: open\n\n## Details\nuniquetermtwo\n")
	waitName(t, updates, "T-0003-open.md")
	waitLoaded(t, root, "uniquetermtwo")
}
