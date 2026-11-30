//go:build windows

package paths

import (
	"errors"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// pinRename swaps the retry primitives for one test: the clock is virtual and
// sleeps are recorded instead of performed.
func pinRename(t *testing.T, now func() time.Time) *[]time.Duration {
	t.Helper()
	prevOp, prevSleep, prevNow := renameOp, renameSleep, renameNow
	var slept []time.Duration
	renameSleep = func(d time.Duration) { slept = append(slept, d) }
	renameNow = now
	t.Cleanup(func() { renameOp, renameSleep, renameNow = prevOp, prevSleep, prevNow })
	return &slept
}

// TestRenameWithRetryRecovers pins the retry policy: transient sharing errors
// are retried and a later attempt replaces the target.
func TestRenameWithRetryRecovers(t *testing.T) {
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	pinRename(t, func() time.Time { return start })
	attempts := 0
	renameOp = func(string, string) error {
		attempts++
		if attempts < 3 {
			return &osLinkError{err: windows.ERROR_SHARING_VIOLATION}
		}
		return nil
	}
	if err := renameWithRetry("tmp", "target"); err != nil {
		t.Fatalf("renameWithRetry = %v, want success on the third attempt", err)
	}
	if attempts != 3 {
		t.Errorf("attempts = %d, want 3", attempts)
	}
}

// TestRenameWithRetryGivesUp pins the two bounds: a non-transient error is
// returned at once, and an exhausted wall-clock budget stops the loop with the
// last error.
func TestRenameWithRetryGivesUp(t *testing.T) {
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	pinRename(t, func() time.Time { return start })
	attempts := 0
	denied := &osLinkError{err: windows.ERROR_ACCESS_DENIED}
	renameOp = func(string, string) error {
		attempts++
		return denied
	}
	if err := renameWithRetry("tmp", "target"); !errors.Is(err, denied) {
		t.Fatalf("renameWithRetry = %v, want the access-denied error", err)
	}
	if attempts != renameRetryAttempts {
		t.Errorf("attempts = %d, want %d", attempts, renameRetryAttempts)
	}
	attempts = 0
	prevNow := renameNow
	t.Cleanup(func() { renameNow = prevNow })
	elapsed := start
	renameNow = func() time.Time { elapsed = elapsed.Add(2 * time.Second); return elapsed }
	if err := renameWithRetry("tmp", "target"); !errors.Is(err, denied) {
		t.Fatalf("renameWithRetry with an exhausted budget = %v, want the error", err)
	}
	if attempts != 1 {
		t.Errorf("attempts with an exhausted budget = %d, want 1", attempts)
	}
	attempts = 0
	renameOp = func(string, string) error {
		attempts++
		return errors.New("permission denied")
	}
	if err := renameWithRetry("tmp", "target"); err == nil {
		t.Fatal("renameWithRetry = nil, want a non-transient error")
	}
	if attempts != 1 {
		t.Errorf("attempts for a non-transient error = %d, want 1 (no retry)", attempts)
	}
}

// osLinkError mimics *os.LinkError: the retry classification unwraps to the
// innermost errno, exactly as os.Rename failures arrive.
type osLinkError struct{ err error }

func (e *osLinkError) Error() string { return "rename: " + e.err.Error() }
func (e *osLinkError) Unwrap() error { return e.err }
