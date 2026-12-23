package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"ticket/internal/domain"
	"ticket/internal/store"
)

// newFlags holds the parsed options of the `new` command.
type newFlags struct {
	title           string
	typ             string
	prio            string
	details         string
	who             string
	projectOverride string // -P value (T-0040)
}

// cmdNew implements `new "<кратко>" [-t T] [-p P] [-d D] [-w W] [-P PROJECT]`.
// The title must come before any flag (order inherited from the pre-Go CLI).
// lang selects the usage text language for argument errors AND the file
// format language of the created ticket (T-0036: both come from the same
// resolved lang, plan §C). Signature per wave-1 dispatch contract (wiki
// 8bd93a4e, A1).
func cmdNew(st *store.Store, args []string, who, project string, lang domain.Lang, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		printUsage(stdout, stderr, lang)
		return exitError
	}
	// Deliberate deviation from the pre-Go behaviour (T-0041): reject titles
	// starting with '-' to prevent accidental flag-as-title bugs.
	if strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(stderr, domain.ErrTitleStartsWithDash(lang))
		return exitError
	}
	f, ok := parseNewFlags(args[0], args[1:], who, lang, stderr)
	if !ok {
		return exitError
	}
	project, okProject := effectiveNewProject(f.projectOverride, project)
	if !okProject {
		fmt.Fprintln(stderr, domain.ErrEditFieldNewline(lang))
		return exitError
	}
	// Empty/whitespace-only titles are rejected before Create, matching
	// domain.Validate(Strict) ("краткое описание не может быть пустым").
	if strings.TrimSpace(f.title) == "" {
		fmt.Fprintln(stderr, domain.ErrTitleEmpty(lang))
		return exitError
	}
	// T-0075 widened by T-0021: reject everything JournalUnsafe refuses (C0
	// except TAB, DEL, C1, invalid UTF-8) with the single ErrTitleCTL message.
	if store.JournalUnsafe(f.title) {
		fmt.Fprintln(stderr, domain.ErrTitleCTL(lang))
		return exitError
	}
	typ, okType := typeByName(f.typ)
	prio, okPrio := priorityByName(f.prio)
	if !okType {
		fmt.Fprintln(stderr, domain.ErrTypeInvalid(lang))
		return exitError
	}
	if !okPrio {
		fmt.Fprintln(stderr, domain.ErrPriorityInvalid(lang))
		return exitError
	}
	// T-0124: a title may repeat the effective type prefix ("TD: x" with
	// -t TD); strip it so the H1 never doubles it. Stripping can empty the
	// title, so the empty check is repeated before Create.
	f.title = normalizeTypePrefix(f.title, f.typ)
	if strings.TrimSpace(f.title) == "" {
		fmt.Fprintln(stderr, domain.ErrTitleEmpty(lang))
		return exitError
	}
	// T-0109: the details may reference a file (`@path`) or stdin (`-`).
	// The resolution happens BEFORE the first-use check and Create, so a
	// failed read creates no ticket and no journal entry.
	details, okDetails := resolveDetails(f.details, lang, stderr)
	if !okDetails {
		return exitError
	}
	f.details = details
	// firstUse check BEFORE Create (T-0040): known projects are the union
	// of the main, archive, and deleted directories (T-0189).
	firstUse := project != "" && !knownProjects(st, stderr)[project]
	n, err := st.Create(newTicket(f, typ, prio, project, lang))
	if err != nil {
		return createError(stderr, lang, st, err)
	}
	fmt.Fprintln(stdout, filepath.Join(st.Dir, domain.Filename(n, domain.StatusOpen)))
	// Print warning to stderr if project is firstUse, exit 0 (T-0040).
	// T-0077: a second line names the destination dir — the bare warning
	// is easy to miss. st.Dir is absolute by store contract; Abs is a
	// cheap canonicalization with a fallback to the raw dir.
	if firstUse {
		fmt.Fprintln(stderr, domain.WarnNewProject(lang, project))
		dir := st.Dir
		if abs, err := filepath.Abs(st.Dir); err == nil {
			dir = abs
		}
		fmt.Fprintln(stderr, domain.WarnTicketsSavedTo(lang, dir))
	}
	return exitOK
}

func effectiveNewProject(override, project string) (string, bool) {
	if override != "" {
		project = override
	}
	// WHY: T-0034 — same rule as edit --project (T-0019); project goes into the header.
	return project, !store.JournalUnsafe(project)
}

// knownProjects collects every project name that already has a ticket in
// the main, archive, or deleted directory (T-0040 first-use check). The
// deleted scan is included so a project whose tickets all live under
// tickets/deleted/ is not reported as first-use (T-0189): the warning
// exists to catch a typo in -P, and a deleted-only project is still known.
// Parse warnings of all three scans are logged and replayed to stderr,
// matching the archive scan (never silenced, never fatal).
func knownProjects(st *store.Store, stderr io.Writer) map[string]bool {
	known := make(map[string]bool)
	add := func(tickets []domain.Ticket, warnings []store.ParseWarning) {
		logParseWarnings(st, warnings)
		for _, w := range warnings {
			fmt.Fprintf(stderr, "ticket: %s\n", w.Error())
		}
		for _, t := range tickets {
			known[t.Project] = true
		}
	}
	mainTickets, mainWarnings := st.List()
	add(mainTickets, mainWarnings)
	archiveTickets, archiveWarnings := st.ListArchive()
	add(archiveTickets, archiveWarnings)
	deletedTickets, deletedWarnings := st.ListDeleted()
	add(deletedTickets, deletedWarnings)
	return known
}

