package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"ticket/internal/domain"
	"ticket/internal/index"
	"ticket/internal/store"
)

const watchInterval = 60 * time.Second

// WHY: replaceable seams keep watch CLI tests deterministic without real OS signals or watchers.
var (
	runIndexWatch = index.Watch
	watchContext  = func() (context.Context, context.CancelFunc) {
		return signal.NotifyContext(context.Background(), os.Interrupt)
	}
)

func indexWatch(st *store.Store, lang domain.Lang, stderr io.Writer) int {
	m := indexMessagesFor(lang)
	ctx, stop := watchContext()
	defer stop()
	if err := runIndexWatch(ctx, st.Dir, watchInterval, watchReporter(st, m, stderr)); err != nil {
		if ctx.Err() != nil {
			return exitOK
		}
		fmt.Fprintln(stderr, fmt.Sprintf(m.watchSubscribe, err))
		return exitError
	}
	return exitOK
}

func watchReporter(st *store.Store, m indexMessages, stderr io.Writer) func(index.WatchUpdate) {
	return func(u index.WatchUpdate) {
		fmt.Fprintln(stderr, watchLine(m, u))
		reportIndexWarnings(st, u.Result.Build.Warnings, stderr)
		reportWatchFailure(m, u.Result, stderr)
	}
}

func watchLine(m indexMessages, u index.WatchUpdate) string {
	switch u.Reason {
	case index.WatchFileEvent:
		return fmt.Sprintf(m.watchEvent, u.Name)
	case index.WatchOverflow:
		return m.watchOverflow
	case index.WatchPeriodic:
		return m.watchRescan
	default:
		return ""
	}
}

func reportWatchFailure(m indexMessages, res index.SyncResult, stderr io.Writer) {
	if res.ReadOnly {
		return
	}
	if res.WriteErr != nil {
		fmt.Fprintln(stderr, fmt.Sprintf(m.watchWriteFailed, res.WriteErr))
		return
	}
	if res.DirectScan {
		fmt.Fprintln(stderr, m.watchUnavailable)
	}
}
