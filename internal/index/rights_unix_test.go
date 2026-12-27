//go:build unix

package index

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func rightsMust(t *testing.T, err error) {
	if err != nil {
		t.Fatal(err)
	}
}
func rightsWant(t *testing.T, got, want os.FileMode) {
	if got != want {
		t.Fatalf("mode = %o, want %o", got, want)
	}
}
func rightsPath(t *testing.T, path string, mode os.FileMode, content bool) {
	if content {
		rightsMust(t, os.WriteFile(path, []byte("x"), mode))
	} else {
		rightsMust(t, os.MkdirAll(path, mode))
	}
	rightsMust(t, os.Chmod(path, mode))
}
func rightsFixture21(t *testing.T) (string, []Source) {
	root := t.TempDir()
	rightsPath(t, root, 0o755, false)
	rightsPath(t, filepath.Join(root, "T-0001-open.md"), 0o644, true)
	rightsPath(t, filepath.Join(root, "deleted"), 0o750, false)
	rightsPath(t, filepath.Join(root, "deleted", "T-0002-deleted.md"), 0o644, true)
	sources, _ := Walk(root)
	return root, sources
}
func TestRights_Mode(t *testing.T) {
	root, sources := rightsFixture21(t)
	rightsWant(t, indexTempMode(root, sources), 0o600)
	rightsMust(t, os.Chmod(filepath.Join(root, "deleted"), 0o755))
	rightsWant(t, indexTempMode(root, sources), 0o644)
	main := filepath.Join(root, "T-0001-open.md")
	for _, tc := range []struct{ mode, want os.FileMode }{{0o600, 0o600}, {0o644, 0o644}} {
		rightsMust(t, os.Chmod(main, tc.mode))
		rightsWant(t, indexTempMode(root, sources), tc.want)
	}
	rightsMust(t, os.Chmod(root, 0o750))
	rightsWant(t, indexTempMode(root, sources), 0o600)
	rightsMust(t, os.Chmod(root, 0o755))
	base := filepath.Dir(root)
	rightsMust(t, os.Chmod(base, 0o755))
	extDir := filepath.Join(base, "ext")
	rightsPath(t, extDir, 0o755, false)
	external := filepath.Join(extDir, "T-0003-open.md")
	rightsPath(t, external, 0o644, true)
	link := filepath.Join(root, "T-0004-open.md")
	rightsMust(t, os.Symlink(main, link))
	for _, tc := range map[string][]Source{"external": {{Name: "T-0003-open.md", Path: external}}, "empty": nil, "symlink": {{Name: "T-0004-open.md", Path: link}}} {
		rightsWant(t, indexTempMode(root, tc), 0o600)
	}
}
func TestRights_TempMode(t *testing.T) {
	root, sources := rightsFixture21(t)
	path := filepath.Join(root, ".ticket-index.gob.tmp")
	f, err := createIndexTemp(path, root, sources)
	rightsMust(t, err)
	info, err := f.Stat()
	rightsMust(t, err)
	rightsWant(t, info.Mode().Perm()&0o077, 0)
	if _, err := createIndexTemp(path, root, sources); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("second create error = %v, want ErrExist", err)
	}
	rightsMust(t, f.Close())
	rightsMust(t, os.Remove(path))
}
func TestRights_ACLAndFailures(t *testing.T) {
	root, sources := rightsFixture21(t)
	deleted := filepath.Join(root, "deleted")
	rightsMust(t, os.Chmod(deleted, 0o755))
	origGet, origLstat := rightsGetxattr, rightsLstat
	t.Cleanup(func() { rightsGetxattr, rightsLstat = origGet, origLstat })
	cases := []struct {
		err  error
		want os.FileMode
	}{
		{nil, 0o600}, {errors.New("boom"), 0o600},
		{errNoAttr, 0o644}, {unix.ENOTSUP, 0o644}, {unix.EOPNOTSUPP, 0o644},
	}
	for _, tc := range cases {
		rightsGetxattr = func(string, string, []byte) (int, error) { return 0, tc.err }
		rightsWant(t, indexTempMode(root, sources), tc.want)
	}
	ticket := filepath.Join(root, "T-0001-open.md")
	seen := map[string]bool{}
	rightsGetxattr = func(p, a string, _ []byte) (int, error) { seen[p+"|"+a] = true; return 0, errNoAttr }
	rightsWant(t, indexTempMode(root, sources), 0o644)
	if !seen[ticket+"|"+aclAccessAttr] || !seen[ticket+"|"+aclDefaultAttr] || !seen[deleted+"|"+aclAccessAttr] || !seen[deleted+"|"+aclDefaultAttr] || !seen[root+"|"+aclAccessAttr] || !seen[root+"|"+aclDefaultAttr] {
		t.Fatal("getxattr not queried for both attrs on source and dirs")
	}
	rightsGetxattr = func(p, a string, _ []byte) (int, error) {
		if p == deleted && a == aclDefaultAttr {
			return 0, nil
		}
		return 0, errNoAttr
	}
	rightsWant(t, indexTempMode(root, sources), 0o600)
	rightsGetxattr, rightsLstat = origGet, func(string) (os.FileInfo, error) { return nil, errors.New("stat failed") }
	rightsWant(t, indexTempMode(root, sources), 0o600)
}
func TestRights_POSIXACL(t *testing.T) {
	u, err := user.Current()
	rightsMust(t, err)
	root := t.TempDir()
	rightsPath(t, root, 0o755, false)
	ticket := filepath.Join(root, "T-0001-open.md")
	rightsPath(t, ticket, 0o644, true)
	for _, c := range [][]string{{"setfacl", "-m", "u:" + u.Username + ":r,g::---", ticket}, {"getfattr", "-n", "system.posix_acl_access", ticket}} {
		if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			t.Skipf("%s failed: %v: %s", c[0], err, out)
		}
	}
	sources := []Source{{Name: "T-0001-open.md", Path: ticket}}
	rightsWant(t, indexTempMode(root, sources), 0o600)
	path := filepath.Join(root, ".ticket-index.gob.tmp")
	f, err := createIndexTemp(path, root, sources)
	rightsMust(t, err)
	info, err := f.Stat()
	rightsMust(t, err)
	rightsWant(t, info.Mode().Perm(), 0o600)
	rightsMust(t, f.Close())
	rightsMust(t, os.Remove(path))
}
