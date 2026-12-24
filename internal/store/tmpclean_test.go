package store

// T-0013: the open-time sweep of .tmp files a killed writer left behind.
// Every case runs on a real filesystem in t.TempDir() and goes through the
// real constructors, so the sweep is exercised the way a command opens a
// store.

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

// WHY: the system true lives in /usr/bin on macOS and /bin on Linux, so the
// helper resolves it on PATH instead of pinning a path only one platform has;
// cmd's exit builtin needs no program at all.
func deadPIDCommand(t *testing.T) (string, []string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return "cmd", []string{"/c", "exit"}
	}
	truePath, err := exec.LookPath("true")
	if err != nil {
		t.Fatalf("locate true: %v", err)
	}
	return truePath, nil
}

// spawnDeadPID returns a pid the OS has already reaped: a short-lived child
// is started and waited for, and the sweep still sees it as gone. It fails
// rather than returns a live pid.
func spawnDeadPID(t *testing.T) int {
	t.Helper()
	name, args := deadPIDCommand(t)
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s %v: %v", name, args, err)
	}
	pid := cmd.Process.Pid
	if err := cmd.Wait(); err != nil {
		t.Fatalf("wait %s %v: %v", name, args, err)
	}
	if state := tmpCreatorState(pid); state != creatorGone && state != creatorUnknown {
		t.Fatalf("pid %d reported %v right after Wait, want gone or unknown", pid, state)
	}
	return pid
}

// WHY: the Windows wall clock is coarse enough that back-to-back UnixNano
// calls return the same value, and a second plant of the same pid would
// overwrite the first; the counter keeps the two names apart.
var tmpPlantSeq atomic.Int64

// plantTmp writes a file named like a writeTmp artefact for pid into the
// host directory writeTmp uses for dir (T-0025).
func plantTmp(t *testing.T, dir string, pid int) string {
	t.Helper()
	nanos := time.Now().UnixNano() + tmpPlantSeq.Add(1)
	name := fmt.Sprintf(".T-0001-open.%d-%d.md.tmp", pid, nanos)
	return plantNamed(t, filepath.Join(ownTmpDir(t, dir), name))
}

// ownTmpDir creates and returns this host's directory under dir/.tmp.
func ownTmpDir(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, tmpRootName, hostTmpTag())
	must(t, os.MkdirAll(path, tmpDirPerm))
	return path
}

// plantNamed writes body to path and returns path.
func plantNamed(t *testing.T, path string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("partial"), 0o600); err != nil {
		t.Fatalf("plant %s: %v", path, err)
	}
	return path
}

// exists reports whether path is still on disk.
func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	return !errors.Is(err, os.ErrNotExist)
}

func TestNew_SweepsOrphanedTmpAndKeepsLiveOnes(t *testing.T) {
	dir := t.TempDir()
	orphan := plantTmp(t, dir, spawnDeadPID(t))
	live := plantTmp(t, dir, os.Getppid())
	own := plantTmp(t, dir, os.Getpid())

	if _, err := New(dir); err != nil {
		t.Fatalf("New: %v", err)
	}
	if exists(t, orphan) {
		t.Errorf("orphaned .tmp %s survived the open", filepath.Base(orphan))
	}
	if !exists(t, live) {
		t.Errorf("active .tmp of a live pid %s was removed", filepath.Base(live))
	}
	if !exists(t, own) {
		t.Errorf(".tmp of this very process %s was removed", filepath.Base(own))
	}
}

func TestNew_SweepsArchiveAndDeleted(t *testing.T) {
	dir := t.TempDir()
	pid := spawnDeadPID(t)
	var planted []string
	for _, sub := range []string{"archive", "deleted"} {
		must(t, os.MkdirAll(filepath.Join(dir, sub), 0o755))
		planted = append(planted, plantTmp(t, filepath.Join(dir, sub), pid))
	}
	if _, err := New(dir); err != nil {
		t.Fatalf("New: %v", err)
	}
	for _, path := range planted {
		if exists(t, path) {
			t.Errorf("orphaned .tmp %s survived the open", path)
		}
	}
}

func TestNewReadOnly_SweepsOrphanedTmp(t *testing.T) {
	dir := t.TempDir()
	orphan := plantTmp(t, dir, spawnDeadPID(t))
	if _, err := NewReadOnly(dir); err != nil {
		t.Fatalf("NewReadOnly: %v", err)
	}
	if exists(t, orphan) {
		t.Errorf("orphaned .tmp %s survived a read-only open", filepath.Base(orphan))
	}
}

