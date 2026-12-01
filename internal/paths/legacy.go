package paths

// T-0256: the pre-T-0249 global store location. Before T-0249 a project
// without a tickets dir wrote into os.UserConfigDir()/tickets; since then the
// built-in general store lives in os.UserConfigDir()/ticket/tickets. The old
// directory is never resolved to — the four resolution tiers (paths.go,
// resolve_store.go) are untouched — so this file only NAMES it, which is what
// the diagnostics hint and `ticket stores migrate` need.

import (
	"fmt"
	"path/filepath"
)

// LegacyStoreDir returns the pre-T-0249 store location:
// os.UserConfigDir()/tickets. An os.UserConfigDir failure is reported as
// ErrRegistryUnavailable, exactly like GeneralStoreDir.
func LegacyStoreDir() (string, error) {
	dir, err := userConfigDir()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrRegistryUnavailable, err)
	}
	return filepath.Join(dir, dirName), nil
}

// LegacyStoreFound reports the legacy store path and whether it exists as a
// real directory that differs from the general store. It is one Lstat (via
// IsRealDir, so a symlink or a regular file counts as "not found") and never
// a scan: the diagnostics hint must stay cheap, must not read a single ticket
// and must not change any exit code. An unavailable os.UserConfigDir is
// "not found" here as well — the caller's own path already reports it.
func LegacyStoreFound() (string, bool) {
	leg, err := LegacyStoreDir()
	if err != nil {
		return "", false
	}
	ok, err := IsRealDir(leg)
	if err != nil || !ok {
		return "", false
	}
	gen, err := GeneralStoreDir()
	if err != nil || sameDir(leg, gen) {
		return "", false
	}
	return leg, true
}
