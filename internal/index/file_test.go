package index

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func expect(t *testing.T, ok bool, format string, args ...any) {
	if !ok {
		t.Fatalf(format, args...)
	}
}

func readFile(path string) []byte { raw, _ := os.ReadFile(path); return raw }

func missing(path string) bool { _, err := os.Stat(path); return errors.Is(err, fs.ErrNotExist) }

func TestFile_RoundTripAndStates(t *testing.T) {
	dir := t.TempDir()
	s, st, err := Load(dir)
	expect(t, s == nil && st == StateUnavailable && err == nil, "missing: %v %q %v", s, st, err)
	want := testSnapshot()
	expect(t, Save(dir, want, nil) == nil, "save")
	got, st, err := Load(dir)
	expect(t, got != nil && st == StateOK && err == nil && got.Built.Equal(want.Built), "load: %v %q %v", got, st, err)
	expect(t, os.Truncate(filepath.Join(dir, IndexName), 1) == nil, "truncate")
	s, st, err = Load(dir)
	expect(t, s == nil && st == StateCorrupt && errors.Is(err, ErrLength), "corrupt: %v %q %v", s, st, err)
}

func TestFile_SymlinkIndex(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "other")
	expect(t, os.WriteFile(other, []byte("x"), 0o600) == nil, "write other")
	if err := os.Symlink(other, filepath.Join(dir, IndexName)); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	s, st, err := Load(dir)
	expect(t, s == nil && st == StateUnavailable && errors.Is(err, errIndexNotRegular), "symlink: %v %q %v", s, st, err)
}

func TestFile_ConcurrentReaders(t *testing.T) {
	dir := t.TempDir()
	oldSnap, newSnap := testSnapshot(), testSnapshot()
	newSnap.Built = newSnap.Built.Add(time.Minute)
	expect(t, Save(dir, oldSnap, nil) == nil, "save old")
	origSame := indexSameFile
	t.Cleanup(func() { indexSameFile = origSame })
	indexSameFile = func(os.FileInfo, os.FileInfo) bool { return false }
	snap, st, err := Load(dir)
	indexSameFile = origSame
	expect(t, snap == nil && st == StateUnavailable && errors.Is(err, errIndexChanged), "samefile: %v %q %v", snap, st, err)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 200 {
				s, st, err := Load(dir)
				if !(st == StateUnavailable && s == nil && errors.Is(err, errIndexChanged)) && !(err == nil && st == StateOK && s != nil && (s.Built.Equal(oldSnap.Built) || s.Built.Equal(newSnap.Built))) {
					t.Errorf("concurrent: %v %q %v", s, st, err)
					return
				}
			}
		})
	}
	for range 20 {
		expect(t, Save(dir, newSnap, nil) == nil, "save")
	}
	wg.Wait()
	got, st, err := Load(dir)
	expect(t, got != nil && st == StateOK && err == nil && got.Built.Equal(newSnap.Built), "final: %v %q %v", got, st, err)
}

func TestFile_WriteFailure(t *testing.T) {
	dir := t.TempDir()
	expect(t, Save(dir, testSnapshot(), nil) == nil, "save")
	target := filepath.Join(dir, IndexName)
	before := sha256.Sum256(readFile(target))
	origWrite, origRename := indexWrite, indexRenameFile
	t.Cleanup(func() { indexWrite, indexRenameFile = origWrite, origRename })
	inject := map[string]func(){
		"write":  func() { indexWrite = func(*os.File, []byte) (int, error) { return 0, errors.New("write failed") } },
		"short":  func() { indexWrite = func(f *os.File, b []byte) (int, error) { return len(b) - 1, nil } },
		"rename": func() { indexRenameFile = func(string, string) error { return errors.New("rename failed") } },
	}
	for name, set := range inject {
		indexWrite, indexRenameFile = origWrite, origRename
		set()
		expect(t, Save(dir, testSnapshot(), nil) != nil, "%s: Save succeeded", name)
		expect(t, sha256.Sum256(readFile(target)) == before, "%s: target changed", name)
		entries, err := os.ReadDir(dir)
		expect(t, err == nil && len(entries) == 1 && entries[0].Name() == IndexName, "%s: entries %v %v", name, entries, err)
	}
}

func TestFile_CleanupLeftovers(t *testing.T) {
	dir := t.TempDir()
	leftover := filepath.Join(dir, indexTempPrefix+"1-2-3")
	expect(t, os.WriteFile(leftover, []byte("x"), 0o600) == nil, "write leftover")
	if fi, err := os.Stat(leftover); runtime.GOOS != "windows" {
		expect(t, err == nil && fi.Mode().Perm() == 0o600, "leftover mode: %v", err)
	}
	foreign := filepath.Join(dir, ".other-hidden")
	expect(t, os.WriteFile(foreign, []byte("keep"), 0o600) == nil, "write foreign")
	second := filepath.Join(dir, indexTempPrefix+"2-3-4")
	expect(t, os.WriteFile(second, []byte("y"), 0o600) == nil, "write second")
	expect(t, Save(dir, testSnapshot(), nil) == nil, "save")
	expect(t, missing(leftover) && missing(second) && !missing(foreign), "leftovers or foreign state wrong")
}
