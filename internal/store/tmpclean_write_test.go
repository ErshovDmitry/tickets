package store

// T-0025 r1, write side: writeTmp rejects a symlink at <dir>/.tmp or at
// a host directory under it, and it re-creates a host directory that a
// concurrent sweep removed between the MkdirAll and the O_EXCL open.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"ticket/internal/domain"
)

// TestWriteTmp_RefusesSymlinkedTmpRoot pins the write side: os.MkdirAll
// silently passes on a symlink pointing at a directory, so writeTmp must
// reject it and write nothing outside TICKETS_DIR.
func TestWriteTmp_RefusesSymlinkedTmpRoot(t *testing.T) {
	requireTmpSymlinks(t)
	dir, outside, tmpRoot := symlinkFixture(t)
	s, err := New(dir)
	must(t, err)
	must(t, os.Symlink(outside, tmpRoot))

	if _, err := s.writeTmp(1, "open", []byte("body"), dir); !errors.Is(err, ErrTmpDirInvalid) {
		t.Fatalf("writeTmp err = %v, want ErrTmpDirInvalid", err)
	}
	assertDirEmpty(t, outside)
}

// TestWriteTmp_DotHostnameStaysInsideTmpRoot pins the collapse guard: a
// hostname of "." or ".." (both accepted by the kernel) must not let
// filepath.Join drop the host directory, so the tmp lands in
// <dir>/.tmp/<unknown>/ like every other host's.
func TestWriteTmp_DotHostnameStaysInsideTmpRoot(t *testing.T) {
	for _, host := range []string{".", ".."} {
		t.Run(host, func(t *testing.T) {
			swapHostname(t, func() (string, error) { return host, nil })
			s, dir := newStore(t)
			tmpPath, err := s.writeTmp(1, "open", []byte("body"), dir)
			if err != nil {
				t.Fatalf("writeTmp: %v", err)
			}
			want := filepath.Join(dir, tmpRootName, tmpTagUnknown)
			if got := filepath.Dir(tmpPath); got != want {
				t.Fatalf("tmp dir = %s, want %s", got, want)
			}
		})
	}
}

// TestWriteTmp_RefusesSymlinkedHostDir pins the same guard one level down.
func TestWriteTmp_RefusesSymlinkedHostDir(t *testing.T) {
	requireTmpSymlinks(t)
	dir, outside, tmpRoot := symlinkFixture(t)
	s, err := New(dir)
	must(t, err)
	must(t, os.MkdirAll(tmpRoot, tmpDirPerm))
	must(t, os.Symlink(outside, filepath.Join(tmpRoot, hostTmpTag())))

	if _, err := s.writeTmp(1, "open", []byte("body"), dir); !errors.Is(err, ErrTmpDirInvalid) {
		t.Fatalf("writeTmp err = %v, want ErrTmpDirInvalid", err)
	}
	assertDirEmpty(t, outside)
}

// TestSetStatus_RefusesSymlinkedTmpRoot pins the end-to-end contract: a
// mutation that commits through writeTmp fails with the tmp-dir error, writes
// nothing outside TICKETS_DIR and leaves the ticket byte-identical.
func TestSetStatus_RefusesSymlinkedTmpRoot(t *testing.T) {
	requireTmpSymlinks(t)
	dir, outside, tmpRoot := symlinkFixture(t)
	s, err := New(dir)
	must(t, err)
	if _, err := s.Create(fakeTicket(0)); err != nil {
		t.Fatalf("Create: %v", err)
	}
	before := mustRead(t, dir, 1)
	must(t, os.Symlink(outside, tmpRoot))

	if _, _, err := s.SetStatus(1, domain.StatusWip, "tester", "escape attempt"); !errors.Is(err, ErrTmpDirInvalid) {
		t.Fatalf("SetStatus err = %v, want ErrTmpDirInvalid", err)
	}
	assertDirEmpty(t, outside)
	if got := mustRead(t, dir, 1); string(got) != string(before) {
		t.Errorf("ticket changed on the rejected mutation")
	}
}

// TestWriteTmp_RecreatesHostDirRemovedBySweep pins the race: a sweep on
// another host removes the empty host directory between the MkdirAll and the
// O_EXCL open, so the first open answers ENOENT and writeTmp must re-create
// the directory and retry once.
func TestWriteTmp_RecreatesHostDirRemovedBySweep(t *testing.T) {
	s, dir := newStore(t)
	tmpDir := filepath.Join(dir, tmpRootName, hostTmpTag())
	orig := tmpOpenFile
	opens := 0
	tmpOpenFile = func(path string, flag int, perm os.FileMode) (*os.File, error) {
		opens++
		if opens == 1 {
			if err := os.RemoveAll(tmpDir); err != nil {
				t.Fatalf("remove host dir: %v", err)
			}
			return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
		}
		return orig(path, flag, perm)
	}
	t.Cleanup(func() { tmpOpenFile = orig })

	path, err := s.writeTmp(1, "open", []byte("body"), dir)
	if err != nil {
		t.Fatalf("writeTmp: %v", err)
	}
	if opens != 2 {
		t.Errorf("opens = %d, want exactly 2 (one retry)", opens)
	}
	if !exists(t, path) {
		t.Errorf("tmp %s was not written after the retry", path)
	}
}

// TestWriteTmp_GivesUpAfterOneRetry pins the bound of the retry: a host
// directory that keeps vanishing fails the write instead of looping.
func TestWriteTmp_GivesUpAfterOneRetry(t *testing.T) {
	s, dir := newStore(t)
	orig := tmpOpenFile
	opens := 0
	tmpOpenFile = func(path string, _ int, _ os.FileMode) (*os.File, error) {
		opens++
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}
	t.Cleanup(func() { tmpOpenFile = orig })

	if _, err := s.writeTmp(1, "open", []byte("body"), dir); err == nil {
		t.Fatal("writeTmp = nil error, want the open failure")
	}
	if opens != 2 {
		t.Errorf("opens = %d, want exactly 2 (one retry)", opens)
	}
	assertNoTmpFiles(t, dir)
}

