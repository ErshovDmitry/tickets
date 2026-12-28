package cli

import (
	"fmt"
	"io"

	"ticket/internal/domain"
	"ticket/internal/index"
	"ticket/internal/store"
)

func postSyncIndexUnlessSearch(cmd string, args []string, code int, nf normalizeFlags, st *store.Store, lang domain.Lang, stderr io.Writer) {
	if cmd != "search" {
		postSyncIndex(cmd, args, code, nf, st, lang, stderr)
	}
}

// WHY: search stays read-only (store.NewReadOnly in dispatch) and reports warnings and truncation on stderr (T-0001).
func cmdSearch(st *store.Store, args []string, who, project string, lang domain.Lang, stdout, stderr io.Writer) int {
	o, ok := parseSearchFlags(args, lang, stderr)
	if !ok {
		return exitError
	}
	synced := syncIndexForCommand(st, true, lang, stderr)
	reportIndexWarnings(st, synced.Build.Warnings, stderr)
	hits := index.Search(synced.Snapshot.Records, synced.Snapshot.Postings, index.Query{
		Terms:    o.terms,
		Type:     string(o.typ),
		Priority: string(o.priority),
		Project:  o.project,
		Status:   string(o.status),
		Where:    o.where,
	})
	reportDuplicates(st, lang, stderr)
	total := len(hits)
	if o.limit > 0 && total > o.limit {
		fmt.Fprintln(stderr, domain.SearchTruncated(lang, o.limit, total))
		hits = hits[:o.limit]
	}
	return writeSearchResult(o, hits, lang, stdout, stderr)
}
