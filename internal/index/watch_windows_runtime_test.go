//go:build windows

package index

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const smallWatchBuffer = 64

func TestWatch_WindowsOverflowSmallBuffer(t *testing.T) {
	hook(t, &watchBufferSize, uint32(smallWatchBuffer))
	root := t.TempDir()
	wr(t, filepath.Join(root, "T-0000-open.md"), "# T-0000 · BUG: base\n\n- Status: open\n\n## Details\ninitialoverflowzero\n")
	ctx, cancel := context.WithCancel(context.Background())
	updates, done := make(chan WatchUpdate, 256), make(chan error, 1)
	go func() { done <- Watch(ctx, root, time.Hour, func(u WatchUpdate) { updates <- u }) }()
	stop := make(chan struct{})
	genDone := make(chan struct{})
	go func() {
		defer close(genDone)
		src := filepath.Join(root, "T-0000-open.md")
		deadline := time.Now().Add(45 * time.Second)
		for i := 0; i < 50000 && time.Now().Before(deadline); i++ {
			select {
			case <-stop:
				return
			default:
			}
			dst := filepath.Join(root, fmt.Sprintf("T-%04d-open.md", i))
			if os.Rename(src, dst) == nil {
				src = dst
			}
		}
	}()
	stopped := false
	stopGen := func() {
		if !stopped {
			stopped = true
			close(stop)
			<-genDone
		}
	}
	t.Cleanup(func() {
		stopGen()
		cancel()
		select {
		case err := <-done:
			ck(t, err == nil, "watch err %v", err)
		case <-time.After(15 * time.Second):
			t.Error("watch did not stop")
		}
	})
	overflowTimeout := time.After(60 * time.Second)
	var overflow WatchUpdate
	for overflow.Reason != WatchOverflow {
		select {
		case overflow = <-updates:
		case <-overflowTimeout:
			t.Fatal("no WatchOverflow from real ReadDirectoryChangesW small buffer")
		}
	}
	stopGen()
	ck(t, overflow.Result.Snapshot != nil && overflow.Result.State == StateOK, "overflow result %+v", overflow.Result)
	wr(t, filepath.Join(root, "T-0099-open.md"), "# T-0099 · BUG: after\n\n- Status: open\n\n## Details\nafteroverflowterm\n")
	scanDeadline := time.Now().Add(30 * time.Second)
	for {
		if snap, st, err := Load(root); err == nil && st == StateOK && snap != nil &&
			len(Search(snap.Records, BuildPostings(snap.Records), Query{Terms: []string{"afteroverflowterm"}})) > 0 {
			break
		}
		if time.Now().After(scanDeadline) {
			t.Fatal("index not refreshed after overflow rescan")
		}
		select {
		case <-updates:
		case <-time.After(50 * time.Millisecond):
		}
	}
}
