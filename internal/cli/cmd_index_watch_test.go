package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"ticket/internal/index"
)

type syncWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (w *syncWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func (w *syncWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}
func watchEnv(dir string) map[string]string {
	return map[string]string{"TICKETS_DIR": dir, "TICKET_LANG": "en", "USER": "tester"}
}
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}
func withWatchContext(t *testing.T) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	prev := watchContext
	watchContext = func() (context.Context, context.CancelFunc) { return ctx, cancel }
	t.Cleanup(func() { watchContext = prev; cancel() })
	return ctx, cancel
}

func TestWatch_EventUpdatesSearchWithoutRebuild(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skipf("watch is supported on linux and windows only; GOOS=%s", runtime.GOOS)
	}
	dir := resolvedTempDir(t)
	path := newTicketPath(t, dir, "en", "Watch ticket")
	idx := filepath.Join(dir, index.IndexName)
	if err := os.Remove(idx); err != nil {
		t.Fatal(err)
	}
	_, cancel := withWatchContext(t)
	var out, errb syncWriter
	var rc int
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); rc = Run([]string{"index", "watch"}, watchEnv(dir), &out, &errb) }()
	t.Cleanup(func() { cancel(); wg.Wait() })
	waitFor(t, "initial index", func() bool { _, err := os.Stat(idx); return err == nil })
	before, _, err := index.Inspect(dir)
	if err != nil || before.State != index.StateOK {
		t.Fatalf("inspect before = %+v, %v", before, err)
	}
	rewriteTicket(t, path, func(s string) string { return strings.Replace(s, "Watch ticket", "Updated needle", 1) })
	waitFor(t, "watch event", func() bool {
		st, _, err := index.Inspect(dir)
		return err == nil && strings.Contains(errb.String(), `updated: "T-0001-open.md"`) &&
			st.Built.After(before.Built) && st.Pending == 0
	})
	sum := shaFile(t, idx)
	so, _, code := runDeleteCLI(t, dir, "en", "search", "needle")
	if code != 0 || !strings.Contains(so, "Updated needle") {
		t.Fatalf("search = %d %q", code, so)
	}
	if shaFile(t, idx) != sum {
		t.Fatal("search rewrote the index")
	}
	cancel()
	wg.Wait()
	if rc != 0 || out.String() != "" {
		t.Fatalf("watch = %d stdout=%q stderr=%q", rc, out.String(), errb.String())
	}
}

func withWatchCallback(t *testing.T, upd index.WatchUpdate) {
	t.Helper()
	prev := runIndexWatch
	runIndexWatch = func(_ context.Context, _ string, _ time.Duration, fn func(index.WatchUpdate)) error {
		fn(upd)
		return nil
	}
	t.Cleanup(func() { runIndexWatch = prev })
}

func TestWatch_EventStreamsAndReasons(t *testing.T) {
	dir := resolvedTempDir(t)
	u := index.WatchUpdate{Reason: index.WatchFileEvent, Name: "T-0001-open.md"}
	cases := []struct {
		lang string
		upd  index.WatchUpdate
		want string
	}{
		{"en", u, "ticket: watch: updated: \"T-0001-open.md\"\n"},
		{"ru", u, "ticket: watch: обновлено: \"T-0001-open.md\"\n"},
		{"en", index.WatchUpdate{Reason: index.WatchOverflow}, "ticket: watch: queue overflow; full rescan\n"},
		{"ru", index.WatchUpdate{Reason: index.WatchOverflow}, "ticket: watch: переполнение очереди; полное пересканирование\n"},
		{"en", index.WatchUpdate{Reason: index.WatchPeriodic}, "ticket: watch: periodic rescan\n"},
	}
	for _, c := range cases {
		t.Run(c.lang+"/"+c.want, func(t *testing.T) {
			withWatchCallback(t, c.upd)
			var out, errb bytes.Buffer
			code := Run([]string{"index", "watch"}, map[string]string{"TICKETS_DIR": dir, "TICKET_LANG": c.lang}, &out, &errb)
			if code != 0 || out.Len() != 0 || errb.String() != c.want {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, out.String(), errb.String())
			}
		})
	}
	readOnly := index.WatchUpdate{Reason: index.WatchFileEvent, Name: "T-0001-open.md", Result: index.SyncResult{ReadOnly: true}}
	extra := []struct {
		upd  index.WatchUpdate
		want string
	}{
		{readOnly, "ticket: watch: updated: \"T-0001-open.md\"\n"},
		{index.WatchUpdate{Reason: index.WatchOverflow, Result: index.SyncResult{WriteErr: errors.New("boom"), Build: index.BuildResult{Warnings: []index.Warning{{Name: "T-0002-open.md", Reason: "not-readable"}}}}}, "ticket: watch: queue overflow; full rescan\nticket: T-0002-open.md\nticket: watch: cannot update index: boom\n"},
		{index.WatchUpdate{Reason: index.WatchOverflow, Result: index.SyncResult{DirectScan: true}}, "ticket: watch: queue overflow; full rescan\nticket: watch: index unavailable; periodic rescan remains active\n"},
	}
	for _, c := range extra {
		withWatchCallback(t, c.upd)
		var out, errb bytes.Buffer
		code := Run([]string{"index", "watch"}, map[string]string{"TICKETS_DIR": dir, "TICKET_LANG": "en"}, &out, &errb)
		if code != 0 || out.Len() != 0 || errb.String() != c.want {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, out.String(), errb.String())
		}
	}
}

func TestWatch_SubscribeFailureAndArgs(t *testing.T) {
	dir := resolvedTempDir(t)
	prev := runIndexWatch
	runIndexWatch = func(ctx context.Context, dir string, iv time.Duration, fn func(index.WatchUpdate)) error {
		return errors.New("boom")
	}
	t.Cleanup(func() { runIndexWatch = prev })
	var out, errb bytes.Buffer
	code := Run([]string{"index", "watch"}, watchEnv(dir), &out, &errb)
	if code != 1 || out.Len() != 0 || errb.String() != "ticket: watch: cannot subscribe to index events: boom\n" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out.String(), errb.String())
	}
	out.Reset()
	errb.Reset()
	code = Run([]string{"index", "watch", "extra"}, watchEnv(dir), &out, &errb)
	if code != 1 || out.Len() != 0 || errb.String() != indexMessagesFor("en").usage+"\n" {
		t.Fatalf("extra code=%d stdout=%q stderr=%q", code, out.String(), errb.String())
	}
}

func TestWatch_PeriodicRescanAndCleanSilence(t *testing.T) {
	dir := resolvedTempDir(t)
	var gotInterval time.Duration
	prev := runIndexWatch
	runIndexWatch = func(ctx context.Context, dir string, iv time.Duration, fn func(index.WatchUpdate)) error {
		gotInterval = iv
		return nil
	}
	t.Cleanup(func() { runIndexWatch = prev })
	var out, errb bytes.Buffer
	code := Run([]string{"index", "watch"}, watchEnv(dir), &out, &errb)
	if code != 0 || gotInterval != 60*time.Second || errb.Len() != 0 || out.Len() != 0 {
		t.Fatalf("code=%d interval=%v stdout=%q stderr=%q", code, gotInterval, out.String(), errb.String())
	}
}
