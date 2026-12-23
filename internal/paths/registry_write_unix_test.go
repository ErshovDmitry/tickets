//go:build unix

package paths

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSaveRegistryPermissions pins AC2: the registry file is 0600 and its
// directory 0700. The bits are Unix-only — on Windows the %APPDATA% tree
// inherits the user's ACL instead, which is why this test is tagged.
func TestSaveRegistryPermissions(t *testing.T) {
	configDir := withConfigDir(t)
	if _, err := SaveRegistry(func(registry *Registry) error {
		addProject(registry, Project{Name: "alpha", Path: t.TempDir()}, "начало")
		return nil
	}); err != nil {
		t.Fatalf("SaveRegistry: %v", err)
	}
	dir := filepath.Join(configDir, registryConfigDir)
	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if got := dirInfo.Mode().Perm(); got != 0o700 {
		t.Errorf("dir mode = %o, want 700", got)
	}
	fileInfo, err := os.Stat(filepath.Join(dir, registryFileName))
	if err != nil {
		t.Fatalf("stat file: %v", err)
	}
	if got := fileInfo.Mode().Perm(); got != 0o600 {
		t.Errorf("file mode = %o, want 600", got)
	}
}

// TestSaveRegistryTightensExistingDir pins the mode of a directory that was
// already there: MkdirAll leaves an existing directory's mode alone, so a
// 0755 ticket directory (the general store's default, or an earlier version's)
// must be narrowed to 0700 by the write path instead of staying group-readable.
func TestSaveRegistryTightensExistingDir(t *testing.T) {
	configDir := withConfigDir(t)
	dir := filepath.Join(configDir, registryConfigDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("pre-create dir: %v", err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatalf("pre-create dir mode: %v", err)
	}
	if _, err := SaveRegistry(func(registry *Registry) error {
		addProject(registry, Project{Name: "alpha", Path: t.TempDir()}, "начало")
		return nil
	}); err != nil {
		t.Fatalf("SaveRegistry: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Errorf("dir mode of the pre-existing directory = %o, want 700", got)
	}
}

// TestSaveRegistryRefusesSymlinkedConfigDir pins T-0011: os.MkdirAll and
// os.Chmod follow a symlink, so a link planted at os.UserConfigDir()/ticket
// used to put ticket.json and its lock file into the link target and narrow
// the target's mode to 0700. The write path Lstats the config directory and
// refuses before any mutation (the validArchiveDir precedent).
func TestSaveRegistryRefusesSymlinkedConfigDir(t *testing.T) {
	configDir := withConfigDir(t)
	victim := t.TempDir()
	keep := filepath.Join(victim, "keep.txt")
	if err := os.WriteFile(keep, []byte("keep\n"), 0o600); err != nil {
		t.Fatalf("write keep.txt: %v", err)
	}
	if err := os.Chmod(victim, 0o777); err != nil {
		t.Fatalf("chmod the link target: %v", err)
	}
	link := filepath.Join(configDir, registryConfigDir)
	if err := os.Symlink(victim, link); err != nil {
		t.Skipf("cannot create a symlink in this environment: %v", err)
	}
	_, err := SaveRegistry(func(registry *Registry) error {
		addProject(registry, Project{Name: "alpha", Path: t.TempDir()}, "начало")
		return nil
	})
	if !errors.Is(err, ErrNotRealDir) {
		t.Fatalf("SaveRegistry through a symlinked config dir: got %v, want errors.Is ErrNotRealDir", err)
	}
	if !strings.Contains(err.Error(), link) {
		t.Errorf("refusal %q does not name the config dir %q", err, link)
	}
	if data, rerr := os.ReadFile(keep); rerr != nil || string(data) != "keep\n" {
		t.Errorf("keep.txt changed: data=%q err=%v", data, rerr)
	}
	assertOnlyEntry(t, victim, "keep.txt")
}

// TestSaveRegistryRefusalLeavesSymlinkTargetMode pins the privileged symptom
// of T-0011: the refused write must not narrow the mode of the directory the
// config symlink points at.
func TestSaveRegistryRefusalLeavesSymlinkTargetMode(t *testing.T) {
	configDir := withConfigDir(t)
	victim := t.TempDir()
	if err := os.Chmod(victim, 0o777); err != nil {
		t.Fatalf("chmod the link target: %v", err)
	}
	if err := os.Symlink(victim, filepath.Join(configDir, registryConfigDir)); err != nil {
		t.Skipf("cannot create a symlink in this environment: %v", err)
	}
	if _, err := SaveRegistry(func(registry *Registry) error {
		addProject(registry, Project{Name: "alpha", Path: t.TempDir()}, "начало")
		return nil
	}); !errors.Is(err, ErrNotRealDir) {
		t.Fatalf("SaveRegistry through a symlinked config dir: got %v, want errors.Is ErrNotRealDir", err)
	}
	info, err := os.Lstat(victim)
	if err != nil {
		t.Fatalf("lstat the link target: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o777 {
		t.Errorf("link target mode = %o, want 777 (the refusal must not chmod it)", got)
	}
}

// TestSaveRegistryConfigDirCases pins the two accepted shapes the symlink
// refusal must keep working: an existing real directory is written into and
// narrowed to 0700, a missing one is created 0700 (AC2).
func TestSaveRegistryConfigDirCases(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(t *testing.T, dir string)
	}{
		{"existing plain dir", func(t *testing.T, dir string) {
			t.Helper()
			if err := os.MkdirAll(dir, 0o777); err != nil {
				t.Fatalf("pre-create dir: %v", err)
			}
			if err := os.Chmod(dir, 0o777); err != nil {
				t.Fatalf("pre-create dir mode: %v", err)
			}
		}},
		{"missing dir", func(t *testing.T, dir string) { t.Helper() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configDir := withConfigDir(t)
			dir := filepath.Join(configDir, registryConfigDir)
			tt.prepare(t, dir)
			if _, err := SaveRegistry(func(registry *Registry) error {
				addProject(registry, Project{Name: "alpha", Path: t.TempDir()}, "начало")
				return nil
			}); err != nil {
				t.Fatalf("SaveRegistry with a %s: %v", tt.name, err)
			}
			if _, err := os.Stat(filepath.Join(dir, registryFileName)); err != nil {
				t.Errorf("registry file after a %s: %v", tt.name, err)
			}
			info, err := os.Stat(dir)
			if err != nil {
				t.Fatalf("stat dir: %v", err)
			}
			if got := info.Mode().Perm(); got != 0o700 {
				t.Errorf("dir mode with a %s = %o, want 700", tt.name, got)
			}
		})
	}
}

// assertOnlyEntry requires dir to hold exactly the named entry: no registry
// file, no lock file and no temp file left behind by a refused write.
func assertOnlyEntry(t *testing.T, dir, want string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 1 || names[0] != want {
		t.Errorf("%s holds %v, want only %q", dir, names, want)
	}
}
