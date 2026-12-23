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

func TestAcquireViaSwapBudgetIgnoresLockWait(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".lock")
	prevBudget := swapBudget
	swapBudget = 150 * time.Millisecond
	prevNow, prevSleep, prevJitter := swapNow, swapSleep, swapJitter
	swapNow, swapSleep, swapJitter = time.Now, time.Sleep, func(int64) int64 { return 0 }
	t.Cleanup(func() {
		swapBudget = prevBudget
		swapNow, swapSleep, swapJitter = prevNow, prevSleep, prevJitter
	})

	holder, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatalf("open holder: %v", err)
	}
	if err := lockExclusive(holder); err != nil {
		t.Fatalf("holder flock: %v", err)
	}
	held := make(chan struct{})
	go func() {
		defer close(held)
		time.Sleep(300 * time.Millisecond)
		_ = unlock(holder)
		_ = holder.Close()
	}()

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
		t.Fatalf("acquireVia after blocking wait + one swap: lk=%v err=%v, want success", lk, err)
	}
	defer lk.Release()
	if calls != 2 {
		t.Errorf("open calls = %d, want 2 (one retry after the swap)", calls)
	}
	<-held
}

func TestAcquireLockedSwapReturnsErrLockSwapFast(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".lock")
	prevBudget := swapBudget
	swapBudget = 80 * time.Millisecond
	t.Cleanup(func() { swapBudget = prevBudget })

	for _, timeout := range []time.Duration{10 * time.Second, 0} {
		calls := stubAcquireTry(t, func(string, int) (*Locker, error) {
			return nil, fmt.Errorf("injected swap: %w", ErrLockSwap)
		})

		start := time.Now()
		lk, err := AcquireLocked(path, timeout)
		elapsed := time.Since(start)

		if lk != nil {
			t.Errorf("AcquireLocked(%s) returned a Locker under a permanent swap", timeout)
		}
		if !errors.Is(err, ErrLockSwap) || errors.Is(err, ErrLocked) {
			t.Fatalf("AcquireLocked(%s) err = %v, want ErrLockSwap and not ErrLocked", timeout, err)
		}
		if timeout <= 0 {
			if *calls != 1 {
				t.Errorf("AcquireLocked(%s) made %d attempts, want exactly 1", timeout, *calls)
			}
			if elapsed >= swapBudget {
				t.Errorf("AcquireLocked(%s) took %s, want one instant attempt", timeout, elapsed)
			}
			continue
		}
		if elapsed >= time.Second {
			t.Errorf("AcquireLocked(%s) took %s, want ≈ swapBudget (%s)", timeout, elapsed, swapBudget)
		}
	}
}

func TestAcquireLockedKeepsWaitingAfterTransientSwap(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".lock")
	prevBudget := swapBudget
	swapBudget = 60 * time.Millisecond
	t.Cleanup(func() { swapBudget = prevBudget })

	start := time.Now()
	contended := 5 * swapBudget
	calls := stubAcquireTry(t, func(p string, call int) (*Locker, error) {
		if call == 1 {
			return nil, fmt.Errorf("injected swap: %w", ErrLockSwap)
		}
		if time.Since(start) < contended {
			return nil, fmt.Errorf("injected contention: %w", ErrLocked)
		}
		return tryAcquire(p)
	})

	lk, err := AcquireLocked(path, 2*time.Second)
	if err != nil || lk == nil {
		t.Fatalf("AcquireLocked after one swap + contention longer than the swap window: lk=%v err=%v, want success", lk, err)
	}
	defer lk.Release()
	if *calls < 3 {
		t.Errorf("acquireTry calls = %d, want retries through the contention phase", *calls)
	}
}

func TestAcquireLockedSwapPastDeadlineReturnsErrLockSwap(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".lock")
	stubAcquireTry(t, func(string, int) (*Locker, error) {
		return nil, fmt.Errorf("injected swap: %w", ErrLockSwap)
	})

	timeout := 120 * time.Millisecond
	start := time.Now()
	lk, err := AcquireLocked(path, timeout)
	elapsed := time.Since(start)

	if lk != nil {
		t.Error("AcquireLocked returned a Locker under a permanent swap")
	}
	if !errors.Is(err, ErrLockSwap) || errors.Is(err, ErrLocked) {
		t.Fatalf("err = %v, want ErrLockSwap and not ErrLocked", err)
	}
	if elapsed < timeout || elapsed >= time.Second {
		t.Errorf("AcquireLocked took %s, want ≈ timeout %s", elapsed, timeout)
	}
}

func TestAcquireLockedContentionAfterSwapEndsInErrLocked(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".lock")
	stubAcquireTry(t, func(_ string, call int) (*Locker, error) {
		if call == 1 {
			return nil, fmt.Errorf("injected swap: %w", ErrLockSwap)
		}
		return nil, fmt.Errorf("injected contention: %w", ErrLocked)
	})

	lk, err := AcquireLocked(path, 120*time.Millisecond)
	if lk != nil {
		t.Error("AcquireLocked returned a Locker under permanent contention")
	}
	if !errors.Is(err, ErrLocked) || errors.Is(err, ErrLockSwap) {
		t.Fatalf("err = %v, want ErrLocked and not ErrLockSwap", err)
	}
}

func stubAcquireTry(t *testing.T, fn func(path string, call int) (*Locker, error)) *int {
	t.Helper()
	calls := 0
	prev := acquireTry
	acquireTry = func(path string) (*Locker, error) {
		calls++
		return fn(path, calls)
	}
	t.Cleanup(func() { acquireTry = prev })
	return &calls
}

func TestAcquireLockedRetriesTransientSwap(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".lock")
	calls := stubAcquireTry(t, func(p string, call int) (*Locker, error) {
		if call == 1 {
			return nil, fmt.Errorf("injected swap: %w", ErrLockSwap)
		}
		return tryAcquire(p)
	})

	start := time.Now()
	lk, err := AcquireLocked(path, 10*time.Second)
	elapsed := time.Since(start)

	if err != nil || lk == nil {
		t.Fatalf("AcquireLocked after one injected swap: lk=%v err=%v, want success", lk, err)
	}
	defer lk.Release()
	if *calls != 2 {
		t.Errorf("acquireTry calls = %d, want 2", *calls)
	}
	if elapsed >= time.Second {
		t.Errorf("AcquireLocked took %s, want < 1s", elapsed)
	}
}

func TestAcquireLockedPermanentSwapReturnsErrLockSwap(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".lock")
	prevBudget := swapBudget
	swapBudget = 80 * time.Millisecond
	t.Cleanup(func() { swapBudget = prevBudget })
	stubAcquireTry(t, func(string, int) (*Locker, error) {
		return nil, fmt.Errorf("injected swap: %w", ErrLockSwap)
	})

	start := time.Now()
	lk, err := AcquireLocked(path, 10*time.Second)
	elapsed := time.Since(start)

	if lk != nil {
		t.Error("AcquireLocked returned a Locker under a permanent swap")
	}
	if !errors.Is(err, ErrLockSwap) || errors.Is(err, ErrLocked) {
		t.Fatalf("err = %v, want ErrLockSwap and not ErrLocked", err)
	}
	if elapsed < swapBudget {
		t.Errorf("AcquireLocked gave up after %s, want the full swapBudget %s of retries", elapsed, swapBudget)
	}
	if elapsed >= time.Second {
		t.Errorf("AcquireLocked took %s, want ≈ swapBudget (%s)", elapsed, swapBudget)
	}
}
