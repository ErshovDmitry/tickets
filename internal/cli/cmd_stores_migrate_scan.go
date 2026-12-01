package cli

// T-0256: the read half of the inventory — which legacy entries are
// transferable tickets and why the rest stay where they are. The reason tokens
// are what makes the filter testable: a dry run prints only the tickets, so a
// misclassification would otherwise be invisible.

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"ticket/internal/domain"
	"ticket/internal/paths"
)

// Reasons a legacy entry is not transferred (the class of И-1). They are
// machine-readable tokens, like the plan actions, and the entry itself travels
// to the backup with the rest of the tree.
const (
	skipNotRegular   = "not a regular file"
	skipReservedName = "reserved device name"
	skipNotATicket   = "not a ticket file"
)

// scanLegacyStore inventories the transferable tickets of a store: the store
// root, archive/ and deleted/. Only canonical T-NNNN-<status>.md regular files
// are transferable; a subdirectory, a symlink, a temp file or the lock file
// stays where it is and travels to the backup with the tree.
func scanLegacyStore(dir string) ([]migrateFile, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	files := make([]migrateFile, 0, 8)
	for _, sub := range []string{"", legacyArchiveDir, legacyDeletedDir} {
		got, err := readLegacyDir(root, sub)
		if err != nil {
			return nil, err
		}
		files = append(files, got...)
	}
	return files, nil
}

// readLegacyDir lists one directory of a store root. An absent archive/ or
// deleted/ is not an error; a non-directory in that slot is, so a symlinked
// archive can never be migrated through (T-0082).
func readLegacyDir(root *os.Root, sub string) ([]migrateFile, error) {
	name := sub
	if name == "" {
		name = "."
	}
	info, err := root.Lstat(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && sub != "" {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s: %w", name, paths.ErrNotRealDir)
	}
	entries, err := fs.ReadDir(root.FS(), name)
	if err != nil {
		return nil, err
	}
	files := make([]migrateFile, 0, len(entries))
	for _, e := range entries {
		if legacySkipReason(e) != "" {
			continue
		}
		rel := e.Name()
		if sub != "" {
			rel = sub + "/" + rel
		}
		data, err := root.ReadFile(rel)
		if err != nil {
			return nil, err
		}
		files = append(files, migrateFile{rel: rel, hash: sha256.Sum256(data)})
	}
	return files, nil
}

// legacySkipReason reports why a legacy entry is not transferable, or "" when
// it is a ticket. The device-name check runs first because it explains the
// refusal better than "not a ticket file": Windows resolves NUL, COM1 and the
// rest to devices whatever the directory, so a store written on unix and read
// on Windows must never publish such a name.
func legacySkipReason(e fs.DirEntry) string {
	switch {
	case !e.Type().IsRegular():
		return skipNotRegular
	case isReservedMigrateName(e.Name()):
		return skipReservedName
	}
	if _, _, err := domain.ParseFilename(e.Name()); err != nil {
		return skipNotATicket
	}
	return ""
}

// isReservedMigrateName reports whether Windows treats the name as a device:
// the reserved stems are matched case-insensitively on the part before the
// first dot, with the trailing spaces Windows ignores trimmed.
func isReservedMigrateName(name string) bool {
	stem, _, _ := strings.Cut(name, ".")
	switch strings.ToUpper(strings.TrimRight(stem, " ")) {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	stem = strings.ToUpper(stem)
	if len(stem) != 4 {
		return false
	}
	prefix := stem[:3]
	if prefix != "COM" && prefix != "LPT" {
		return false
	}
	return stem[3] >= '1' && stem[3] <= '9'
}
