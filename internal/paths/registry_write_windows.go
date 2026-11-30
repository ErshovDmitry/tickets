//go:build windows

// registry_write_windows.go makes the registry replacement survive the
// Windows sharing errors of a non-atomic rename (plan C2/D3).
//
// os.Rename is an atomic replace on Unix only. On Windows it is
// MoveFileEx(MOVEFILE_REPLACE_EXISTING), which fails with ERROR_ACCESS_DENIED
// while another process holds the target open without FILE_SHARE_DELETE —
// typically an AV scanner or a search indexer. The retry policy below mirrors
// the store package (store/rename_windows.go) instead of importing it: paths
// is a lower layer than store, so the policy is duplicated on purpose.
package paths

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

const (
	// renameRetryAttempts is the total number of rename calls, the first
	// attempt included: the registry lock is held for the whole cycle, so the
	// loop must end even if the holder never releases the file.
	renameRetryAttempts = 10
	// renameRetryBaseDelay is the pause before the second attempt; it doubles
	// on each further attempt.
	renameRetryBaseDelay = 10 * time.Millisecond
	// renameRetryMaxDelay caps the exponential backoff.
	renameRetryMaxDelay = 500 * time.Millisecond
	// renameRetryBudget bounds the wall-clock time spent retrying. It follows
	// the Go standard library's testing.removeAll, which gives a transient
	// rename up to two seconds.
	renameRetryBudget = 2 * time.Second
)

// Swappable primitives for the retry tests. renameOp is a hook separate from
// renameFile on purpose: init installs renameWithRetry as renameFile, so
// calling renameFile here would recurse into the wrapper.
var (
	renameOp    = os.Rename
	renameSleep = time.Sleep
	renameNow   = time.Now
)

// init installs the retrying rename as the package replacement hook.
func init() {
	renameFile = renameWithRetry
}

// renameWithRetry renames oldpath to newpath, retrying only the transient
// sharing errors classified by isTransientRenameError. Any other error, an
// exhausted attempt limit or an exhausted wall-clock budget is returned
// unchanged for the caller to join with the temp cleanup. A nil result means
// the target was replaced.
func renameWithRetry(oldpath, newpath string) error {
	deadline := renameNow().Add(renameRetryBudget)
	delay := renameRetryBaseDelay
	err := renameOp(oldpath, newpath)
	for attempt := 1; attempt < renameRetryAttempts; attempt++ {
		if !isTransientRenameError(err) {
			return err
		}
		if renameNow().Add(delay).After(deadline) {
			return err
		}
		renameSleep(delay)
		delay = nextRenameDelay(delay)
		err = renameOp(oldpath, newpath)
	}
	return err
}

// nextRenameDelay doubles delay without exceeding renameRetryMaxDelay.
func nextRenameDelay(delay time.Duration) time.Duration {
	if delay >= renameRetryMaxDelay/2 {
		return renameRetryMaxDelay
	}
	return delay * 2
}

// isTransientRenameError reports whether err matches a Windows errno the OS
// may clear by itself. It mirrors isWindowsRetryable in the Go standard
// library's testing_windows.go: match only ERROR_ACCESS_DENIED and
// ERROR_SHARING_VIOLATION — errors.Is walks the unwrap chain on its own.
// Other states — including ERROR_DELETE_PENDING and ERROR_LOCK_VIOLATION —
// describe different holders and are not retried.
func isTransientRenameError(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
