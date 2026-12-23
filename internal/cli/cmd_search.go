package cli

import (
	"fmt"
	"io"

	"ticket/internal/domain"
	"ticket/internal/store"
)

// WHY: search stays read-only (store.NewReadOnly in dispatch) and reports warnings and truncation on stderr (T-0001).
func cmdSearch(st *store.Store, args []string, who, project string, lang domain.Lang, stdout, stderr io.Writer) int {
	o, ok := parseSearchFlags(args, lang, stderr)
	if !ok {
		return exitError
	}
	hits, warnings := st.Search(store.SearchQuery{
		Terms:    o.terms,
		Status:   o.status,
		Type:     o.typ,
		Priority: o.priority,
		Project:  o.project,
		Where:    o.where,
	})
	logParseWarnings(st, warnings)
	for _, w := range warnings {
		fmt.Fprintf(stderr, "ticket: %s\n", w.Error())
	}
	reportDuplicates(st, lang, stderr)
	total := len(hits)
	if o.limit > 0 && total > o.limit {
		fmt.Fprintln(stderr, domain.SearchTruncated(lang, o.limit, total))
		hits = hits[:o.limit]
	}
	return writeSearchResult(o, hits, lang, stdout, stderr)
}
