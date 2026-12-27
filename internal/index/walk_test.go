package index

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ticket/internal/store"
)

func wt(t *testing.T, p string, n int) {
	if err := os.WriteFile(p, []byte(fmt.Sprintf("# T-%04d · BUG: T\n\n- Status: open\n\n## Details\nx\n", n)), 0o600); err != nil {
		t.Fatal(err)
	}
}
func check(t *testing.T, msg string, conds ...bool) {
	for _, c := range conds {
		if !c {
			t.Fatal(msg)
		}
	}
}
func TestWalk(t *testing.T) {
	root := t.TempDir()
	for _, sub := range []string{"", "archive", "deleted", "sub"} {
		check(t, "mkdir", os.MkdirAll(filepath.Join(root, sub), 0o755) == nil)
	}
	wt(t, filepath.Join(root, "T-0001-open.md"), 1)
	wt(t, filepath.Join(root, "archive", "T-0004-wip.md"), 4)
	wt(t, filepath.Join(root, "deleted", "T-0005-done.md"), 5)
	for _, n := range []string{".hidden.md", "x.tmp", "README.md", "notes.md"} {
		wt(t, filepath.Join(root, n), 9)
	}
	if err := os.Symlink(filepath.Join(root, "T-0001-open.md"), filepath.Join(root, "T-0002-open.md")); err != nil {
		t.Skipf("symlinks unavailable on this platform: %v", err)
	}
	wt(t, filepath.Join(root, "T-12-open.md"), 1)
	s, _ := store.New(root)
	main, _ := s.List()
	arch, _ := s.ListArchive()
	del, _ := s.ListDeleted()
	got, warns := Walk(root)
	check(t, "locations", len(got) == 3, main[0].Number == 1, arch[0].Number == 4, del[0].Number == 5, got[0].Name == "T-0001-open.md", got[0].Where == "main", got[1].Name == "T-0004-wip.md", got[1].Where == "archive", got[2].Name == "T-0005-done.md", got[2].Where == "deleted", len(got[2].Raw) > 0, got[2].Size > 0)
	check(t, "warnings", len(warns) == 2, warns[0].Name == "T-0002-open.md", warns[0].Where == "main", warns[0].Reason == store.ReasonNotRegularFile, warns[1].Name == "T-12-open.md", warns[1].Where == "main", warns[1].Reason == store.ReasonBadName, warns[1].Err != nil)
	dir := t.TempDir()
	p1, p2 := filepath.Join(dir, "T-0001-open.md"), filepath.Join(dir, "T-0002-open.md")
	_ = os.WriteFile(p1, nil, 0o600)
	wt(t, p2, 2)
	t.Cleanup(func() { sourceReadable = store.SourceReadable })
	t.Cleanup(func() { readValidated = store.ReadValidated })
	t.Cleanup(func() { readDir = os.ReadDir })
	perr := &fs.PathError{Op: "read", Path: p1, Err: fs.ErrNotExist}
	readValidated = func(p string) ([]byte, os.FileInfo, error) {
		if p != p1 {
			return store.ReadValidated(p)
		}
		return nil, nil, perr
	}
	got, warns = Walk(dir)
	check(t, "read-error", len(got) == 1, got[0].Name == "T-0002-open.md", len(warns) == 1, warns[0].Name == "T-0001-open.md", warns[0].Where == "main", warns[0].Reason == "io-error", warns[0].Err == perr)
	readValidated = store.ReadValidated
	wt(t, filepath.Join(dir, "T-0003-open.md"), 3)
	readDir = func(p string) ([]os.DirEntry, error) { de, err := os.ReadDir(p); slices.Reverse(de); return de, err }
	got, _ = Walk(dir)
	check(t, "order", len(got) == 3, got[0].Name == "T-0001-open.md", got[1].Name == "T-0002-open.md", got[2].Name == "T-0003-open.md")
	sourceReadable = func(p string) bool { return p != p1 && store.SourceReadable(p) }
	got, warns = Walk(dir)
	check(t, "not-readable", len(got) == 2, got[0].Name == "T-0002-open.md", len(warns) == 1, warns[0].Name == "T-0001-open.md", warns[0].Reason == store.ReasonNotReadable, fmt.Sprint(warns[0].Err) == "not readable")
	checkDirs(t, root)
}
func checkDirs(t *testing.T, root string) {
	readDir = func(p string) ([]os.DirEntry, error) {
		if p != root {
			return os.ReadDir(p)
		}
		return nil, &fs.PathError{Op: "readdir", Path: root, Err: fs.ErrPermission}
	}
	got, warns := Walk(root)
	check(t, "dir-read", len(got) == 2, got[0].Where == "archive", got[1].Where == "deleted", len(warns) == 1, warns[0].Name == root, warns[0].Where == "main", warns[0].Reason == store.ReasonDirRead, warns[0].Err != nil)
	readDir = os.ReadDir
	check(t, "rm", os.RemoveAll(filepath.Join(root, "archive")) == nil, os.WriteFile(filepath.Join(root, "archive"), []byte("x"), 0o600) == nil)
	check(t, "rm", os.RemoveAll(filepath.Join(root, "deleted")) == nil, os.WriteFile(filepath.Join(root, "deleted"), []byte("x"), 0o600) == nil)
	got, warns = Walk(root)
	check(t, "broken", len(got) == 1, len(warns) == 4)
	check(t, "broken-archive", warns[2].Name == filepath.Join(root, "archive"), warns[2].Where == "archive", warns[2].Reason == "archive-dir", warns[2].Err != nil)
	check(t, "broken-deleted", warns[3].Name == filepath.Join(root, "deleted"), warns[3].Where == "deleted", warns[3].Reason == "deleted-dir", warns[3].Err != nil)
}
