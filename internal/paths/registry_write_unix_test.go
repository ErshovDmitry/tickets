//go:build unix

package paths

import (
	"os"
	"path/filepath"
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
