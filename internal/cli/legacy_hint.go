package cli

// T-0256: the legacy-store hint. Before T-0249 the global store lived in
// os.UserConfigDir()/tickets; an installation upgraded from such a binary keeps
// that directory until it is migrated. `ticket stores` and `ticket projects`
// point at it on stderr — never on stdout, never in the inventory and never in
// an exit code: the four resolution tiers and the 0/1/2/3 contract stay exactly
// as T-0249 defined them.

import (
	"fmt"
	"io"

	"ticket/internal/domain"
	"ticket/internal/paths"
)

// printLegacyStoreHint writes one stderr line when the pre-T-0249 store still
// exists. The check is a single Lstat (paths.LegacyStoreFound), so the command
// it decorates stays as cheap as before and a store that is merely missing
// prints nothing.
func printLegacyStoreHint(lang domain.Lang, stderr io.Writer) {
	leg, found := paths.LegacyStoreFound()
	if !found {
		return
	}
	fmt.Fprintln(stderr, domain.WarnLegacyStoreFound(lang, leg))
}
