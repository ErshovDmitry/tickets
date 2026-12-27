package index

import (
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func ck(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}
func rd(t *testing.T, p string) []byte    { b, e := os.ReadFile(p); ck(t, e == nil, "%v", e); return b }
func wr(t *testing.T, p, s string)        { ck(t, os.WriteFile(p, []byte(s), 0o600) == nil, "%s", p) }
func missing(p string) bool               { _, e := os.Stat(p); return errors.Is(e, fs.ErrNotExist) }
func swp[T any](d *T, v T) func()         { o := *d; *d = v; return func() { *d = o } }
func hook[T any](t *testing.T, d *T, v T) { o := *d; t.Cleanup(func() { *d = o }); *d = v }
func cb(t *testing.T, d string, er error, ok bool) {
	hook(t, &indexRemove, func(string) error { return er })
	wr(t, filepath.Join(d, indexTempPrefix+"err"), "z")
	before := sha256.Sum256(rd(t, filepath.Join(d, IndexName)))
	e := Save(d, testSnapshot(), nil)
	ck(t, (e == nil) == ok, "cleanup err %v", e)
	ck(t, ok || sha256.Sum256(rd(t, filepath.Join(d, IndexName))) == before, "cleanup target changed")
}
func TestFile_RoundTripAndStates(t *testing.T) {
	dir := t.TempDir()
	s, st, err := Load(dir)
	ck(t, s == nil && st == StateUnavailable && err == nil, "missing: %v %q %v", s, st, err)
	ck(t, Save(dir, testSnapshot(), nil) == nil, "save")
	got, st, err := Load(dir)
	ck(t, got != nil && st == StateOK && err == nil && got.Built.Equal(testSnapshot().Built), "load: %v %q %v", got, st, err)
	ck(t, os.Truncate(filepath.Join(dir, IndexName), 1) == nil, "truncate")
	s, st, err = Load(dir)
	ck(t, s == nil && st == StateCorrupt && errors.Is(err, ErrLength), "corrupt: %v %q %v", s, st, err)
	hook(t, &indexReadAll, func(io.Reader) ([]byte, error) { return nil, errors.New("read failed") })
	s, st, err = Load(dir)
	ck(t, s == nil && st == StateUnavailable && err != nil && err.Error() == "read failed", "read: %v %q %v", s, st, err)
}
func TestFile_SymlinkIndex(t *testing.T) {
	dir := t.TempDir()
	wr(t, filepath.Join(dir, "other"), "x")
	if err := os.Symlink(filepath.Join(dir, "other"), filepath.Join(dir, IndexName)); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	s, st, err := Load(dir)
	ck(t, s == nil && st == StateUnavailable && errors.Is(err, errIndexNotRegular), "symlink: %v %q %v", s, st, err)
}
func TestFile_ConcurrentReaders(t *testing.T) {
	dir := t.TempDir()
	oldSnap, newSnap := testSnapshot(), testSnapshot()
	newSnap.Built = newSnap.Built.Add(time.Minute)
	ck(t, Save(dir, oldSnap, nil) == nil, "save old")
	restore := swp(&indexSameFile, func(os.FileInfo, os.FileInfo) bool { return false })
	snap, st, err := Load(dir)
	restore()
	ck(t, snap == nil && st == StateUnavailable && errors.Is(err, errIndexChanged), "samefile: %v %q %v", snap, st, err)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 200 {
				s, st, err := Load(dir)
				if !(st == StateUnavailable && s == nil && errors.Is(err, errIndexChanged) || err == nil && st == StateOK && s != nil && (s.Built.Equal(oldSnap.Built) || s.Built.Equal(newSnap.Built))) {
					t.Errorf("concurrent: %v %q %v", s, st, err)
				}
			}
		})
	}
	for range 20 {
		ck(t, Save(dir, newSnap, nil) == nil, "save")
	}
	wg.Wait()
	got, st, err := Load(dir)
	ck(t, got != nil && st == StateOK && err == nil && got.Built.Equal(newSnap.Built), "final: %v %q %v", got, st, err)
}
func TestFile_WriteFailure(t *testing.T) {
	dir := t.TempDir()
	ck(t, Save(dir, testSnapshot(), nil) == nil, "save")
	before := sha256.Sum256(rd(t, filepath.Join(dir, IndexName)))
	origWrite, origRename := indexWrite, indexRenameFile
	t.Cleanup(func() { indexWrite, indexRenameFile = origWrite, origRename })
	inject := map[string]func(){"write": func() { indexWrite = func(*os.File, []byte) (int, error) { return 0, errors.New("write failed") } }, "short": func() { indexWrite = func(f *os.File, b []byte) (int, error) { return len(b) - 1, nil } }, "rename": func() { indexRenameFile = func(string, string) error { return errors.New("rename failed") } }}
	for name, set := range inject {
		indexWrite, indexRenameFile = origWrite, origRename
		set()
		ck(t, Save(dir, testSnapshot(), nil) != nil, "%s: Save succeeded", name)
		ck(t, sha256.Sum256(rd(t, filepath.Join(dir, IndexName))) == before, "%s: target changed", name)
		entries, err := os.ReadDir(dir)
		ck(t, err == nil && len(entries) == 1 && entries[0].Name() == IndexName, "%s: entries %v %v", name, entries, err)
	}
}
func TestFile_CleanupLeftovers(t *testing.T) {
	dir := t.TempDir()
	left, foreign, second, keepDir := filepath.Join(dir, indexTempPrefix+"1-2-3"), filepath.Join(dir, ".other-hidden"), filepath.Join(dir, indexTempPrefix+"2-3-4"), filepath.Join(dir, indexTempPrefix+"dir")
	wr(t, left, "x")
	if fi, err := os.Stat(left); runtime.GOOS != "windows" {
		ck(t, err == nil && fi.Mode().Perm() == 0o600, "leftover mode: %v", err)
	}
	wr(t, foreign, "keep")
	wr(t, second, "y")
	ck(t, os.Mkdir(keepDir, 0o700) == nil, "mkdir temp-dir")
	ck(t, Save(dir, testSnapshot(), nil) == nil, "save")
	ck(t, missing(left) && missing(second) && !missing(foreign) && !missing(keepDir), "leftovers or foreign state wrong")
	cb(t, dir, fs.ErrNotExist, true)
	cb(t, dir, errors.New("remove denied"), false)
}
