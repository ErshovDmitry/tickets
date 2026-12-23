package store

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"ticket/internal/domain"
)

const (
	raceWorkers  = 4
	raceRounds   = 8
	raceReaders  = 4
	lockFilePerm = 0o600
)

func swapLockInode(path string) error {
	if err := os.Remove(path); err != nil {
		return err
	}
	return os.WriteFile(path, nil, lockFilePerm)
}

func assertTicketTransition(t *testing.T, s *Store, target, marker string) {
	t.Helper()
	want := filepath.Join(s.Dir, domain.Filename(1, domain.StatusWip))
	if target != want {
		t.Fatalf("target = %q, want %q", target, want)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, domain.Filename(1, domain.StatusOpen))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old ticket file still present: %v", err)
	}
	body, err := os.ReadFile(target)
	must(t, err)
	if !strings.Contains(string(body), marker) {
		t.Fatalf("journal entry %q missing in %s", marker, target)
	}
}

func TestLockRaced_NilAndZeroValue(t *testing.T) {
	var nilStore *Store
	if nilStore.LockRaced() {
		t.Fatal("nil Store.LockRaced() = true, want false")
	}
	if (&Store{}).LockRaced() {
		t.Fatal("zero Store.LockRaced() = true, want false")
	}
}

func TestLockRaced_IntactLock(t *testing.T) {
	s, err := New(t.TempDir())
	must(t, err)
	if s.LockRaced() {
		t.Fatal("LockRaced() = true before any mutation")
	}
	_, err = s.Create(fakeTicket(0))
	must(t, err)
	target, _, err := s.SetStatus(1, domain.StatusWip, "tester", "intact")
	must(t, err)
	if s.LockRaced() {
		t.Fatal("LockRaced() = true after intact mutation")
	}
	assertTicketTransition(t, s, target, "intact")
}

func TestLockRaced_SwappedLockStillSucceeds(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot unlink an open lock file")
	}
	s, _, rec := newLoggingStore(t)
	_, err := s.Create(fakeTicket(0))
	must(t, err)
	if s.LockRaced() {
		t.Fatal("LockRaced() = true before swap")
	}
	var target string
	err = s.withLock(func() error {
		if serr := swapLockInode(s.lockPath()); serr != nil {
			return serr
		}
		var ierr error
		target, _, ierr = s.setStatusLocked(1, domain.StatusWip, "tester", "raced-a")
		return ierr
	})
	must(t, err)
	if !s.LockRaced() {
		t.Fatal("LockRaced() = false after swap during successful mutation")
	}
	assertTicketTransition(t, s, target, "raced-a")
	swapped := rec.find("store.lock.error")
	if len(swapped) != 1 || swapped[0].attrs["reason"] != "swapped" || swapped[0].attrs["path"] != s.lockPath() {
		t.Fatalf("swapped log entries = %v", swapped)
	}
}

func TestLockRaced_StickyAfterLaterCleanAndFailedMutations(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot unlink an open lock file")
	}
	s, err := New(t.TempDir())
	must(t, err)
	_, err = s.Create(fakeTicket(0))
	must(t, err)
	err = s.withLock(func() error {
		if serr := swapLockInode(s.lockPath()); serr != nil {
			return serr
		}
		_, _, ierr := s.setStatusLocked(1, domain.StatusWip, "tester", "raced-first")
		return ierr
	})
	must(t, err)
	if !s.LockRaced() {
		t.Fatal("LockRaced() = false after initial swap")
	}
	_, _, err = s.SetStatus(1, domain.StatusOpen, "tester", "clean-second")
	must(t, err)
	if !s.LockRaced() {
		t.Fatal("LockRaced() = false after later clean mutation; want sticky true")
	}
	errBoom := errors.New("later fn failed")
	err = s.withLock(func() error { return errBoom })
	if !errors.Is(err, errBoom) {
		t.Fatalf("withLock err = %v, want %v", err, errBoom)
	}
	if !s.LockRaced() {
		t.Fatal("LockRaced() = false after later failed fn; want sticky true")
	}
}

