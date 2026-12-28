package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"ticket/internal/domain"
	"ticket/internal/index"
	"ticket/internal/store"
)

// WHY: replaceable seam keeps rebuild write-failure tests deterministic.
var indexRebuildSave = index.Save

func cmdIndex(st *store.Store, args []string, who, project string, lang domain.Lang, stdout, stderr io.Writer) int {
	m := indexMessagesFor(lang)
	if len(args) == 0 {
		fmt.Fprintln(stderr, m.usage)
		return exitError
	}
	switch args[0] {
	case "rebuild":
		if len(args) != 1 {
			fmt.Fprintln(stderr, m.usage)
			return exitError
		}
		return indexRebuild(st, lang, stdout, stderr)
	case "status":
		if len(args) != 1 {
			fmt.Fprintln(stderr, m.usage)
			return exitError
		}
		return indexStatus(st, lang, stdout, stderr)
	case "dump":
		return indexDump(st, args, lang, stdout, stderr)
	case "watch":
		if len(args) != 1 {
			fmt.Fprintln(stderr, m.usage)
			return exitError
		}
		return indexWatch(st, lang, stderr)
	default:
		fmt.Fprintln(stderr, m.usage)
		return exitError
	}
}

func indexRebuild(st *store.Store, lang domain.Lang, stdout, stderr io.Writer) int {
	m := indexMessagesFor(lang)
	res := index.Build(st.Dir)
	reportIndexWarnings(st, res.Warnings, stderr)
	if err := indexRebuildSave(st.Dir, res.Snapshot, res.Sources); err != nil {
		fmt.Fprintln(stderr, fmt.Sprintf(m.rebuildWriteFailed, err))
		return exitError
	}
	fmt.Fprintln(stdout, fmt.Sprintf(m.rebuilt, len(res.Snapshot.Records)))
	return exitOK
}

func indexStatus(st *store.Store, lang domain.Lang, stdout, stderr io.Writer) int {
	m := indexMessagesFor(lang)
	status, warnings, err := index.Inspect(st.Dir)
	if err != nil {
		// store errors are self-prefixed ("store: ..."); no extra "ticket: " here.
		fmt.Fprintln(stderr, err)
		return exitError
	}
	reportIndexWarnings(st, warnings, stderr)
	built := "-"
	if !status.Built.IsZero() {
		built = status.Built.Format(time.RFC3339Nano)
	}
	fmt.Fprintf(stdout, m.state+"\n", indexStateText(lang, status.State))
	fmt.Fprintf(stdout, m.tickets+"\n", status.Tickets)
	fmt.Fprintf(stdout, m.built+"\n", built)
	fmt.Fprintf(stdout, m.format+"\n", status.FormatVersion)
	fmt.Fprintf(stdout, m.readOnly+"\n", status.ReadOnly)
	fmt.Fprintf(stdout, m.pending+"\n", status.Pending)
	fmt.Fprintf(stdout, m.unreadable+"\n", status.Unreadable)
	fmt.Fprintln(stdout, m.hint)
	return exitOK
}

func indexDump(st *store.Store, args []string, lang domain.Lang, stdout, stderr io.Writer) int {
	m := indexMessagesFor(lang)
	if len(args) > 2 || len(args) == 2 && args[1] != "--json" {
		fmt.Fprintln(stderr, m.usage)
		return exitError
	}
	jsonMode := len(args) == 2
	snap, state, err := index.Load(st.Dir)
	if state != index.StateOK || err != nil {
		snap = nil
		fmt.Fprintln(stderr, m.dumpUnavailable)
	}
	rows := index.Dump(snap)
	if jsonMode {
		if err := json.NewEncoder(withoutSanitize(stdout)).Encode(rows); err != nil {
			fmt.Fprintf(stderr, "ticket: JSON encode error: %v\n", err)
			return exitError
		}
		return exitOK
	}
	for _, h := range rows {
		writeIndexHitRow(stdout, h)
	}
	return exitOK
}

func writeIndexHitRow(w io.Writer, h index.Hit) {
	fmt.Fprintf(w, "%s  %-7s  %-7s  %s: %s\n", h.Number, h.Status, h.Where, h.Type, h.Title)
	line := "    ↳ " + strings.Join(h.Sections, ",") + ":"
	if h.Snippet != "" {
		line += " " + h.Snippet
	}
	fmt.Fprintln(w, line)
}
