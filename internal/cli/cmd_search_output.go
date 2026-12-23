package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"ticket/internal/domain"
	"ticket/internal/store"
)

type searchHitDTO struct {
	Number   int      `json:"number"`
	Status   string   `json:"status"`
	Location string   `json:"location"`
	Type     string   `json:"type"`
	Title    string   `json:"title"`
	Sections []string `json:"sections"`
	Snippet  string   `json:"snippet"`
}

func writeSearchResult(o searchOptions, hits []store.SearchHit, lang domain.Lang, stdout, stderr io.Writer) int {
	if o.jsonMode {
		dtos := make([]searchHitDTO, len(hits))
		for i, h := range hits {
			dtos[i] = searchHitDTO{
				Number:   h.Number,
				Status:   string(h.Status),
				Location: h.Location,
				Type:     string(h.Type),
				Title:    h.Title,
				Sections: h.Sections,
				Snippet:  h.Snippet,
			}
		}
		if err := json.NewEncoder(withoutSanitize(stdout)).Encode(dtos); err != nil {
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

func writeSearchHitRow(stdout io.Writer, h store.SearchHit) {
	fmt.Fprintf(stdout, "T-%04d  %-7s  %-7s  %s\n", h.Number, h.Status, h.Location, string(h.Type)+": "+h.Title)
	line := "    [" + strings.Join(h.Sections, ", ") + "]"
	if h.Snippet != "" {
		line += " " + h.Snippet
	}
	fmt.Fprintln(stdout, line)
}
