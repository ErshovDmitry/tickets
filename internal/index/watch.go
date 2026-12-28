package index

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"
)

type WatchEvent struct {
	Name     string
	Overflow bool
	Err      error
}

type WatchReason uint8

const (
	WatchFileEvent WatchReason = iota
	WatchOverflow
	WatchPeriodic
)

type WatchUpdate struct {
	Reason WatchReason
	Name   string
	Result SyncResult
}

// WHY: replaceable seams keep the watch loop testable without a real filesystem watcher.
var (
	watchEvents = platformWatchEvents
	watchSync   = Sync
)

func Watch(ctx context.Context, dir string, interval time.Duration, notify func(WatchUpdate)) error {
	if interval <= 0 {
		return errors.New("watch interval must be positive")
	}
	events, err := watchEvents(ctx, dir)
	if err != nil {
		return err
	}
	watchSync(dir, true)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-events:
			if !ok {
				if ctx.Err() != nil {
					return nil
				}
				return errors.New("watch event source stopped")
			}
			if err := handleWatchEvent(dir, ev, notify); err != nil {
				return err
			}
		case <-ticker.C:
			handleWatchTick(dir, notify)
		}
	}
}

func handleWatchEvent(dir string, ev WatchEvent, notify func(WatchUpdate)) error {
	if ev.Err != nil {
		return ev.Err
	}
	if !ev.Overflow && ignoredWatchName(ev.Name) {
		return nil
	}
	res := watchSync(dir, true)
	reason := WatchFileEvent
	if ev.Overflow {
		reason = WatchOverflow
	}
	notify(WatchUpdate{Reason: reason, Name: ev.Name, Result: res})
	return nil
}

func handleWatchTick(dir string, notify func(WatchUpdate)) {
	res := watchSync(dir, true)
	if res.Build.Pending > 0 {
		notify(WatchUpdate{Reason: WatchPeriodic, Result: res})
	}
}

// WHY: Sync's writability probe writes this file in dir (internal/store/probe.go); feeding its events back would make Sync retrigger itself forever.
const probeFilePrefix = ".write-probe."

func ignoredWatchName(name string) bool {
	base := filepath.Base(name)
	return base == IndexName || strings.HasPrefix(base, IndexName+".tmp-") || strings.HasPrefix(base, probeFilePrefix)
}