func TestNew_KeepsForeignTmpNames(t *testing.T) {
	dir := t.TempDir()
	var foreign []string
	for _, name := range []string{
		"draft.tmp",
		"T-0001-open.md.tmp",
		".T-9999-open.md.tmp",
		".T-0001-open.12.md.tmp",
		".write-probe.1-2",
	} {
		foreign = append(foreign, plantNamed(t, filepath.Join(dir, name)))
	}
	if _, err := New(dir); err != nil {
		t.Fatalf("New: %v", err)
	}
	for _, path := range foreign {
		if !exists(t, path) {
			t.Errorf("foreign %s was removed by the sweep", filepath.Base(path))
		}
	}
}

// staleAge and liveAge straddle tmpOrphanAge by one second on each side, so
// the threshold literal is pinned: shifting it either way flips one of the two
// expectations below.
const (
	staleAge = 30*time.Minute + time.Second
	liveAge  = 29*time.Minute + 59*time.Second
)

func TestNew_SweepFallsBackToAge(t *testing.T) {
	dir := t.TempDir()
	old := plantTmp(t, dir, spawnDeadPID(t))
	setAge(t, old, staleAge)
	fresh := plantTmp(t, dir, spawnDeadPID(t))
	setAge(t, fresh, liveAge)

	swapCreatorState(t, func(int) creatorState { return creatorUnknown })
	if _, err := New(dir); err != nil {
		t.Fatalf("New: %v", err)
	}
	if exists(t, old) {
		t.Errorf("unprovable .tmp older than %v survived", staleAge)
	}
	if !exists(t, fresh) {
		t.Errorf("unprovable .tmp younger than %v was removed", liveAge)
	}
}

// TestNew_SweepKeepsTmpExactlyAtThreshold pins the comparison itself: a .tmp
// whose age equals tmpOrphanAge is not orphaned yet, so the boundary cannot
// drift to >=. The clock is frozen and the mtime lands on a whole second, so
// the equality survives any filesystem timestamp granularity.
func TestNew_SweepKeepsTmpExactlyAtThreshold(t *testing.T) {
	dir := t.TempDir()
	edge := plantTmp(t, dir, spawnDeadPID(t))
	frozen := time.Unix(1_700_000_000, 0)
	swapTimeNow(t, func() time.Time { return frozen })
	setMtime(t, edge, frozen.Add(-tmpOrphanAge))

	swapCreatorState(t, func(int) creatorState { return creatorUnknown })
	if _, err := New(dir); err != nil {
		t.Fatalf("New: %v", err)
	}
	if !exists(t, edge) {
		t.Errorf(".tmp exactly %v old was removed, want kept until strictly older", tmpOrphanAge)
	}
}

// setAge backdates path by age.
func setAge(t *testing.T, path string, age time.Duration) {
	t.Helper()
	setMtime(t, path, time.Now().Add(-age))
}

