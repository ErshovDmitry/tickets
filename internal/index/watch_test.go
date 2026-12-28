package index

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

type watchRun struct {
	events  chan WatchEvent
	updates chan WatchUpdate
	calls   atomic.Int32
	cancel  context.CancelFunc
	done    chan struct{}
	err     error
}

func startWatch(t *testing.T, interval time.Duration, sync func(int) SyncResult) *watchRun {
	t.Helper()
	root := bRoot(t)
	h := &watchRun{events: make(chan WatchEvent, 8), updates: make(chan WatchUpdate, 8), done: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	hook(t, &watchEvents, func(context.Context, string) (<-chan WatchEvent, error) { return h.events, nil })
	if sync == nil {
		sync = fixedSync(0, StateOK)
	}
	hook(t, &watchSync, func(d string, w bool) SyncResult {
		if d != root || !w {
			t.Errorf("watchSync(%q, %v), want (%q, true)", d, w, root)
		}
		return sync(int(h.calls.Add(1)))
	})
	go func() {
		h.err = Watch(ctx, root, interval, func(u WatchUpdate) { h.updates <- u })
		close(h.done)
	}()
	t.Cleanup(func() { cancel(); <-h.done })
	return h
}
func fixedSync(pending int, state State) func(int) SyncResult {
	return func(int) SyncResult { return SyncResult{State: state, Build: BuildResult{Pending: pending}} }
}
func (h *watchRun) waitDone(t *testing.T) {
	t.Helper()
	select {
	case <-h.done:
	case <-time.After(5 * time.Second):
		t.Fatal("watch did not stop")
	}
}
func (h *watchRun) stop(t *testing.T) error { h.cancel(); h.waitDone(t); return h.err }
func (h *watchRun) update(t *testing.T) WatchUpdate {
	t.Helper()
	select {
	case u := <-h.updates:
		return u
	case <-time.After(5 * time.Second):
		t.Fatal("missing watch update")
		return WatchUpdate{}
	}
}
func TestWatch_EventSyncsAndNotifies(t *testing.T) {
	h := startWatch(t, time.Hour, func(n int) SyncResult {
		if n > 1 {
			return SyncResult{State: StateUnavailable, Build: BuildResult{Pending: 2}}
		}
		return SyncResult{State: StateOK}
	})
	name := filepath.Join("dir", "T-0001-open.md")
	h.events <- WatchEvent{Name: name}
	u := h.update(t)
	ck(t, u.Reason == WatchFileEvent && u.Name == name && u.Result.Build.Pending == 2, "update %+v", u)
	ck(t, h.calls.Load() == 2 && h.stop(t) == nil, "calls %d", h.calls.Load())
}
func TestWatch_IndexAndTempEventsIgnored(t *testing.T) {
	h := startWatch(t, time.Hour, fixedSync(1, StateOK))
	h.events <- WatchEvent{Name: filepath.Join("d", IndexName)}
	h.events <- WatchEvent{Name: filepath.Join("d", indexTempPrefix+"1")}
	h.events <- WatchEvent{Name: filepath.Join("d", probeFilePrefix+"123-456")}
	h.events <- WatchEvent{Name: "T-0001-open.md"}
	u := h.update(t)
	ck(t, u.Reason == WatchFileEvent && u.Name == "T-0001-open.md", "update %+v", u)
	ck(t, h.calls.Load() == 2 && h.stop(t) == nil, "calls %d", h.calls.Load())
}
func TestWatch_OverflowAlwaysNotifies(t *testing.T) {
	h := startWatch(t, time.Hour, fixedSync(0, StateCorrupt))
	h.events <- WatchEvent{Overflow: true}
	u := h.update(t)
	ck(t, u.Reason == WatchOverflow && u.Result.Build.Pending == 0 && h.calls.Load() == 2, "update %+v", u)
	ck(t, h.stop(t) == nil, "stop")
}
func TestWatch_PeriodicNotifiesOnlyWhenPending(t *testing.T) {
	h := startWatch(t, time.Millisecond, fixedSync(3, StateOK))
	u := h.update(t)
	ck(t, u.Reason == WatchPeriodic && u.Result.Build.Pending == 3 && h.stop(t) == nil, "update %+v", u)
}
func TestWatch_PeriodicSilentWhenClean(t *testing.T) {
	for _, state := range []State{StateOK, StateUnavailable} {
		h := startWatch(t, time.Millisecond, fixedSync(0, state))
		select {
		case u := <-h.updates:
			t.Fatalf("state %q unexpected update %+v", state, u)
		case <-time.After(50 * time.Millisecond):
		}
		ck(t, h.calls.Load() > 1 && h.stop(t) == nil, "state %q calls %d", state, h.calls.Load())
	}
}
func TestWatch_SubscribeErrorAndCancel(t *testing.T) {
	boom := errors.New("subscribe failed")
	hook(t, &watchEvents, func(context.Context, string) (<-chan WatchEvent, error) { return nil, boom })
	hook(t, &watchSync, func(string, bool) SyncResult { t.Fatal("sync called"); return SyncResult{} })
	err := Watch(context.Background(), bRoot(t), time.Hour, func(WatchUpdate) { t.Fatal("notified") })
	ck(t, errors.Is(err, boom), "err %v", err)
	ck(t, startWatch(t, time.Hour, nil).stop(t) == nil, "cancel error")
}
func TestWatch_ClosedSourceIsError(t *testing.T) {
	h := startWatch(t, time.Hour, nil)
	close(h.events)
	h.waitDone(t)
	ck(t, h.err != nil && h.err.Error() == "watch event source stopped", "err %v", h.err)
}
func TestWatch_RejectsNonPositiveInterval(t *testing.T) {
	for _, d := range []time.Duration{0, -time.Second} {
		hook(t, &watchEvents, func(context.Context, string) (<-chan WatchEvent, error) { t.Fatal("subscribed"); return nil, nil })
		hook(t, &watchSync, func(string, bool) SyncResult { t.Fatal("sync called"); return SyncResult{} })
		err := Watch(context.Background(), t.TempDir(), d, func(WatchUpdate) { t.Fatal("notified") })
		ck(t, err != nil && err.Error() == "watch interval must be positive", "d=%v err=%v", d, err)
	}
}
func TestWatch_SourceErrorReturned(t *testing.T) {
	sentinel := errors.New("source failed")
	h := startWatch(t, time.Hour, nil)
	h.events <- WatchEvent{Err: sentinel}
	h.waitDone(t)
	ck(t, errors.Is(h.err, sentinel), "err %v", h.err)
}
