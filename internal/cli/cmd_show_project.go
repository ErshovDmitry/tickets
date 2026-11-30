package cli

// T-0249: show N --project P (plan §4): the split-only --project pair
// selects the built-in general store or a registry entry, then the ordinary
// show runs against the selected store — so the command works from a foreign
// cwd and keeps --section/--json. Without --project the legacy show path is
// untouched. -P stays the filter/metadata flag and never selects a store.

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"ticket/internal/domain"
	"ticket/internal/paths"
	"ticket/internal/store"
)

// showProjectRequested reports whether the show arguments carry a --project
// selector, in the split or the refused glued form. The --section value is
// the next token always, so a value that spells --project is not a selector.
func showProjectRequested(args []string) bool {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--section":
			i++
		case args[i] == "--project" || strings.HasPrefix(args[i], "--project="):
			return true
		}
	}
	return false
}

// runShowProject implements `show N --project P`: select the store, then run
// the ordinary show against it. An unknown, stale, repeated, glued or
// value-less selector and a broken registry are exit 1 before any output; an
// in-store duplicate keeps the ordinary exit 2.
func runShowProject(args []string, lang domain.Lang, lg *slog.Logger, stdout, stderr io.Writer) int {
	name, rest, ok := extractProjectSelector(args, lang, stderr)
	if !ok {
		return exitError
	}
	dir, code := selectProjectStore(name, lang, stderr)
	if dir == "" {
		return code
	}
	st, err := store.NewReadOnly(dir, store.WithLogger(lg))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	return cmdShow(st, rest, "", "", lang, stdout, stderr)
}

// extractProjectSelector removes the split-only --project <name> pair from
// the show arguments. The glued --project=<name> form, a repeat and a
// missing value are refusals (plan §4). The --section value passes through
// untouched even when it spells --project.
func extractProjectSelector(args []string, lang domain.Lang, stderr io.Writer) (string, []string, bool) {
	var name string
	seen := false
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--section":
			rest = append(rest, a)
			if i+1 < len(args) {
				i++
				rest = append(rest, args[i])
			}
		case a == "--project":
			if seen {
				fmt.Fprintln(stderr, domain.ErrFlagRepeated(lang, a))
				return "", nil, false
			}
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, domain.ErrFlagRequiresValue(lang, a))
				return "", nil, false
			}
			i++
			name = args[i]
			seen = true
		case strings.HasPrefix(a, "--project="):
			fmt.Fprintln(stderr, domain.ErrProjectFlagGlued(lang))
			return "", nil, false
		default:
			rest = append(rest, a)
		}
	}
	return name, rest, true
}

// selectProjectStore resolves the selector to a store directory: general is
// the built-in store, any other name must be a registry entry. The registry
// is loaded first: a broken registry is a localized exit 1 for every
// selector (plan §2). A selected store whose directory is missing or not a
// directory is stale (moved/deleted), exit 1.
func selectProjectStore(name string, lang domain.Lang, stderr io.Writer) (string, int) {
	reg, err := paths.LoadRegistry()
	if err != nil {
		fmt.Fprintln(stderr, registryLoadError(lang, err))
		return "", exitError
	}
	if name == paths.GeneralProjectName {
		dir, err := paths.GeneralStoreDir()
		if err != nil {
			fmt.Fprintln(stderr, domain.ErrUserConfigDir(lang, err))
			return "", exitError
		}
		if !storeDirExists(dir) {
			fmt.Fprintln(stderr, domain.ErrProjectStale(lang, name, dir))
			return "", exitError
		}
		return dir, exitOK
	}
	for _, p := range reg.Projects {
		if p.Name != name {
			continue
		}
		if !storeDirExists(p.Path) {
			fmt.Fprintln(stderr, domain.ErrProjectStale(lang, name, p.Path))
			return "", exitError
		}
		return p.Path, exitOK
	}
	fmt.Fprintln(stderr, domain.ErrProjectUnknown(lang, name))
	return "", exitError
}

// storeDirExists reports whether path is an existing directory.
func storeDirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