// setMtime stamps path with when.
func setMtime(t *testing.T, path string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

func TestNew_SweepToleratesVanishedTmp(t *testing.T) {
	dir := t.TempDir()
	hostDir := ownTmpDir(t, dir)
	orphan := plantTmp(t, dir, spawnDeadPID(t))
	listed, err := os.ReadDir(hostDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(orphan); err != nil {
		t.Fatal(err)
	}
	swapReadDir(t, func(p string) ([]os.DirEntry, error) {
		if p == hostDir {
			return listed, nil
		}
		return os.ReadDir(p)
	})
	rec := &logRecorder{}
	if _, err := New(dir, WithLogger(slog.New(rec))); err != nil {
		t.Fatalf("New: %v", err)
	}
	if n := len(rec.find(tmpCleanupEvent)) + len(rec.find(tmpCleanupFailedEvent)); n != 0 {
		t.Errorf("a .tmp that vanished before the unlink produced %d records: %v", n, rec.all())
	}
}

func TestNew_SweepToleratesUnreadableDir(t *testing.T) {
	dir := t.TempDir()
	swapReadDir(t, func(string) ([]os.DirEntry, error) { return nil, errors.New("synthetic-read-boom") })
	rec := &logRecorder{}
	if _, err := New(dir, WithLogger(slog.New(rec))); err != nil {
		t.Fatalf("New must not fail on an unreadable sweep: %v", err)
	}
	if n := len(rec.find(tmpCleanupEvent)) + len(rec.find(tmpCleanupFailedEvent)); n != 0 {
		t.Errorf("an unreadable directory produced %d cleanup records: %v", n, rec.all())
	}
}

// TestTmpCreatorPID pins the width gate: only a name writeTmp could have
// produced is a cleanup candidate.
func TestTmpCreatorPID(t *testing.T) {
	cases := []struct {
		name string
		pid  int
		ok   bool
	}{
		{".T-0001-open.4242-7.md.tmp", 4242, true},
		{".T-9999-wip.1-1797669515505205807.md.tmp", 1, true},
		{".T-0001-open.0-7.md.tmp", 0, false},
		{".T-0001-open.-7.md.tmp", 0, false},
		{".T-0001-open.abc-7.md.tmp", 0, false},
		{".T-0001-open.42-.md.tmp", 0, false},
		{".T-0001-open.42.md.tmp", 0, false},
		{"T-0001-open.42-7.md.tmp", 0, false},
		{"draft.tmp", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pid, ok := tmpCreatorPID(tc.name)
			if ok != tc.ok || pid != tc.pid {
				t.Fatalf("tmpCreatorPID(%q) = (%d, %v), want (%d, %v)", tc.name, pid, ok, tc.pid, tc.ok)
			}
		})
	}
}

func TestNew_SweepRemoveFailureIsLoggedAndNonFatal(t *testing.T) {
	dir := t.TempDir()
	blocked := filepath.Join(ownTmpDir(t, dir), fmt.Sprintf(".T-0002-wip.%d-7.md.tmp", spawnDeadPID(t)))
	if err := os.Mkdir(blocked, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", blocked, err)
	}
	if err := os.WriteFile(filepath.Join(blocked, "occupant"), []byte("x"), 0o600); err != nil {
		t.Fatalf("occupy %s: %v", blocked, err)
	}
	rec := &logRecorder{}
	if _, err := New(dir, WithLogger(slog.New(rec))); err != nil {
		t.Fatalf("New must not fail on a failed removal: %v", err)
	}
	fails := rec.find(tmpCleanupFailedEvent)
	if len(fails) != 1 || fails[0].level != slog.LevelWarn {
		t.Fatalf("failed-removal records = %v, want one warn", fails)
	}
	if fails[0].attrs["path"] != blocked {
		t.Errorf("logged path = %q, want %q", fails[0].attrs["path"], blocked)
	}
	if len(rec.find(tmpCleanupEvent)) != 0 {
		t.Errorf("a removed-count record was logged for a failed removal: %v", rec.all())
	}
}

func TestNew_SweepLogsRemovedCount(t *testing.T) {
	dir := t.TempDir()
	pid := spawnDeadPID(t)
	plantTmp(t, dir, pid)
	plantTmp(t, dir, pid)
	rec := &logRecorder{}
	if _, err := New(dir, WithLogger(slog.New(rec))); err != nil {
		t.Fatalf("New: %v", err)
	}
	got := rec.find(tmpCleanupEvent)
	if len(got) != 1 {
		t.Fatalf("cleanup records = %v, want exactly one", got)
	}
	if got[0].attrs["removed"] != "2" || got[0].attrs["path"] != dir {
		t.Errorf("cleanup record = %v, want removed=2 path=%s", got[0], dir)
	}
}

func TestWriteTmpModeIsOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX mode bits")
	}
	s, dir := newStore(t)
	tmpPath, err := s.writeTmp(1, "open", []byte("body"), dir)
	if err != nil {
		t.Fatalf("writeTmp: %v", err)
	}
	info, err := os.Stat(tmpPath)
	if err != nil {
		t.Fatalf("stat %s: %v", tmpPath, err)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		t.Errorf("tmp mode = %#o, want no group/other bits", perm)
	}
}

// swapCreatorState replaces the liveness probe for the duration of t.
func swapCreatorState(t *testing.T, fn func(int) creatorState) {
	t.Helper()
	orig := tmpCreatorStateOf
	tmpCreatorStateOf = fn
	t.Cleanup(func() { tmpCreatorStateOf = orig })
}

// swapTimeNow replaces the sweep clock for the duration of t.
func swapTimeNow(t *testing.T, fn func() time.Time) {
	t.Helper()
	orig := timeNow
	timeNow = fn
	t.Cleanup(func() { timeNow = orig })
}
