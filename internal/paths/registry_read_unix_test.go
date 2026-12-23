//go:build unix

package paths

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// WHY: TestLoadRegistryFollowsSymlinkedConfigDir pins the accepted risk T-0023 —
// reading follows a symlinked config directory on purpose, and closing it later
// must update docs/security-accepted-risks.md §(e) and this test together.
func TestLoadRegistryFollowsSymlinkedConfigDir(t *testing.T) {
	configDir := withConfigDir(t)
	before, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry without symlink: %v", err)
	}
	if len(before.Projects) != 0 {
		t.Fatalf("projects without symlink = %d, want 0 (config has no ticket dir yet)", len(before.Projects))
	}

	victim := t.TempDir()
	projectDir := t.TempDir()
	data, err := json.Marshal(map[string]any{
		"version": 2,
		"projects": []map[string]string{
			{"name": "alpha", "path": projectDir},
		},
	})
	if err != nil {
		t.Fatalf("marshal registry: %v", err)
	}
	if err := os.WriteFile(filepath.Join(victim, registryFileName), data, 0o600); err != nil {
		t.Fatalf("write victim ticket.json: %v", err)
	}
	if err := os.Symlink(victim, filepath.Join(configDir, registryConfigDir)); err != nil {
		t.Skipf("cannot create a symlink in this environment: %v", err)
	}

	reg, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry through symlink: %v", err)
	}
	if len(reg.Projects) != 1 {
		t.Fatalf("projects through symlink = %d, want 1", len(reg.Projects))
	}
	if got := reg.Projects[0]; got.Name != "alpha" || got.Path != projectDir {
		t.Errorf("project = %+v, want name=alpha path=%q from the symlink target", got, projectDir)
	}
}
