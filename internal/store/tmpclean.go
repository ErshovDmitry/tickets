package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// tmpNamePrefix and tmpNameSuffix bound the names writeTmp hands out:
	// only a name carrying BOTH is a cleanup candidate, so a foreign .tmp
	// (an editor draft, a migration artefact) is never removed.
	tmpNamePrefix = ".T-"
	tmpNameSuffix = ".md.tmp"

	// tmpOrphanAge is the age at which a .tmp whose creator the platform
	// could not vouch for is treated as orphaned. It is orders of magnitude
	// longer than a writeTmp body write (a 1 GiB comment syncs in seconds),
	// so it only ever catches what a failed liveness check could not decide.
	tmpOrphanAge = 30 * time.Minute
)

// timeNow is the clock the sweep decides by. WHY: the age rule is a boundary
// comparison, so a test can only pin it by holding the clock still.
var timeNow = time.Now

// tmpCleanup events: one warn record per sweep that removed something, and
// one per .tmp that could not be removed. Both ride the store logger (the
// existing store.read.warning route), so no stdout/stderr format and no
// dictionary key is added (T-0013).
const (
	tmpCleanupEvent       = "store.tmp.cleanup"
	tmpCleanupFailedEvent = "store.tmp.cleanup.failed"
)

// sweepOrphanTmp removes the .tmp files an interrupted writeTmp left behind
// in the store directories (the main directory, archive/ and deleted/). It
// runs once per Store construction and is best-effort by contract: an
// unreadable or unwritable directory never fails the open — the scan path
// reports it (dir-read warning) or the removal failure is logged.
func (s *Store) sweepOrphanTmp() {
	s.sweepTmpIn(s.Dir)
	for _, resolve := range []func(string) (string, error){validArchiveDir, validDeletedDir} {
		// WHY: an invalid archive/ or deleted/ path is the scan path's
		// finding (T-0078, T-0189); the sweep never re-reports it.
		if dir, err := resolve(s.Dir); err == nil && dir != "" {
			s.sweepTmpIn(dir)
		}
	}
}

// sweepTmpIn is the one-directory sweep: every .tmp of an orphaned writer is
// removed, everything else is left untouched.
func (s *Store) sweepTmpIn(dir string) {
	entries, err := readDir(dir)
	if err != nil {
		// WHY: an unreadable directory is already reported as the dir-read
		// warning by the scan path; the sweep must not duplicate or mask it.
		return
	}
	removed := 0
	for _, de := range entries {
		pid, ok := tmpCreatorPID(de.Name())
		if !ok || !s.tmpOrphaned(de, pid) {
			continue
		}
		path := filepath.Join(dir, de.Name())
		rerr := os.Remove(path)
		if errors.Is(rerr, fs.ErrNotExist) {
			// WHY: a concurrent sweep or the writer's own scrubFile won the
			// race; the artefact is gone, which is the whole goal.
			continue
		}
		if rerr != nil {
			s.Logger().Warn(tmpCleanupFailedEvent, "path", path, "error", rerr.Error())
			continue
		}
		removed++
	}
	if removed > 0 {
		s.Logger().Warn(tmpCleanupEvent, "path", dir, "removed", removed)
	}
}

// tmpOrphaned reports whether the .tmp entry a pid wrote may be removed: its
// creator is provably gone, or the platform cannot vouch for the creator and
// the file has outlived tmpOrphanAge.
func (s *Store) tmpOrphaned(de fs.DirEntry, pid int) bool {
	// WHY: a pid match is this process writing its own .tmp, and the OS may
	// also have reused our pid — neither is evidence of an orphan.
	if pid == os.Getpid() {
		return false
	}
	switch tmpCreatorStateOf(pid) {
	case creatorGone:
		return true
	case creatorAlive:
		return false
	}
	// WHY: an unprovable creator counts as alive until the file is older
	// than any plausible body write, so an active .tmp of a process the
	// platform hides from the check is never deleted.
	info, err := de.Info()
	return err == nil && timeNow().Sub(info.ModTime()) > tmpOrphanAge
}

// tmpCreatorPID extracts the creator pid from a writeTmp name,
// ".T-<NNNN>-<status>.<pid>-<nanos>.md.tmp". A name of any other shape is not
// ours and is rejected, so a foreign .tmp is never a candidate.
func tmpCreatorPID(name string) (int, bool) {
	if !strings.HasPrefix(name, tmpNamePrefix) || !strings.HasSuffix(name, tmpNameSuffix) {
		return 0, false
	}
	stem := strings.TrimSuffix(name, tmpNameSuffix)
	// WHY: the tmpNamePrefix check above guarantees a dot (".T-"), so the
	// cut below never starts at -1 and needs no guard.
	pidPart, nanosPart, ok := strings.Cut(stem[strings.LastIndexByte(stem, '.')+1:], "-")
	if !ok {
		return 0, false
	}
	pid, perr := strconv.Atoi(pidPart)
	if _, nerr := strconv.ParseInt(nanosPart, 10, 64); perr != nil || nerr != nil || pid <= 0 {
		return 0, false
	}
	return pid, true
}

// creatorState is what the platform can prove about the process that created
// a .tmp.
type creatorState int

const (
	// creatorUnknown: the platform could not answer; the caller falls back
	// to the file's age.
	creatorUnknown creatorState = iota
	// creatorAlive: the process may still be writing, so its .tmp stays.
	creatorAlive
	// creatorGone: the process no longer exists, so its .tmp is orphaned.
	creatorGone
)

// tmpCreatorStateOf is the swappable liveness probe (same hook idiom as
// readDir): the unknown verdict has no portable fixture, so a test replaces
// this value to exercise the age rule.
var tmpCreatorStateOf = tmpCreatorState

// WHY: tmpCreatorState asks the OS whether pid still runs, and no single call
// answers that on every platform. On unix os.FindProcess never fails and the
// zero signal decides: kill(pid, 0) delivers nothing and answers ESRCH only
// when the process is gone, which os maps to os.ErrProcessDone, while EPERM
// (another user's process) means it exists. On Windows the probe splits:
// os.FindProcess is the OpenProcess step and fails for a pid the platform
// does not recognise (a free one), while the zero signal on the handle it
// opened answers EWINDOWS instead of ErrProcessDone, so an existing process
// reads as alive. Anything but ErrProcessDone is alive, never gone; an
// unanswerable pid is left to the file's age.
func tmpCreatorState(pid int) creatorState {
	p, err := os.FindProcess(pid)
	if err != nil {
		return creatorUnknown
	}
	defer func() { _ = p.Release() }()
	if errors.Is(p.Signal(syscall.Signal(0)), os.ErrProcessDone) {
		return creatorGone
	}
	return creatorAlive
}
