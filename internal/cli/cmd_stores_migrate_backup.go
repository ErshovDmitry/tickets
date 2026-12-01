package cli

// T-0256: the commit half of `ticket stores migrate` — moving the legacy tree
// into <config>/ticket/backups/legacy-tickets-<ts>. The normal path is ONE
// rename: a rename moves the directory entry and needs no copy, so the backup
// cannot drift from the source. The copy path exists only for a reported
// cross-device move (EXDEV / ERROR_NOT_SAME_DEVICE) and is deliberately
// paranoid — full copy, per-file sync, content verification, then the source is
// removed under the still-held lock. A transient Windows sharing error is
// retried; a lost race for the backup name (ENOTEMPTY) is not: it stops with the
// legacy store untouched.

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"ticket/internal/paths"
)

// moveLegacyStore commits the migration: the legacy directory becomes the
// backup directory. A cross-device failure falls back to the copy path; every
// other failure leaves the legacy store where it is. renamed reports whether the
// store left its old path in one rename, i.e. whether anything is still to be
// cleaned up there (the copy path leaves its lock file behind, and the caller
// drops it once the lock is released). relock takes the legacy lock again before
// the copy path deletes anything; it is nil while the caller still holds it.
func moveLegacyStore(root *os.Root, legRel, bakDirRel string, want []migrateFile, relock func() (func(), error)) (bak string, renamed bool, err error) {
	bakRel := uniqueMigratePath(root, filepath.Join(bakDirRel, migrateBackupPrefix+time.Now().UTC().Format(migrateBackupStamp)))
	bak = filepath.Join(root.Name(), bakRel)
	if err := migrateRenameFn(root, legRel, bakRel); err == nil {
		// The rename carried the legacy mode over; the backup holds ticket
		// bodies, so it is narrowed to the private config mode (LOCK L9).
		return bak, true, errors.Join(verifyMigrateInventory(bak, want), tightenMigrateDir(bak))
	} else if !isCrossDeviceErr(err) {
		return "", false, err
	}
	bak, err = moveLegacyCrossDevice(filepath.Join(root.Name(), legRel), bak, want, relock)
	return bak, false, err
}

// moveLegacyCrossDevice copies the legacy store to its backup when the rename
// reported a cross-device move: copy, sync, verify the CONTENT of both trees,
// then delete the source. Any failure before the deletion leaves the legacy
// store untouched, and an incomplete copy is parked under a visible .partial
// name so no later run mistakes it for a complete backup.
func moveLegacyCrossDevice(leg, bak string, want []migrateFile, relock func() (func(), error)) (string, error) {
	if err := os.MkdirAll(bak, migrateDirMode); err != nil {
		return "", err
	}
	if err := migrateCopyFn(leg, bak); err != nil {
		return "", parkIncompleteBackup(bak, err)
	}
	if err := verifyMigrateInventory(bak, want); err != nil {
		return "", parkIncompleteBackup(bak, err)
	}
	// The source may have changed while the copy ran; deleting it then would
	// destroy a ticket the backup does not hold. The legacy lock is taken again
	// first: the copy itself cannot run under it, but the deletion must
	// (LOCK L25).
	release, err := lockLegacy(leg, relock)
	if err != nil {
		return "", parkIncompleteBackup(bak, err)
	}
	defer release()
	if err := verifyMigrateInventory(leg, want); err != nil {
		return "", parkIncompleteBackup(bak, err)
	}
	if err := removeMigrateTree(leg); err != nil {
		return "", err
	}
	return bak, nil
}

// lockLegacy re-takes the legacy lock when the caller had to release it before
// the commit rename; with relock nil the lock is still held and the returned
// release does nothing.
func lockLegacy(leg string, relock func() (func(), error)) (func(), error) {
	if relock == nil {
		return func() {}, nil
	}
	release, err := relock()
	if err != nil {
		return nil, fmt.Errorf("relock %s: %w", filepath.Join(leg, migrateLockName), err)
	}
	return release, nil
}

// parkIncompleteBackup marks a partial copy so no later run mistakes it for a
// complete backup (LOCK L6). The parking failure is never dropped: it is joined
// with the cause and the leftover name is reported; a copy that cannot even be
// renamed away is removed, so the plain backup name never holds a partial tree.
func parkIncompleteBackup(bak string, cause error) error {
	parked := bak + migratePartialSuffix
	if err := os.Rename(bak, parked); err != nil {
		return errors.Join(cause, fmt.Errorf("park incomplete backup %s: %w", bak, err), os.RemoveAll(bak))
	}
	return errors.Join(cause, fmt.Errorf("incomplete backup left at %s", parked))
}

// copyMigrateTree duplicates a store tree: directories with their own modes,
// regular files with their own modes, each file synced before the directory is
// synced. A symlink or a special file is refused — the copy would follow it
// (T-0082).
func copyMigrateTree(src, dst string) error {
	srcRoot, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer func() { _ = srcRoot.Close() }()
	dstRoot, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer func() { _ = dstRoot.Close() }()
	return copyMigrateDir(srcRoot, dstRoot, ".")
}

