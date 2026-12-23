package store

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func freezeNanoNow(t *testing.T, stamp int64) {
	t.Helper()
	orig := nanoNow
	nanoNow = func() int64 { return stamp }
	t.Cleanup(func() { nanoNow = orig })
}

func TestNextTmpStamp_FrozenClock_StrictlyIncreasing(t *testing.T) {
	const frozen = int64(1700000000000000000)
	origLast := tmpStampLast.Load()
	tmpStampLast.Store(0)
	t.Cleanup(func() { tmpStampLast.Store(origLast) })
	freezeNanoNow(t, frozen)

	last := nextTmpStamp()
	if last < frozen {
		t.Fatalf("first nextTmpStamp() = %d, want >= %d", last, frozen)
	}
	for i := 0; i < 10; i++ {
		next := nextTmpStamp()
		if next <= last {
			t.Fatalf("nextTmpStamp() = %d, want > %d", next, last)
		}
		last = next
	}

	var wg sync.WaitGroup
	results := make(chan int64, 64)
	for range 8 {
		wg.Go(func() {
			for range 8 {
				results <- nextTmpStamp()
			}
		})
	}
	wg.Wait()
	close(results)

	seen := make(map[int64]bool)
	for stamp := range results {
		if seen[stamp] {
			t.Fatalf("duplicate stamp %d", stamp)
		}
		seen[stamp] = true
	}
}

func TestWriteTmp_FrozenClock_UniqueNames(t *testing.T) {
	freezeNanoNow(t, 1700000000000000000)
	s, dir := newStore(t)

	first, err := s.writeTmp(1, "open", []byte("one"), dir)
	if err != nil {
		t.Fatalf("first writeTmp: %v", err)
	}
	second, err := s.writeTmp(1, "open", []byte("two"), dir)
	if err != nil {
		t.Fatalf("second writeTmp: %v", err)
	}
	if first == second {
		t.Fatalf("writeTmp returned identical paths %s", first)
	}
	for _, path := range []string{first, second} {
		pid, ok := tmpCreatorPID(filepath.Base(path))
		if !ok || pid != os.Getpid() {
			t.Errorf("tmpCreatorPID(%q) = (%d, %v), want (%d, true)", filepath.Base(path), pid, ok, os.Getpid())
		}
	}
}
