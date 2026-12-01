package cli

// T-0256: the commit rename and its error classification. The rename is the
// commit point of the migration, so every failure here decides where the store
// stays: a transient Windows error is retried, a lost race for the backup name
// stops the run at once, and a cross-device error is handed to the copy path.

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"time"
)

// migrateRename moves the legacy directory to its backup, retrying only the
// transient Windows sharing errors an AV scanner or indexer provokes (the store
// rename_windows.go precedent). A cross-device error and a lost race for the
// backup name are not retried: the caller classifies them.
func migrateRename(root *os.Root, oldname, newname string) error {
	err := root.Rename(oldname, newname)
	delay := migrateRenameBaseDelay
	for attempt := 1; attempt < migrateRenameAttempts && isTransientMigrateErr(err); attempt++ {
		// The name was taken while we retried: a lost race for the backup
		// name is never retried, the run stops with the store untouched
		// (LOCK L26).
		if taken := lostBackupName(root, newname, err); taken != nil {
			return taken
		}
		time.Sleep(delay)
		if delay < migrateRenameMaxDelay {
			delay *= 2
		}
		err = root.Rename(oldname, newname)
	}
	return err
}

// backupNameTakenError reports the lost race for the backup name. The rename
// failure stays in the chain: it names what the OS reported (a sharing
// violation on Windows), while this wrapper names the cause the run actually
// stopped on, so the report does not send the user hunting a lock that is gone.
type backupNameTakenError struct {
	name string
	err  error
}

func (e *backupNameTakenError) Error() string {
	return fmt.Sprintf("backup name %s was taken by another run: %v", e.name, e.err)
}

func (e *backupNameTakenError) Unwrap() error { return e.err }

// lostBackupName wraps the transient rename error in the lost-race report when
// the backup name exists now; a free name returns nil, so the transient retry
// goes on.
func lostBackupName(root *os.Root, newname string, err error) error {
	if _, statErr := root.Lstat(newname); statErr != nil {
		return nil
	}
	return &backupNameTakenError{name: newname, err: err}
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
