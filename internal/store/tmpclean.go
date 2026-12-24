package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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

	// tmpForeignAge is the age at which a .tmp this host cannot judge is
	// removed: one in another host's directory, or a legacy flat one left by
	// a binary that tagged nothing. A pid of another machine proves nothing
	// locally, so only the age decides (T-0025).
	tmpForeignAge = 7 * 24 * time.Hour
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
// removed, everything else is left untouched. The host directories under
// <dir>/.tmp are swept by the pid rules (own host) or by age alone (any
// other host, and the legacy flat files of an untagged layout).
func (s *Store) sweepTmpIn(dir string) {
	entries, err := readDir(dir)
	if err != nil {
		// WHY: an unreadable directory is already reported as the dir-read
		// warning by the scan path; the sweep must not duplicate or mask it.
		return
	}
	removed := s.sweepLegacyTmp(dir, entries)
	removed += s.sweepHostTmp(filepath.Join(dir, tmpRootName))
	if removed > 0 {
		s.Logger().Warn(tmpCleanupEvent, "path", dir, "removed", removed)
	}
}

// sweepLegacyTmp sweeps the pre-T-0025 flat layout: a .tmp lying directly in
// dir was written by a binary that tagged no host, so its pid may belong to
// another machine and only the age decides.
func (s *Store) sweepLegacyTmp(dir string, entries []os.DirEntry) int {
	removed := 0
	for _, de := range entries {
		if _, ok := tmpCreatorPID(de.Name()); !ok || !tmpAgedOut(de) {
			continue
		}
		if s.removeTmpFile(filepath.Join(dir, de.Name())) {
			removed++
		}
	}
	return removed
}

// sweepHostTmp sweeps every host directory under the .tmp root and drops the
// foreign ones that ended up empty. The root itself is left in place: it is
// the layout, not an artefact. A root that is not a real directory (a symlink
// or a regular file) is rejected by requireRealDir.
//
// Accepted residual: two windows of the same class. requireRealDir Lstats the
// root and readDir reads it in a separate call, and the host directory types
// come from that root listing while sweepHostDir reads each host directory in
// its own call without a second Lstat; a symlink planted in either window is
// followed, and the sweep then removes in the target tree the matching .T-*
// names and — through the root window — the flat .T-* names lying directly
// in the target root and a foreign host directory left empty. Ticket files
// are never candidates. Planting it needs write access to the tickets
// directory — the same primitive the accepted T-0078 window assumes — and the
// sweep runs on store open without the store flock. Recorded in
// docs/security-accepted-risks.md §(g) (T-0025).
func (s *Store) sweepHostTmp(root string) int {
	if err := requireRealDir(root); err != nil {
		// WHY: no scan path reports the .tmp root, so the sweep is the only
		// place that can; it warns and never enters the path.
		s.Logger().Warn(tmpCleanupFailedEvent, "path", root, "error", err.Error())
		return 0
	}
	entries, err := readDir(root)
	if err != nil {
		return 0
	}
	own := hostTmpTag()
	removed := 0
	for _, de := range entries {
		path := filepath.Join(root, de.Name())
		if de.Type()&fs.ModeSymlink != 0 {
			// WHY: a symlink entry is neither descended into nor removed — the
			// sweep only ever touches what writeTmp created.
			continue
		}
		if !de.IsDir() {
			// WHY: a file lying directly in .tmp/ carries no host tag, so its
			// pid proves nothing and only the age decides, exactly like a
			// legacy flat file in <dir>.
			if _, ok := tmpCreatorPID(de.Name()); ok && tmpAgedOut(de) && s.removeTmpFile(path) {
				removed++
			}
			continue
		}
		removed += s.sweepHostDir(path, de.Name() == own)
		if de.Name() != own {
			// WHY: os.Remove refuses a non-empty directory, so a foreign host
			// still writing keeps its directory and only a truly empty one goes.
			_ = os.Remove(path)
		}
	}
	return removed
}

// sweepHostDir sweeps one host directory: this host's leftovers by the pid
// rules, another host's by age alone — a foreign pid cannot be probed here.
func (s *Store) sweepHostDir(dir string, own bool) int {
	entries, err := readDir(dir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, de := range entries {
		pid, ok := tmpCreatorPID(de.Name())
		if !ok || de.Type()&fs.ModeSymlink != 0 {
			// WHY: a symlinked entry is not a writeTmp artefact; unlinking a
			// foreign link is not the sweep's job.
			continue
		}
		if own && !s.tmpOrphaned(de, pid) {
			continue
		}
		if !own && !tmpAgedOut(de) {
			continue
		}
		if s.removeTmpFile(filepath.Join(dir, de.Name())) {
			removed++
		}
	}
	return removed
}

// removeTmpFile unlinks one .tmp and reports whether it removed something. A
// vanished file is not a removal and not an error: a concurrent sweep or the
// writer's own scrubFile won the race, which is the whole goal.
func (s *Store) removeTmpFile(path string) bool {
	rerr := os.Remove(path)
	if errors.Is(rerr, fs.ErrNotExist) {
		return false
	}
	if rerr != nil {
		s.Logger().Warn(tmpCleanupFailedEvent, "path", path, "error", rerr.Error())
		return false
	}
	return true
}

// tmpAgedOut reports whether de is older than tmpForeignAge on the sweep
// clock — the only evidence a sweep has for a .tmp it cannot probe.
func tmpAgedOut(de fs.DirEntry) bool {
	info, err := de.Info()
	return err == nil && timeNow().Sub(info.ModTime()) > tmpForeignAge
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

// WHY: no single stdlib call answers "does this pid still run" on every
// platform: the zero signal answers EWINDOWS on Windows instead of
// os.ErrProcessDone, so a finished process would read as alive. The probe
// body therefore lives behind a build tag in tmpclean_unix.go and
// tmpclean_windows.go, and every unanswerable pid is left to the file's age.
func tmpCreatorState(pid int) creatorState {
	return platformTmpCreatorState(pid)
}
