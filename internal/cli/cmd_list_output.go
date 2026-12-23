package cli

// T-0249: the rendering half of cmd_list.go, split out so the multi-store
// mode shares the row layout. The single-store plain and JSON output stays
// byte-identical to the pre-split behaviour: the six-field DTO is unchanged
// (plan §4: a multi-store JSON would silently widen it, so multi+--json is
// refused with exit 1 instead).

import (
	"encoding/json"
	"fmt"
	"io"

	"ticket/internal/domain"
)

// listTicketDTO is the single-store JSON row: exactly six fields, RFC3339
// created, default HTML escaping. Consumers pin the shape
// (TestListJSON_Contract) — do not add fields.
type listTicketDTO struct {
	Number   int    `json:"number"`
	Status   string `json:"status"`
	Type     string `json:"type"`
	Priority string `json:"priority"`
	Title    string `json:"title"`
	Created  string `json:"created"`
}

// writeListResult renders the single-store listing: the JSON DTO array in
// JSON mode, otherwise the plain rows or the localized NoTickets line naming
// every active filter.
func writeListResult(o listOptions, output []domain.Ticket, lang domain.Lang, stdout, stderr io.Writer) int {
	if o.jsonMode {
		dtos := make([]listTicketDTO, len(output))
		for i, t := range output {
			dtos[i] = listTicketDTO{
				Number:   t.Number,
				Status:   string(t.Status),
				Type:     string(t.Type),
				Priority: string(t.Priority),
				Title:    t.Title,
				Created:  t.Created.Format("2006-01-02T15:04:05Z07:00"),
			}
		}
		enc := json.NewEncoder(withoutSanitize(stdout))
		if err := enc.Encode(dtos); err != nil {
			fmt.Fprintf(stderr, "ticket: JSON encode error: %v\n", err)
			return exitError
		}
		return exitOK
	}
	if len(output) == 0 {
		fmt.Fprintln(stdout, domain.NoTickets(lang, o.filterDescription()))
		return exitOK
	}
	writeListRows(stdout, output)
	return exitOK
}

// writeListRows prints the plain rows, with the project column when the
// output tickets carry differing projects.
func writeListRows(stdout io.Writer, output []domain.Ticket) {
	uniqueProjects := make(map[string]bool)
	for i := range output {
		uniqueProjects[output[i].Project] = true
	}
	showProjectCol := len(uniqueProjects) > 1
	for _, t := range output {
		if showProjectCol {
			fmt.Fprintf(stdout, "T-%04d  %-10s  %-7s  %s\n", t.Number, t.Project, t.Status, string(t.Type)+": "+t.Title)
		} else {
			fmt.Fprintf(stdout, "T-%04d  %-7s  %s\n", t.Number, t.Status, string(t.Type)+": "+t.Title)
		}
	}
}
