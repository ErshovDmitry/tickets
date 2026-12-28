package cli

import (
	"fmt"
	"io"

	"ticket/internal/domain"
	"ticket/internal/index"
	"ticket/internal/store"
)

// WHY: replaceable seam keeps dispatch tests independent of index.Save and
// lets them inject write failures deterministically.
var syncIndex = index.Sync

func syncIndexForCommand(st *store.Store, allowWrite bool, lang domain.Lang, stderr io.Writer) index.SyncResult {
	res := syncIndex(st.Dir, allowWrite)
	if res.ReadOnly {
		return res
	}
	switch {
	case res.WriteErr != nil:
		fmt.Fprintln(stderr, warnIndexWriteFailed(lang, res.WriteErr))
	case res.LoadErr != nil:
		fmt.Fprintln(stderr, warnIndexFallback(lang))
	}
	reportScaleWarning(lang, res, stderr)
	return res
}

func reportScaleWarning(lang domain.Lang, res index.SyncResult, stderr io.Writer) {
	if index.ExceedsScale(res.Snapshot) && !res.ReadOnly {
		fmt.Fprintln(stderr, warnScale(lang, len(res.Snapshot.Records), index.ScaleWarnThreshold))
	}
}

func postSyncIndex(cmd string, args []string, code int, nf normalizeFlags, st *store.Store, lang domain.Lang, stderr io.Writer) {
	if cmd == "index" || !shouldSyncAfter(cmd, args, code) {
		return
	}
	syncIndexForCommand(st, cmd != "normalize" || !nf.dryRun, lang, stderr)
}

func shouldSyncAfter(cmd string, args []string, code int) bool {
	if code == exitOK {
		return true
	}
	if code != exitError {
		return false
	}
	if cmd == "normalize" {
		return true
	}
	return cmd == "archive" && len(args) == 0
}

func reportIndexWarnings(st *store.Store, warnings []index.Warning, stderr io.Writer) {
	converted := make([]store.ParseWarning, 0, len(warnings))
	for _, w := range warnings {
		converted = append(converted, store.ParseWarning{Name: w.Name, Err: w.Err, Reason: w.Reason})
	}
	logParseWarnings(st, converted)
	for _, pw := range converted {
		fmt.Fprintln(stderr, "ticket: "+pw.Error())
	}
}
