package store

// T-0025 r1, sweep side: the sweep never follows a symlink at <dir>/.tmp or at
// a host directory under it, and a file lying directly in .tmp/ is swept by
// age alone. The pid-rule and log-record contracts of the own-host directory
// stay pinned by tmpclean_test.go; the write side lives in
// tmpclean_write_test.go.

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// requireTmpSymlinks skips a test that needs POSIX symlinks: Windows needs a
// privilege to create one, so the containment cases are unix-only.
func requireTmpSymlinks(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need a privilege on Windows")
	}
	requireSymlinks(t)
}

// symlinkFixture returns a store directory, an outside directory that is NOT
// part of it, and the path of the store's .tmp root (not yet created).
func symlinkFixture(t *testing.T) (dir, outside, tmpRoot string) {
	t.Helper()
	root := t.TempDir()
	dir = filepath.Join(root, "store")
	outside = filepath.Join(root, "outside")
	must(t, os.MkdirAll(dir, 0o755))
	must(t, os.MkdirAll(outside, 0o755))
	return dir, outside, filepath.Join(dir, tmpRootName)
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

// TestNew_SweepRefusesSymlinkedTmpRoot pins the containment: os.ReadDir
// follows a symlink, so a symlinked <dir>/.tmp would make a read-only open
// delete files outside TICKETS_DIR. The outside tree must survive untouched
// and the sweep must report the invalid root instead of entering it.
func TestNew_SweepRefusesSymlinkedTmpRoot(t *testing.T) {
	requireTmpSymlinks(t)
	dir, outside, tmpRoot := symlinkFixture(t)
	victim := filepath.Join(outside, "other-host")
	must(t, os.MkdirAll(victim, tmpDirPerm))
	frozen := frozenClock(t)
	aged := plantIn(t, victim, spawnDeadPID(t))
	setMtime(t, aged, frozen.Add(-tmpForeignAge-time.Second))
	must(t, os.Symlink(outside, tmpRoot))

	rec := &logRecorder{}
	if _, err := New(dir, WithLogger(slog.New(rec))); err != nil {
		t.Fatalf("New must not fail on a symlinked .tmp root: %v", err)
	}
	if !exists(t, aged) {
		t.Errorf("the sweep deleted %s through a symlinked .tmp root", aged)
	}
	if !exists(t, victim) {
		t.Errorf("the sweep deleted the outside directory %s", victim)
	}
	fails := rec.find(tmpCleanupFailedEvent)
	if len(fails) != 1 || fails[0].attrs["path"] != tmpRoot {
		t.Errorf("records = %v, want one failed record for %s", rec.all(), tmpRoot)
	}
}

// TestNew_SweepSkipsSymlinkedHostDir pins the same containment one level
// down: a host directory that is a symlink is neither entered nor removed.
func TestNew_SweepSkipsSymlinkedHostDir(t *testing.T) {
	requireTmpSymlinks(t)
	dir, outside, tmpRoot := symlinkFixture(t)
	must(t, os.MkdirAll(tmpRoot, tmpDirPerm))
	frozen := frozenClock(t)
	aged := plantIn(t, outside, spawnDeadPID(t))
	setMtime(t, aged, frozen.Add(-tmpForeignAge-time.Second))
	link := filepath.Join(tmpRoot, "other-host")
	must(t, os.Symlink(outside, link))

	if _, err := New(dir); err != nil {
		t.Fatalf("New: %v", err)
	}
	if !exists(t, aged) {
		t.Errorf("the sweep deleted %s through a symlinked host directory", aged)
	}
	if !exists(t, link) {
		t.Errorf("the sweep removed the symlink %s", link)
	}
}

// TestNew_SweepKeepsSymlinkedTmpEntry pins that a symlinked entry inside the
// own host directory is not unlinked even when its name carries a provably
// dead pid: a link is not a writeTmp artefact, and unlinking it would let a
// planted name decide what the sweep touches.
func TestNew_SweepKeepsSymlinkedTmpEntry(t *testing.T) {
	requireTmpSymlinks(t)
	dir, outside, _ := symlinkFixture(t)
	hostDir := ownTmpDir(t, dir)
	target := plantIn(t, outside, spawnDeadPID(t))
	link := filepath.Join(hostDir, filepath.Base(target))
	must(t, os.Symlink(target, link))

	if _, err := New(dir); err != nil {
		t.Fatalf("New: %v", err)
	}
	if !exists(t, link) {
		t.Errorf("the sweep unlinked the symlink %s", link)
	}
	if !exists(t, target) {
		t.Errorf("the sweep removed the outside target %s", target)
	}
}

// TestNew_SweepFlatTmpRootFilesOnlyByAge pins the rule for a file lying
// directly in <dir>/.tmp/: it carries no host tag, so only the age decides —
// a fresh one stays even on a dead pid, an aged one goes.
func TestNew_SweepFlatTmpRootFilesOnlyByAge(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, tmpRootName)
	must(t, os.MkdirAll(root, tmpDirPerm))
	frozen := frozenClock(t)
	fresh := plantIn(t, root, spawnDeadPID(t))
	setMtime(t, fresh, frozen.Add(-tmpForeignAge+time.Second))
	aged := plantIn(t, root, spawnDeadPID(t))
	setMtime(t, aged, frozen.Add(-tmpForeignAge-time.Second))

	if _, err := New(dir); err != nil {
		t.Fatalf("New: %v", err)
	}
	if !exists(t, fresh) {
		t.Errorf("fresh .tmp %s directly under .tmp was removed", filepath.Base(fresh))
	}
	if exists(t, aged) {
		t.Errorf("aged .tmp %s directly under .tmp survived", filepath.Base(aged))
	}
}