// tmpSeamCalls counts the calls openTmp makes into the tmp seams.
type tmpSeamCalls struct {
	opens  int
	mkdirs int
}

// swapTmpSeams replaces the tmp open primitive for the duration of t and
// counts every open and every directory creation.
func swapTmpSeams(t *testing.T, open func(string, int, os.FileMode) (*os.File, error)) *tmpSeamCalls {
	t.Helper()
	calls := &tmpSeamCalls{}
	origOpen, origMkdir := tmpOpenFile, tmpMkdirAll
	tmpOpenFile = func(path string, flag int, perm os.FileMode) (*os.File, error) {
		calls.opens++
		return open(path, flag, perm)
	}
	tmpMkdirAll = func(path string, perm os.FileMode) error {
		calls.mkdirs++
		return origMkdir(path, perm)
	}
	t.Cleanup(func() { tmpOpenFile, tmpMkdirAll = origOpen, origMkdir })
	return calls
}

// openTmpFixture returns a store directory and the host directory openTmp
// re-creates on its retry.
func openTmpFixture(t *testing.T) (dir, tmpDir, tmpPath string) {
	t.Helper()
	dir = t.TempDir()
	tmpDir = filepath.Join(dir, tmpRootName, hostTmpTag())
	return dir, tmpDir, filepath.Join(tmpDir, ".T-0001-open.1-7.md.tmp")
}

// TestOpenTmp_NonNotExistErrorDoesNotRetry pins that only a missing host
// directory earns a retry: any other open failure is returned untouched,
// without re-creating the directory.
func TestOpenTmp_NonNotExistErrorDoesNotRetry(t *testing.T) {
	dir, tmpDir, tmpPath := openTmpFixture(t)
	boom := &fs.PathError{Op: "open", Path: tmpPath, Err: fs.ErrPermission}
	calls := swapTmpSeams(t, func(string, int, os.FileMode) (*os.File, error) { return nil, boom })

	f, err := openTmp(dir, tmpDir, tmpPath)
	if f != nil {
		t.Errorf("file = %v, want nil", f)
	}
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want %v", err, boom)
	}
	if calls.opens != 1 || calls.mkdirs != 0 {
		t.Errorf("opens = %d, mkdirs = %d, want 1 and 0", calls.opens, calls.mkdirs)
	}
}

// TestOpenTmp_RetriesOnceAfterNotExist pins the race window: an ENOENT
// re-creates the host directory and the second open's result is returned.
func TestOpenTmp_RetriesOnceAfterNotExist(t *testing.T) {
	dir, tmpDir, tmpPath := openTmpFixture(t)
	orig := tmpOpenFile
	var calls *tmpSeamCalls
	calls = swapTmpSeams(t, func(path string, flag int, perm os.FileMode) (*os.File, error) {
		if calls.opens == 1 {
			return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
		}
		return orig(path, flag, perm)
	})

	f, err := openTmp(dir, tmpDir, tmpPath)
	if err != nil {
		t.Fatalf("openTmp: %v", err)
	}
	if f == nil {
		t.Fatal("file = nil, want the file of the retry")
	}
	if cerr := f.Close(); cerr != nil {
		t.Fatalf("close: %v", cerr)
	}
	if calls.opens != 2 || calls.mkdirs != 1 {
		t.Errorf("opens = %d, mkdirs = %d, want 2 and 1", calls.opens, calls.mkdirs)
	}
	if !exists(t, tmpPath) {
		t.Errorf("tmp %s was not created by the retry", tmpPath)
	}
}

// TestOpenTmp_HappyPathDoesNotTouchTheDirectory pins that a first open that
// succeeds never re-creates the host directory.
func TestOpenTmp_HappyPathDoesNotTouchTheDirectory(t *testing.T) {
	dir, tmpDir, tmpPath := openTmpFixture(t)
	must(t, os.MkdirAll(tmpDir, tmpDirPerm))
	orig := tmpOpenFile
	calls := swapTmpSeams(t, orig)

	f, err := openTmp(dir, tmpDir, tmpPath)
	if err != nil {
		t.Fatalf("openTmp: %v", err)
	}
	if f == nil {
		t.Fatal("file = nil, want the opened file")
	}
	if cerr := f.Close(); cerr != nil {
		t.Fatalf("close: %v", cerr)
	}
	if calls.opens != 1 || calls.mkdirs != 0 {
		t.Errorf("opens = %d, mkdirs = %d, want 1 and 0", calls.opens, calls.mkdirs)
	}
}

// TestOpenTmp_DirFailureSkipsTheRetry pins that a host directory that cannot
// be re-created ends the call: the open is not repeated.
func TestOpenTmp_DirFailureSkipsTheRetry(t *testing.T) {
	dir, tmpDir, tmpPath := openTmpFixture(t)
	must(t, os.WriteFile(filepath.Join(dir, tmpRootName), []byte("x"), 0o600))
	calls := swapTmpSeams(t, func(path string, _ int, _ os.FileMode) (*os.File, error) {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	})

	f, err := openTmp(dir, tmpDir, tmpPath)
	if f != nil {
		t.Errorf("file = %v, want nil", f)
	}
	if !errors.Is(err, ErrTmpDirInvalid) {
		t.Errorf("err = %v, want ErrTmpDirInvalid", err)
	}
	if calls.opens != 1 || calls.mkdirs != 0 {
		t.Errorf("opens = %d, mkdirs = %d, want 1 and 0", calls.opens, calls.mkdirs)
	}
}