// copyMigrateDir copies one directory level and recurses into its
// subdirectories, syncing the directory once its entries are durable.
func copyMigrateDir(srcRoot, dstRoot *os.Root, rel string) error {
	entries, err := fs.ReadDir(srcRoot.FS(), rel)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := filepath.Join(rel, e.Name())
		info, err := srcRoot.Lstat(name)
		if err != nil {
			return err
		}
		switch {
		case info.IsDir():
			if err := dstRoot.MkdirAll(name, info.Mode().Perm()); err != nil {
				return err
			}
			if err := copyMigrateDir(srcRoot, dstRoot, name); err != nil {
				return err
			}
		case info.Mode().IsRegular():
			data, err := srcRoot.ReadFile(name)
			if err != nil {
				return err
			}
			if err := writeMigrateCopy(dstRoot, name, data, info.Mode().Perm()); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s: %w", name, paths.ErrNotRealDir)
		}
	}
	return syncMigrateDir(dstRoot, rel)
}

// writeMigrateCopy writes one copied file and syncs it. O_EXCL is deliberate:
// the backup directory is fresh, so an existing name means the copy is not what
// it claims to be.
func writeMigrateCopy(root *os.Root, rel string, data []byte, mode fs.FileMode) error {
	f, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return scrubMigrateTmp(err, f, rel, root)
	}
	if err := f.Sync(); err != nil {
		return scrubMigrateTmp(err, f, rel, root)
	}
	return f.Close()
}

// removeMigrateTree empties the legacy store, leaving the lock file for last:
// the caller still holds that lock and drops the file itself once the content is
// gone (LOCK L25).
func removeMigrateTree(leg string) error {
	root, err := os.OpenRoot(leg)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() == migrateLockName {
			continue
		}
		if err := root.RemoveAll(e.Name()); err != nil {
			return err
		}
	}
	return nil
}

// verifyMigrateInventory compares a directory tree with the inventory taken
// before the writes: the same relative names with the same bytes. It is the
// guard every destructive step passes through, so a half-copied or concurrently
// edited store is never reported as migrated.
func verifyMigrateInventory(dir string, want []migrateFile) error {
	got, err := scanLegacyStore(dir)
	if err != nil {
		return err
	}
	index := make(map[string][sha256.Size]byte, len(got))
	for _, f := range got {
		index[f.rel] = f.hash
	}
	if len(got) != len(want) {
		return fmt.Errorf("%s: %d ticket(s), expected %d", dir, len(got), len(want))
	}
	for _, f := range want {
		if h, ok := index[f.rel]; !ok || h != f.hash {
			return fmt.Errorf("%s: %s differs", dir, f.rel)
		}
	}
	return nil
}

// uniqueMigratePath returns rel, or the first free -<n> variant of it, so two
// runs within the same second never share a backup directory. The lookup stays
// inside the config root.
func uniqueMigratePath(root *os.Root, rel string) string {
	candidate := rel
	for i := 2; ; i++ {
		if _, err := root.Lstat(candidate); errors.Is(err, fs.ErrNotExist) {
			return candidate
		} else if err != nil {
			return candidate
		}
		candidate = rel + "-" + strconv.Itoa(i)
	}
}

// migrateRename moves the legacy directory to its backup, retrying only the
// transient Windows sharing errors an AV scanner or indexer provokes (the store
// rename_windows.go precedent). A cross-device error and a lost race for the
// backup name are returned unchanged: the caller classifies them.
func migrateRename(root *os.Root, oldname, newname string) error {
	err := root.Rename(oldname, newname)
	delay := migrateRenameBaseDelay
	for attempt := 1; attempt < migrateRenameAttempts && isTransientMigrateErr(err); attempt++ {
		if _, statErr := root.Lstat(newname); statErr == nil {
			// The name was taken while we retried: a lost race for the backup
			// name is never retried, the run stops with the store untouched
			// (LOCK L26).
			return err
		}
		time.Sleep(delay)
		if delay < migrateRenameMaxDelay {
			delay *= 2
		}
		err = root.Rename(oldname, newname)
	}
	return err
}

// isTransientMigrateErr reports whether err is a Windows errno that the OS may
// clear by itself. The unix numbers mean something else entirely, so the
// classification is guarded by GOOS.
func isTransientMigrateErr(err error) bool {
	var errno syscall.Errno
	if runtime.GOOS != "windows" || !errors.As(err, &errno) {
		return false
	}
	return errors.Is(errno, syscall.Errno(errnoAccessDenied)) ||
		errors.Is(errno, syscall.Errno(errnoSharingViolation))
}

// isCrossDeviceErr reports whether err says the two paths live on different
// volumes. EXDEV is the unix spelling and ERROR_NOT_SAME_DEVICE the Windows one,
// so the comparison is per-OS; nothing else is ever treated as a cross-device
// move.
func isCrossDeviceErr(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	if runtime.GOOS == "windows" {
		return errors.Is(errno, syscall.Errno(errnoNotSameDevice))
	}
	return errors.Is(errno, syscall.EXDEV)
}
