//go:build unix

package lock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func stubSwapClock(t *testing.T, jitter func(int64) int64) (sleeps *[]time.Duration) {
	t.Helper()
	now := time.Unix(1000, 0)
	recorded := []time.Duration{}
	swapNow = func() time.Time { return now }
	swapSleep = func(d time.Duration) { recorded = append(recorded, d); now = now.Add(d) }
	swapJitter = jitter
	t.Cleanup(func() { swapNow, swapSleep, swapJitter = time.Now, time.Sleep, defaultSwapJitter })
	return &recorded
}

func replaceLockPath(p string) error {
	if err := os.Remove(p); err != nil {
		return err
	}
	return os.WriteFile(p, nil, 0o600)
}

func TestAcquireSwapRetriesGivesUpAfterSwapBudget(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".lock")
	sleeps := stubSwapClock(t, func(n int64) int64 { return n / 2 })
	calls := 0

	open := func(p string) (*os.File, error) {
		calls++
		if calls > 1000 {
			t.Fatalf("open called %d times: swap budget bound not enforced", calls)
		}
		f, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			return nil, err
		}
		if err := replaceLockPath(p); err != nil {
			_ = f.Close()
			t.Fatalf("replace lock file: %v", err)
		}
		return f, nil
	}

	lk, err := acquireVia(path, open, true)

	if lk != nil {
		t.Errorf("acquireVia returned Locker %v, want nil", lk)
	}
	if !errors.Is(err, ErrLockSwap) || errors.Is(err, ErrLocked) {
		t.Fatalf("acquireVia error = %v, want ErrLockSwap and not ErrLocked", err)
	}
	if !strings.Contains(err.Error(), "lock file keeps being replaced") || !strings.Contains(err.Error(), path) {
		t.Errorf("error %q lacks swap text or path", err)
	}
	if want := fmt.Sprintf("gave up after %d attempts", calls); !strings.Contains(err.Error(), want) {
		t.Errorf("error %q lacks %q", err, want)
	}
	if calls <= 1 || calls > 100 || len(*sleeps) != calls-1 {
		t.Errorf("open calls = %d, sleeps = %d; want bounded >1 and sleeps = calls-1", calls, len(*sleeps))
	}
	var total time.Duration
	for attempt, d := range *sleeps {
		total += d
		if maxDelay := min(swapMaxDelay, swapBaseDelay<<attempt); d < 0 || d > maxDelay {
			t.Errorf("sleep[%d] = %s, want in [0, %s]", attempt, d, maxDelay)
		}
	}
	if total != swapBudget {
		t.Errorf("total sleep = %s, want %s (budget)", total, swapBudget)
	}
}

// TestAcquireOpenErrorReturnsNilRelease pins the error branch of the
// Acquire wrapper: an open failure surfaces as an error and the release
// closure stays nil, so a caller's defer sees nothing to release.
func TestAcquireOpenErrorReturnsNilRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", ".lock")

	release, err := Acquire(path)

	if err == nil {
		t.Fatal("Acquire returned nil error for an unopenable path")
	}
	if release != nil {
		t.Error("Acquire returned non-nil release alongside an error")
	}
}
