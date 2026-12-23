package lock

import (
	"errors"
	"math/rand/v2"
	"time"
)

// ErrLockSwap is reported when the lock file is repeatedly replaced between
// open and flock (T-0073): TryAcquire fails with it on a single detected swap
// and Acquire gives up with it once swapBudget is exhausted. It is distinct
// from ErrLocked so callers never mistake tampering for ordinary contention.
var ErrLockSwap = errors.New("lock: lock file keeps being replaced")

const (
	swapBaseDelay = 20 * time.Millisecond
	swapMaxDelay  = 400 * time.Millisecond
)

// WHY: a var, not a const, so tests can shrink the retry budget instead of
// waiting seconds of real time; only sequential tests may override it.
var swapBudget = 2 * time.Second

var (
	swapNow    = time.Now
	swapSleep  = time.Sleep
	swapJitter = defaultSwapJitter
)

func defaultSwapJitter(n int64) int64 {
	return rand.Int64N(n) // #nosec G404 -- backoff jitter needs no cryptographic randomness
}

func swapBackoffCap(attempt int) time.Duration {
	return min(swapBaseDelay<<min(max(attempt, 0), 30), swapMaxDelay)
}

func swapDelay(attempt int) time.Duration {
	return time.Duration(swapJitter(int64(swapBackoffCap(attempt))))
}