func TestLockRaced_FnErrorKeepsPriority(t *testing.T) {
	errBoom := errors.New("fn failed")
	for _, swap := range []bool{false, true} {
		t.Run(fmt.Sprint("swap=", swap), func(t *testing.T) {
			if swap && runtime.GOOS == "windows" {
				t.Skip("Windows cannot unlink an open lock file")
			}
			s, _, rec := newLoggingStore(t)
			err := s.withLock(func() error {
				if swap {
					if serr := swapLockInode(s.lockPath()); serr != nil {
						return serr
					}
				}
				return errBoom
			})
			if !errors.Is(err, errBoom) {
				t.Fatalf("withLock err = %v, want %v", err, errBoom)
			}
			if s.LockRaced() {
				t.Fatal("LockRaced() = true on failed fn")
			}
			if got := rec.find("store.lock.error"); len(got) != 0 {
				t.Fatalf("post-hoc check ran on failed fn: %v", got)
			}
		})
	}
}

func TestLockRaced_ReadOnly(t *testing.T) {
	ro, err := NewReadOnly(t.TempDir(), WithLogger(slog.New(&logRecorder{})))
	must(t, err)
	if _, _, err := ro.SetStatus(1, domain.StatusWip, "tester", ""); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("SetStatus err = %v, want ErrReadOnly", err)
	}
	if _, err := ro.Create(fakeTicket(0)); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("Create err = %v, want ErrReadOnly", err)
	}
	called := false
	if err := ro.withLock(func() error { called = true; return nil }); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("withLock err = %v, want ErrReadOnly", err)
	}
	if called || ro.LockRaced() {
		t.Fatalf("read-only store: fn called=%v, LockRaced=%v", called, ro.LockRaced())
	}
}

func TestLockRaced_ConcurrentSwapsAndReaders(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot unlink an open lock file")
	}
	s, err := New(t.TempDir())
	must(t, err)
	for i := 0; i < raceWorkers; i++ {
		_, err := s.Create(fakeTicket(0))
		must(t, err)
	}
	stop := make(chan struct{})
	var readers sync.WaitGroup
	for i := 0; i < raceReaders; i++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = s.LockRaced()
					runtime.Gosched()
				}
			}
		}()
	}
	var writers sync.WaitGroup
	errCh := make(chan error, raceWorkers*raceRounds)
	for i := 0; i < raceWorkers; i++ {
		writers.Add(1)
		go func(num int) {
			defer writers.Done()
			for round := 0; round < raceRounds; round++ {
				err := s.withLock(func() error {
					if serr := swapLockInode(s.lockPath()); serr != nil {
						return serr
					}
					_, _, ierr := s.setStatusLocked(num, domain.StatusOpen, "tester", fmt.Sprintf("swap-%d-%d", num, round))
					return ierr
				})
				if err != nil {
					errCh <- err
				}
			}
		}(i + 1)
	}
	writers.Wait()
	close(stop)
	readers.Wait()
	close(errCh)
	for err := range errCh {
		must(t, err)
	}
	if !s.LockRaced() {
		t.Fatal("LockRaced() = false after concurrent swapped mutations")
	}
	tickets, _ := s.List()
	if len(tickets) != raceWorkers {
		t.Fatalf("List() returned %d tickets, want %d", len(tickets), raceWorkers)
	}
	for num := 1; num <= raceWorkers; num++ {
		tk, err := s.Find(num)
		must(t, err)
		for round := 0; round < raceRounds; round++ {
			marker := fmt.Sprintf("swap-%d-%d", num, round)
			found := false
			for _, entry := range tk.Journal {
				if strings.Contains(entry.Comment, marker) {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("ticket %d journal missing marker %q", num, marker)
			}
		}
	}
}
