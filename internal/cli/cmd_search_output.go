package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"ticket/internal/domain"
	"ticket/internal/index"
)

func writeSearchResult(o searchOptions, hits []index.Hit, lang domain.Lang, stdout, stderr io.Writer) int {
	if o.jsonMode {
		if hits == nil {
			hits = []index.Hit{}
		}
		if err := json.NewEncoder(withoutSanitize(stdout)).Encode(hits); err != nil {
			fmt.Fprintf(stderr, "ticket: JSON encode error: %v\n", err)
			return exitError
		}
		return exitOK
	}
	if len(hits) == 0 {
		fmt.Fprintln(stdout, domain.SearchNoMatches(lang))
		return exitOK
	}
	for _, h := range hits {
		writeSearchHitRow(stdout, h)
	}
	return exitOK
}

func writeSearchHitRow(stdout io.Writer, h index.Hit) {
	writeIndexHitRow(stdout, h)
}
