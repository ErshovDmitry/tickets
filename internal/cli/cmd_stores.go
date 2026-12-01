package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"ticket/internal/domain"
	"ticket/internal/paths"
)

// tierNone is the tier token of an unresolved ordinary store; plan §4
// pins this exact string in the selected-store line.
const tierNone = "none"

// cmdStores prints the resolve diagnostics (plan §4): the selected-store
// line, then the general and registry inventory with exists/stale. An
// unresolved ordinary store is diagnostics (tier=none), not an error; a
// broken registry or an explicit-path failure is a localized exit 1.
func cmdStores(env map[string]string, flagDir string, lang domain.Lang, stdout, stderr io.Writer) int {
	entries, code := inventoryEntries(lang, stderr)
	if entries == nil {
		return code
	}
	cwd, _ := os.Getwd()
	res, err := paths.ResolveStore(env, cwd, flagDir)
	switch {
	case err == nil:
		if res.Warning != "" {
			printRegistryWarning(lang, stderr)
		}
		fmt.Fprintln(stdout, domain.StoresLine(lang, res.Project, res.Tier, res.Dir))
	case errors.Is(err, paths.ErrNotResolved):
		// Diagnostics, not an error (plan §4): no ordinary store resolved,
		// the inventory below still prints and the exit stays 0.
		fmt.Fprintln(stdout, domain.StoresLine(lang, "-", tierNone, "-"))
	default:
		// Explicit-path failure (-C / TICKETS_DIR pointing nowhere): the
		// pre-registry error text is user-facing and byte-exact.
		fmt.Fprintln(stderr, err)
		// A stale project is named again in localized words (spec §2),
		// after the byte-exact error line; the exit code stays 1.
		if stale, ok := errors.AsType[*paths.StaleProjectError](err); ok {
			fmt.Fprintln(stderr, domain.WarnProjectStale(lang, stale.Name, stale.Path))
		}
		return exitError
	}
	printStoreTable(lang, stdout, stderr, entries)
	printLegacyStoreHint(lang, stderr)
	return exitOK
}

// printRegistryWarning renders a Resolved.Warning (technical text, plan §3)
// as the localized broken-registry warning.
func printRegistryWarning(lang domain.Lang, stderr io.Writer) {
	path, err := paths.RegistryPath()
	if err != nil {
		fmt.Fprintln(stderr, domain.ErrUserConfigDir(lang, err))
		return
	}
	fmt.Fprintln(stderr, domain.WarnRegistryBroken(lang, path))
}
