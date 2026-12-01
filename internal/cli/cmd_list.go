package cli

import (
	"fmt"
	"io"
	"strings"

	"ticket/internal/domain"
	"ticket/internal/store"
)

// cmdList implements `list [active|open|wip|done|closed|archive|deleted|all]
// [-P project] [--type BUG|OPS|TD|ENH] [--priority low|normal|high]` with the
// default filter active. The archive filter lists tickets under
// tickets/archive/ instead of the main directory, the deleted filter lists
// tickets under tickets/deleted/ (T-0189); for both, type/priority/-P still
// apply and the status filter does not. Every other mode hides deleted
// tickets — all stays main-only by design (a deleted ticket re-appears only
// through list deleted). An empty
// first argument falls back to the default (an empty first argument counts as
// unset).
// T-0040: -P flag filters by exact project name match
// (case-sensitive); unknown flags error (deliberate deviation from the
// pre-Go behaviour, for typo protection). T-0188: --type/--priority are value
// flags combining with the status and -P filters by AND; the value is ALWAYS the
// next token (even one that looks like a status or a flag), a repeated flag keeps
// the last value.
// T-0249: the parser lives in cmd_list_flags.go and the rendering in
// cmd_list_output.go; this function keeps the collect/warn/filter pipeline.
// Signature per wave-1 dispatch contract (wiki 8bd93a4e, A1).
func cmdList(st *store.Store, args []string, who, project string, lang domain.Lang, stdout, stderr io.Writer) int {
	o, ok := parseListFlags(args, lang, stderr)
	if !ok {
		return exitError
	}

	tickets, warnings := listTicketsForWant(st, o.want)

	// Parse warnings are non-fatal: list shows successfully parsed tickets and returns 0. Broken ticket files are logged to stderr but do not block shell pipelines or automation.
	logParseWarnings(st, warnings)
	for _, w := range warnings {
		fmt.Fprintf(stderr, "ticket: %s\n", w.Error())
	}
	// T-0157: list is a truthful inventory — every row is printed below,
	// duplicates included, and each duplicated number earns exactly one
	// warning line on stderr (stdout JSON stays valid, exit stays 0).
	reportDuplicates(st, lang, stderr)
	// Filter and collect output tickets
	var output []domain.Ticket
	for i := range tickets {
		if o.match(tickets[i]) {
			output = append(output, tickets[i])
		}
	}
	return writeListResult(o, output, lang, stdout, stderr)
}

// reportDuplicates warns once per ticket number owned by more than one
// file (T-0157). The store inventory is a listing aid, never fatal: a
// scan failure is logged and produces no warnings, keeping stdout (and
// the JSON mode below) intact.
func reportDuplicates(st *store.Store, lang domain.Lang, stderr io.Writer) {
	dups, err := st.Duplicates()
	if err != nil {
		st.Logger().Error("list.duplicates.failed", "error", err)
		return
	}
	for _, c := range dups {
		fmt.Fprintln(stderr, domain.WarnAmbiguousNumber(lang, c.Number, strings.Join(c.Paths, ", ")))
	}
}

// listTicketsForWant collects the tickets of one list mode from a single
// store: archive reads tickets/archive/, deleted reads tickets/deleted/ and
// every other mode stays main-only. It is the shared dispatch of the
// single-store and multi-store list paths (T-0250); the callers keep their
// own warning rendering, which differs between the two modes.
func listTicketsForWant(st *store.Store, want string) ([]domain.Ticket, []store.ParseWarning) {
	switch want {
	case "archive":
		return st.ListArchive()
	case "deleted":
		return st.ListDeleted()
	default:
		return st.List()
	}
}

// isListFilter reports whether want is a valid list filter.
func isListFilter(want string) bool {
	switch want {
	case "active", "open", "wip", "done", "closed", "archive", "deleted", "all":
		return true
	}
	return false
}

// matchFilter applies the list filter to a ticket status.
func matchFilter(st domain.Status, want string) bool {
	switch want {
	case "all":
		return true
	case "active":
		return st == domain.StatusOpen || st == domain.StatusWip
	case "open":
		return st == domain.StatusOpen
	case "wip":
		return st == domain.StatusWip
	case "done":
		return st == domain.StatusDone
	case "closed":
		return st == domain.StatusClosed
	}
	return false
}
