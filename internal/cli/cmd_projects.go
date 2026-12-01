package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"ticket/internal/domain"
	"ticket/internal/paths"
	"ticket/internal/store"
)

// storeEntry is one inventory row: the built-in general store or a
// registry entry (plan §2: general first, then registry JSON order).
type storeEntry struct {
	name        string
	path        string
	description string
	general     bool
}

// cmdProjects prints the project inventory table (plan §4): general first,
// then the registry in JSON order; missing/stale entries are reported,
// never hidden, and the exit stays 0. A broken registry or an
// os.UserConfigDir failure is a localized exit 1; extra arguments are a
// usage error handled by the Run routing.
func cmdProjects(lang domain.Lang, stdout, stderr io.Writer) int {
	entries, code := inventoryEntries(lang, stderr)
	if entries == nil {
		return code
	}
	printStoreTable(lang, stdout, stderr, entries)
	printLegacyStoreHint(lang, stderr)
	return exitOK
}

// inventoryEntries loads the registry and prepends the built-in general
// store. A load failure prints the localized diagnostic and reports
// exitError with a nil slice.
func inventoryEntries(lang domain.Lang, stderr io.Writer) ([]storeEntry, int) {
	reg, err := paths.LoadRegistry()
	if err != nil {
		fmt.Fprintln(stderr, registryLoadError(lang, err))
		return nil, exitError
	}
	general, err := paths.GeneralStoreDir()
	if err != nil {
		fmt.Fprintln(stderr, registryLoadError(lang, err))
		return nil, exitError
	}
	entries := make([]storeEntry, 0, len(reg.Projects)+1)
	entries = append(entries, storeEntry{name: paths.GeneralProjectName, path: general, general: true})
	for _, p := range reg.Projects {
		entries = append(entries, storeEntry{name: p.Name, path: p.Path, description: p.Description})
	}
	return entries, exitOK
}

// registryLoadError localizes a registry load failure (plan §2): an
// os.UserConfigDir failure is reported as such; a typed paths.RegistryError
// maps to its specific localized message (no internal "paths:" prefix, the
// config path named at most once); any other failure falls back to the
// generic unreadable-registry report.
func registryLoadError(lang domain.Lang, err error) string {
	if errors.Is(err, paths.ErrRegistryUnavailable) {
		return domain.ErrUserConfigDir(lang, err)
	}
	if re, ok := errors.AsType[*paths.RegistryError](err); ok {
		switch re.Kind {
		case paths.ErrRegistryBadVersion:
			return domain.ErrRegistryBadVersion(lang, re.Version)
		case paths.ErrRegistryProjectsMissing:
			return domain.ErrRegistryProjectsMissing(lang)
		case paths.ErrRegistryProjectsNull:
			return domain.ErrRegistryProjectsNull(lang)
		case paths.ErrRegistryProjectsNotArray:
			return domain.ErrRegistryProjectsNotArray(lang)
		case paths.ErrRegistryUnknownField:
			return domain.ErrRegistryUnknownField(lang, re.Field)
		case paths.ErrRegistryTrailingJSON:
			return domain.ErrRegistryTrailingJSON(lang)
		case paths.ErrRegistryInvalidName:
			return domain.ErrRegistryInvalidName(lang, re.Name)
		case paths.ErrRegistryNameNewline:
			return domain.ErrRegistryNameNewline(lang, re.Name)
		case paths.ErrRegistryReservedName:
			return domain.ErrRegistryReservedName(lang, re.Name)
		case paths.ErrRegistryDuplicateName:
			return domain.ErrRegistryDuplicateName(lang, re.Name)
		case paths.ErrRegistryDuplicatePath:
			return domain.ErrRegistryDuplicatePath(lang, re.Path)
		case paths.ErrRegistryPathRelative:
			return domain.ErrRegistryPathRelative(lang, re.Path)
		case paths.ErrRegistryDescriptionNewline:
			return domain.ErrRegistryDescriptionNewline(lang, re.Desc)
		case paths.ErrRegistryRead:
			// CR5: re.Cause is usually an *os.PathError embedding the config
			// path; strip it to the bare errno so the message (which already
			// names re.Path) renders the path exactly once.
			cause := re.Cause
			if pe, ok := errors.AsType[*os.PathError](cause); ok {
				cause = pe.Err
			}
			return domain.ErrRegistryRead(lang, re.Path, cause)
		}
		// Unclassified decode failure (e.g. malformed JSON): the generic
		// report with the bare reason, not the internal wrap text.
		return registryReadFallback(lang, errors.New(re.Error()))
	}
	return registryReadFallback(lang, err)
}

// registryReadFallback renders the generic unreadable-registry report,
// naming the config path once.
func registryReadFallback(lang domain.Lang, cause error) string {
	path, perr := paths.RegistryPath()
	if perr != nil {
		return domain.ErrUserConfigDir(lang, perr)
	}
	return domain.ErrRegistryRead(lang, path, cause)
}

// printStoreTable renders the inventory: one header line, then one row per
// entry. exists=no covers a missing or non-directory path (the ticket
// count is "-" for those). stale=yes plus the moved/deleted diagnostic
// apply to registry entries only: the built-in general store legitimately
// does not exist before init (plan §2).
func printStoreTable(lang domain.Lang, stdout, stderr io.Writer, entries []storeEntry) {
	fmt.Fprintln(stdout, strings.Join([]string{
		domain.HdrProject(lang), domain.HdrPath(lang), domain.HdrExists(lang),
		domain.HdrTickets(lang), domain.HdrStale(lang), domain.HdrDescription(lang),
	}, " "))
	for _, e := range entries {
		exists, count := probeStore(e.path, stderr)
		stale := !exists && !e.general
		if stale {
			fmt.Fprintln(stderr, domain.WarnProjectStale(lang, e.name, e.path))
		}
		fmt.Fprintf(stdout, "%s %s %s %s %s %s\n", e.name, e.path, yesNo(exists), count, yesNo(stale), e.description)
	}
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// probeStore stats the store directory and, when it exists, counts the
// successfully parsed tickets across main, archive and deleted. Parse
// warnings are non-fatal diagnostics on stderr (the cmdList pattern).
func probeStore(dir string, stderr io.Writer) (bool, string) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false, "-"
	}
	st, err := store.NewReadOnly(dir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return true, "-"
	}
	count := 0
	for _, list := range []func() ([]domain.Ticket, []store.ParseWarning){st.List, st.ListArchive, st.ListDeleted} {
		tickets, warnings := list()
		for _, w := range warnings {
			fmt.Fprintf(stderr, "ticket: %s\n", w.Error())
		}
		count += len(tickets)
	}
	return true, strconv.Itoa(count)
}
