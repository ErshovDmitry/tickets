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
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func rightsWant(t *testing.T, got, want os.FileMode) {
	t.Helper()
	if got != want {
		t.Fatalf("mode = %o, want %o", got, want)
	}
}
func rightsPath(t *testing.T, path string, mode os.FileMode, content bool) {
	t.Helper()
	if content {
		rightsMust(t, os.WriteFile(path, []byte("x"), mode))
	} else {
		rightsMust(t, os.MkdirAll(path, mode))
	}
	rightsMust(t, os.Chmod(path, mode))
}
func rightsFixture21(t *testing.T) (string, []Source) {
	t.Helper()
	root := t.TempDir()
	rightsPath(t, root, 0o755, false)
	rightsPath(t, filepath.Join(root, "T-0001-open.md"), 0o644, true)
	rightsPath(t, filepath.Join(root, "deleted"), 0o750, false)
	rightsPath(t, filepath.Join(root, "deleted", "T-0002-deleted.md"), 0o644, true)
	sources, _ := Walk(root)
	if len(sources) != 2 {
		t.Fatalf("fixture sources = %d, want 2", len(sources))
	}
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
	external := filepath.Join(t.TempDir(), "T-0003-open.md")
	rightsPath(t, external, 0o644, true)
	link := filepath.Join(root, "T-0004-open.md")
	rightsMust(t, os.Symlink(main, link))
	for _, tc := range map[string][]Source{"external": {{Name: "T-0003-open.md", Path: external}}, "empty": nil, "symlink": {{Name: "T-0004-open.md", Path: link}}} {
		if got := indexTempMode(root, tc); got != 0o600 {
			t.Fatalf("mode = %o, want 600", got)
		}
	}
}
func TestRights_TempMode(t *testing.T) {
	root, sources := rightsFixture21(t)
	path := filepath.Join(root, ".ticket-index.gob.tmp")
	f, err := createIndexTemp(path, root, sources)
	rightsMust(t, err)
	info, err := f.Stat()
	rightsMust(t, err)
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("temp mode = %o, want restrictive", info.Mode().Perm())
	}
	if _, err := createIndexTemp(path, root, sources); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("second create error = %v, want ErrExist", err)
	}
	rightsMust(t, f.Close())
	rightsMust(t, os.Remove(path))
}
func TestRights_ACLAndFailures(t *testing.T) {
	root, sources := rightsFixture21(t)
	rightsMust(t, os.Chmod(filepath.Join(root, "deleted"), 0o755))
	origGet, origLstat := rightsGetxattr, rightsLstat
	t.Cleanup(func() { rightsGetxattr, rightsLstat = origGet, origLstat })
	cases := []struct {
		name string
		err  error
		want os.FileMode
	}{
		{"acl", nil, 0o600}, {"error", errors.New("boom"), 0o600},
		{"enodata", errNoAttr, 0o644}, {"enotsup", unix.ENOTSUP, 0o644},
		{"eopnotsupp", unix.EOPNOTSUPP, 0o644},
	}
	for _, tc := range cases {
		rightsGetxattr = func(string, string, []byte) (int, error) { return 0, tc.err }
		rightsWant(t, indexTempMode(root, sources), tc.want)
	}
	rightsGetxattr = origGet
	rightsLstat = func(string) (os.FileInfo, error) { return nil, errors.New("stat failed") }
	rightsWant(t, indexTempMode(root, sources), 0o600)
}
func TestRights_POSIXACL(t *testing.T) {
	for _, tool := range []string{"setfacl", "getfattr"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s unavailable: %v", tool, err)
		}
	}
	u, err := user.Current()
	rightsMust(t, err)
	root := t.TempDir()
	rightsPath(t, root, 0o755, false)
	ticket := filepath.Join(root, "T-0001-open.md")
	rightsPath(t, ticket, 0o644, true)
	if out, err := exec.Command("setfacl", "-m", "u:"+u.Username+":r,g::---", ticket).CombinedOutput(); err != nil {
		t.Skipf("setfacl failed: %v: %s", err, out)
	}
	if out, err := exec.Command("getfattr", "-n", "system.posix_acl_access", ticket).CombinedOutput(); err != nil {
		t.Skipf("POSIX ACL xattr unavailable: %v: %s", err, out)
	}
	sources := []Source{{Name: "T-0001-open.md", Path: ticket}}
	rightsWant(t, indexTempMode(root, sources), 0o600)
	path := filepath.Join(root, ".ticket-index.gob.tmp")
	f, err := createIndexTemp(path, root, sources)
	rightsMust(t, err)
	info, err := f.Stat()
	rightsMust(t, err)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("acl temp mode = %o, want 600", info.Mode().Perm())
	}
	rightsMust(t, f.Close())
	rightsMust(t, os.Remove(path))
}
