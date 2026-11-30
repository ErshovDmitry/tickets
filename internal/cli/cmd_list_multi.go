package cli

// T-0249: the multi-store list mode (plan §4): --all-projects lists the
// built-in general store plus every registry entry, --stores a,b lists only
// the named stores in the given order. The scope flags REPLACE
// -C/TICKETS_DIR/scan (they never add the current store), so the mode is
// routed before the mandatory cwd resolve (dispatch.go). The STORE column
// carries the resolved store name (attribution), never the ticket's own
// Project field, which may differ under a custom -P.

import (
	"fmt"
	"io"
	"log/slog"
	"strings"

	"ticket/internal/domain"
	"ticket/internal/store"
)

// listScope is the parsed scope selector: --all-projects or a --stores name
// list; the two are mutually exclusive.
type listScope struct {
	allProjects bool
	storesRaw   string
	storesSet   bool
}

// listScopeRequested reports whether the list arguments carry a scope flag.
// The value of -P/--type/--priority is the next token always (T-0188), so a
// value that spells a scope flag is skipped, not routed on.
func listScopeRequested(args []string) bool {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-P", "--type", "--priority":
			i++
		case "--all-projects", "--stores":
			return true
		}
	}
	return false
}

// runListMulti implements `list [filter] ... --all-projects | --stores a,b`.
// Every usage/config/unknown-name error is reported before any output
// (exit 1, empty stdout); an unavailable store is an attributed stderr
// warning and a skip (exit 0); an empty result is the usual NoTickets line.
func runListMulti(args []string, lang domain.Lang, lg *slog.Logger, stdout, stderr io.Writer) int {
	scope, rest, ok := extractScopeFlags(args, lang, stderr)
	if !ok {
		return exitError
	}
	o, ok := parseListFlags(rest, lang, stderr)
	if !ok {
		return exitError
	}
	if o.jsonMode {
		// The six-field DTO cannot be widened silently (plan §4).
		fmt.Fprintln(stderr, domain.ErrMultiListJSON(lang))
		return exitError
	}
	entries, code := inventoryEntries(lang, stderr)
	if entries == nil {
		return code
	}
	selected, ok := selectScopeStores(entries, scope, lang, stderr)
	if !ok {
		return exitError
	}
	writeMultiList(selected, o, lang, lg, stdout, stderr)
	return exitOK
}

// extractScopeFlags removes the scope flags from the list arguments and
// validates their combination: --all-projects and --stores are mutually
// exclusive and neither may repeat. The value flags -P/--type/--priority
// keep their next-token value semantics, so their values pass through even
// when they spell a scope flag.
func extractScopeFlags(args []string, lang domain.Lang, stderr io.Writer) (listScope, []string, bool) {
	var scope listScope
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "-P", "--type", "--priority":
			rest = append(rest, a)
			if i+1 < len(args) {
				i++
				rest = append(rest, args[i])
			}
		case "--all-projects":
			if scope.allProjects {
				fmt.Fprintln(stderr, domain.ErrFlagRepeated(lang, a))
				return scope, nil, false
			}
			scope.allProjects = true
		case "--stores":
			if scope.storesSet {
				fmt.Fprintln(stderr, domain.ErrFlagRepeated(lang, a))
				return scope, nil, false
			}
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, domain.ErrFlagRequiresValue(lang, a))
				return scope, nil, false
			}
			i++
			scope.storesRaw = args[i]
			scope.storesSet = true
		default:
			rest = append(rest, a)
		}
	}
	if scope.allProjects && scope.storesSet {
		fmt.Fprintln(stderr, domain.ErrScopeFlagsConflict(lang))
		return scope, nil, false
	}
	return scope, rest, true
}

// selectScopeStores resolves the scope to inventory entries: --all-projects
// is general plus the registry in JSON order; --stores keeps the listed
// order. Empty, repeated and unknown names are errors before any output.
func selectScopeStores(entries []storeEntry, scope listScope, lang domain.Lang, stderr io.Writer) ([]storeEntry, bool) {
	if scope.allProjects {
		return entries, true
	}
	var selected []storeEntry
	seen := make(map[string]bool)
	for name := range strings.SplitSeq(scope.storesRaw, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			fmt.Fprintln(stderr, domain.ErrStoreNameEmpty(lang))
			return nil, false
		}
		if seen[name] {
			fmt.Fprintln(stderr, domain.ErrStoreNameDuplicate(lang, name))
			return nil, false
		}
		seen[name] = true
		entry, ok := findStoreEntry(entries, name)
		if !ok {
			fmt.Fprintln(stderr, domain.ErrStoreNameUnknown(lang, name))
			return nil, false
		}
		selected = append(selected, entry)
	}
	return selected, true
}

// findStoreEntry returns the inventory entry with the given exact,
// case-sensitive name.
func findStoreEntry(entries []storeEntry, name string) (storeEntry, bool) {
	for _, e := range entries {
		if e.name == name {
			return e, true
		}
	}
	return storeEntry{}, false
}

// writeMultiList prints one row per matching ticket, stores in selection
// order and store order inside each store: no global sort and no dedup (two
// stores may both own a T-0001). An unavailable store earns an attributed
// warning and is skipped; the exit stays 0.
func writeMultiList(selected []storeEntry, o listOptions, lang domain.Lang, lg *slog.Logger, stdout, stderr io.Writer) {
	type multiRow struct {
		store string
		t     domain.Ticket
	}
	var rows []multiRow
	for _, e := range selected {
		// store.NewReadOnly→validateDir already rejects a missing/not-dir
		// store with the same attributed warning; no pre-check needed.
		st, err := store.NewReadOnly(e.path, store.WithLogger(lg))
		if err != nil {
			fmt.Fprintln(stderr, domain.WarnStoreUnavailable(lang, e.name))
			continue
		}
		var tickets []domain.Ticket
		var warnings []store.ParseWarning
		switch o.want {
		case "archive":
			tickets, warnings = st.ListArchive()
		case "deleted":
			tickets, warnings = st.ListDeleted()
		default:
			tickets, warnings = st.List()
		}
		// Parse and duplicate warnings carry the store prefix in multi-mode
		// only (plan §4); single-store list keeps its byte-exact lines.
		for _, w := range warnings {
			fmt.Fprintf(stderr, "[%s] ticket: %s\n", e.name, w.Error())
		}
		reportStoreDuplicates(st, e.name, lang, stderr)
		for i := range tickets {
			if o.match(tickets[i]) {
				rows = append(rows, multiRow{e.name, tickets[i]})
			}
		}
	}
	if len(rows) == 0 {
		fmt.Fprintln(stdout, domain.NoTickets(lang, o.filterDescription()))
		return
	}
	for _, r := range rows {
		fmt.Fprintf(stdout, "T-%04d  %-10s  %-7s  %s\n", r.t.Number, r.store, r.t.Status, string(r.t.Type)+": "+r.t.Title)
	}
}

// reportStoreDuplicates is reportDuplicates with the store attribution
// prefix: duplicate warnings carry the store name in multi-mode only
// (plan §4). A scan failure is logged and produces no warnings, keeping
// stdout intact.
func reportStoreDuplicates(st *store.Store, storeName string, lang domain.Lang, stderr io.Writer) {
	dups, err := st.Duplicates()
	if err != nil {
		st.Logger().Error("list.duplicates.failed", "error", err)
		return
	}
	for _, c := range dups {
		fmt.Fprintf(stderr, "[%s] %s\n", storeName, domain.WarnAmbiguousNumber(lang, c.Number, strings.Join(c.Paths, ", ")))
	}
}