// parseNewFlags consumes `-t/-p/-d/-w/-P` value pairs left to right (as the bash era did):
// blind value consumption, unknown flag dies at once, values are
// validated after the loop. ok=false after printing the error.
func parseNewFlags(title string, flags []string, who string, lang domain.Lang, stderr io.Writer) (newFlags, bool) {
	f := newFlags{title: title, typ: "BUG", prio: "normal", who: who}
	for i := 0; i < len(flags); i++ {
		arg := flags[i]
		if !isNewFlag(arg) {
			fmt.Fprintln(stderr, domain.ErrUnknownArgument(lang, arg))
			return f, false
		}
		if i+1 >= len(flags) {
			fmt.Fprintln(stderr, domain.ErrFlagRequiresValue(lang, arg))
			return f, false
		}
		i++
		switch arg {
		case "-t":
			f.typ = flags[i]
		case "-p":
			f.prio = flags[i]
		case "-d":
			f.details = flags[i]
		case "-w":
			f.who = flags[i]
		case "-P":
			if strings.TrimSpace(flags[i]) == "" {
				fmt.Fprintln(stderr, domain.ErrFlagPRequiresNonEmpty(lang))
				return f, false
			}
			f.projectOverride = flags[i]
		}
	}
	return f, true
}

// isNewFlag reports whether arg is one of the value-taking flags of new.
func isNewFlag(arg string) bool {
	switch arg {
	case "-t", "-p", "-d", "-w", "-P":
		return true
	}
	return false
}

// normalizeTypePrefix strips leading "<typ>:" prefixes from title, repeating
// until no prefix matches. Comparison ignores case (EqualFold); only ASCII
// space and TAB directly after the colon are removed, the rest of title is
// kept byte-for-byte.
func normalizeTypePrefix(title, typ string) string {
	prefix := typ + ":"
	for {
		if len(title) < len(prefix) || !strings.EqualFold(title[:len(prefix)], prefix) {
			return title
		}
		title = strings.TrimLeft(title[len(prefix):], " 	")
	}
}

// typeByName maps a -t value to its enum constant.
func typeByName(s string) (domain.Type, bool) {
	switch s {
	case "BUG":
		return domain.TypeBUG, true
	case "OPS":
		return domain.TypeOPS, true
	case "TD":
		return domain.TypeTD, true
	case "ENH":
		return domain.TypeENH, true
	}
	return domain.TypeBUG, false
}

// priorityByName maps a -p value to its enum constant.
func priorityByName(s string) (domain.Priority, bool) {
	switch s {
	case "low":
		return domain.PriorityLow, true
	case "normal":
		return domain.PriorityNormal, true
	case "high":
		return domain.PriorityHigh, true
	}
	return domain.PriorityLow, false
}

// newTicket assembles the in-memory ticket for Create. lang becomes
// tk.Lang: RenderNewTicket renders headers, meta and the Details format
// block from that language's dictionary (T-0036). The creation journal entry
// (From==To==open, empty comment) matches §2 semantics.
func newTicket(f newFlags, typ domain.Type, prio domain.Priority, project string, lang domain.Lang) *domain.Ticket {
	now := time.Now()
	return &domain.Ticket{
		Status:   domain.StatusOpen,
		Type:     typ,
		Priority: prio,
		Title:    f.title,
		Details:  f.details,
		Who:      f.who,
		Project:  project,
		Lang:     lang,
		Created:  now,
		Journal: []domain.JournalEntry{{
			At:   now,
			From: domain.StatusOpen,
			To:   domain.StatusOpen,
			Who:  f.who,
		}},
	}
}

// createError reports a failed Create on stderr and yields exit code 1.
func createError(stderr io.Writer, lang domain.Lang, st *store.Store, err error) int {
	// WHY: `new -w` sets the author after the pre-dispatch TICKET_WHO gate, so
	// the store's refusal of a journal-unsafe value is reachable here; localize
	// it like cmdSet does instead of printing the raw "store: journal ..." line.
	if _, ok := errors.AsType[*store.ErrInvalidJournalInput](err); ok {
		fmt.Fprintln(stderr, domain.ErrJournalNewline(lang))
		return exitError
	}
	// T-0157 ahead of the collision and read-only checks: the post-write
	// verification found a foreign file with the just-issued number; the store
	// already removed our own file, so the conflict set is exactly amb.Paths.
	var amb *store.AmbiguousNumberError
	if errors.As(err, &amb) {
		return reportAmbiguous(stderr, lang, amb)
	}
	if errors.Is(err, store.ErrCollision) {
		fmt.Fprintln(stderr, domain.ErrFileAlreadyExists(lang, collisionPath(st)))
		return exitError
	}
	if errors.Is(err, store.ErrReadOnly) {
		fmt.Fprintln(stderr, domain.ErrReadOnly(lang))
		return exitError
	}
	fmt.Fprintf(stderr, "ticket: %v\n", err)
	return exitError
}

// collisionPath best-effort reconstructs the path of the file that
// blocked Create: the store does not expose the loser of the O_EXCL
// race, so the current maximum+1 candidate is reported (§6 shape).
func collisionPath(st *store.Store) string {
	tickets, _ := st.List()
	max := 0
	for i := range tickets {
		if tickets[i].Number > max {
			max = tickets[i].Number
		}
	}
	return filepath.Join(st.Dir, domain.Filename(max+1, domain.StatusOpen))
}
