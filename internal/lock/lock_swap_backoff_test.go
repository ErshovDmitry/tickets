//go:build unix

package lock

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSwapBackoffCapAndJitter(t *testing.T) {
	prev := time.Duration(0)
	for attempt := 0; attempt <= 20; attempt++ {
		want := min(swapMaxDelay, swapBaseDelay<<attempt)
		if got := swapBackoffCap(attempt); got != want || got < prev {
			t.Errorf("swapBackoffCap(%d) = %s, want %s and non-decreasing", attempt, got, prev)
		}
		prev = want
	}
	if got := swapBackoffCap(1000); got != swapMaxDelay {
		t.Errorf("swapBackoffCap(1000) = %s, want %s (overflow guard)", got, swapMaxDelay)
	}

	oldJitter := swapJitter
	t.Cleanup(func() { swapJitter = oldJitter })
	gotN := int64(0)
	swapJitter = func(n int64) int64 { gotN = n; return n - 1 }
	for attempt := 0; attempt <= 6; attempt++ {
		wantCap := min(swapMaxDelay, swapBaseDelay<<attempt)
		if got := swapDelay(attempt); gotN != int64(wantCap) || got != wantCap-1 {
			t.Errorf("attempt %d: jitter bound %d, delay %s, want bound %d and delay %s", attempt, gotN, got, wantCap, wantCap-1)
		}
	}
	for range 500 {
		attempt := rand.IntN(10)
		capDelay := int64(swapBackoffCap(attempt))
		if n := defaultSwapJitter(capDelay); n < 0 || n >= capDelay {
			t.Fatalf("defaultSwapJitter(%d) = %d outside [0, %d)", capDelay, n, capDelay)
		}
	}
}

func TestAcquireViaTransientSwapSucceeds(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".lock")
	sleeps := stubSwapClock(t, func(n int64) int64 { return n / 2 })
	calls := 0

	open := func(p string) (*os.File, error) {
		calls++
		f, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil || calls != 1 {
			return f, err
		}
		if err := replaceLockPath(p); err != nil {
			_ = f.Close()
			return nil, err
		}
		return f, nil
	}

	lk, err := acquireVia(path, open, false)
	if err != nil || lk == nil {
		t.Fatalf("acquireVia after transient swap: lk=%v err=%v, want success", lk, err)
	}
	defer lk.Release()
	if calls != 2 || len(*sleeps) != 1 {
		t.Errorf("open calls = %d, sleeps = %d, want 2 opens and 1 sleep", calls, len(*sleeps))
	}
}

func startUniqueLockSwapper(t *testing.T, path string) {
	t.Helper()
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for n := 0; ; n++ {
			select {
			case <-stop:
				return
			default:
			}
			next := filepath.Join(filepath.Dir(path), fmt.Sprintf("swap-%d.lock", n))
			if err := os.WriteFile(next, nil, 0o600); err == nil {
				_ = os.Rename(next, path)
			}
		}
	}()
	t.Cleanup(func() { close(stop); <-done })
}

func acquireUntilSwap(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	for range 2000 {
		lk, err := AcquireLocked(path, timeout)
		if err == nil {
			_ = lk.Release()
			continue
		}
		if !errors.Is(err, ErrLockSwap) || errors.Is(err, ErrLocked) {
			t.Fatalf("AcquireLocked(%s) err = %v, want ErrLockSwap and not ErrLocked", timeout, err)
		}
		return
	}
	t.Fatalf("AcquireLocked(%s) never observed a swap in 2000 attempts", timeout)
}

func TestAcquireLockedSwapReturnsErrLockSwapFast(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".lock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	startUniqueLockSwapper(t, path)

	for _, timeout := range []time.Duration{10 * time.Second, 0} {
		start := time.Now()
		acquireUntilSwap(t, path, timeout)
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Errorf("AcquireLocked(%s) took %s, want fast return instead of timeout spin", timeout, elapsed)
		}
	}
}
