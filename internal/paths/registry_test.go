package paths

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withConfigDir points the userConfigDir seam at a fresh sandbox and
// returns it. The seam is process-global, so tests using it must stay
// sequential (no t.Parallel).
func withConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	prev := userConfigDir
	userConfigDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { userConfigDir = prev })
	return dir
}

// breakConfigDir makes the userConfigDir seam fail for the test.
func breakConfigDir(t *testing.T) {
	t.Helper()
	prev := userConfigDir
	userConfigDir = func() (string, error) { return "", errors.New("no config home") }
	t.Cleanup(func() { userConfigDir = prev })
}

// registryJSON marshals a well-formed v1 registry document.
func registryJSON(t *testing.T, projects any) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{"version": 1, "projects": projects})
	if err != nil {
		t.Fatalf("marshal registry: %v", err)
	}
	return string(data)
}

// writeRegistryFile writes content as the registry file under configDir.
func writeRegistryFile(t *testing.T, configDir, content string) {
	t.Helper()
	dir := filepath.Join(configDir, registryConfigDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q): %v", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, registryFileName), []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile registry: %v", err)
	}
}

// entry builds one registry project object for registryJSON.
func entry(name, path string) map[string]string {
	return map[string]string{"name": name, "path": path}
}

// TestRegistryPaths pins the on-disk locations derived from the
// userConfigDir seam: config at <dir>/ticket/ticket.json, the built-in
// general store at <dir>/ticket/tickets.
func TestRegistryPaths(t *testing.T) {
	configDir := withConfigDir(t)
	got, err := RegistryPath()
	if err != nil {
		t.Fatalf("RegistryPath: %v", err)
	}
	if want := filepath.Join(configDir, "ticket", "ticket.json"); got != want {
		t.Errorf("RegistryPath = %q, want %q", got, want)
	}
	general, err := GeneralStoreDir()
	if err != nil {
		t.Fatalf("GeneralStoreDir: %v", err)
	}
	if want := filepath.Join(configDir, "ticket", "tickets"); general != want {
		t.Errorf("GeneralStoreDir = %q, want %q", general, want)
	}
}

// TestLoadRegistryAbsent pins the absent-file contract: an empty registry,
// never an error.
func TestLoadRegistryAbsent(t *testing.T) {
	withConfigDir(t)
	reg, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry with absent file: %v", err)
	}
	if reg == nil || len(reg.Projects) != 0 {
		t.Errorf("LoadRegistry = %+v, want empty registry", reg)
	}
}

// TestLoadRegistryValid covers a valid v1 file: one entry loads with the
// TrimSpace-normalized name, the verbatim (never Clean-ed) path and the
// description. A case-variant of the reserved name ("General") is allowed.
func TestLoadRegistryValid(t *testing.T) {
	configDir := withConfigDir(t)
	store := filepath.Join(t.TempDir(), "proj", ".", "store") // redundant element stays verbatim
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{
		{"name": "  alpha  ", "path": store, "description": "Alpha tracker"},
		{"name": "General", "path": filepath.Join(t.TempDir(), "other")},
	}))
	reg, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry: %v", err)
	}
	if len(reg.Projects) != 2 {
		t.Fatalf("len(Projects) = %d, want 2", len(reg.Projects))
	}
	p := reg.Projects[0]
	if p.Name != "alpha" {
		t.Errorf("Name = %q, want TrimSpace-normalized %q", p.Name, "alpha")
	}
	if p.Path != store {
		t.Errorf("Path = %q, want verbatim %q (no auto-Clean)", p.Path, store)
	}
	if p.Description != "Alpha tracker" {
		t.Errorf("Description = %q, want %q", p.Description, "Alpha tracker")
	}
	if reg.Projects[1].Name != "General" {
		t.Errorf("Name = %q, want case-sensitive non-reserved %q", reg.Projects[1].Name, "General")
	}
}

// TestLoadRegistryInvalidDocument pins the strict-schema rejections at the
// document level: every case must fail with ErrRegistryInvalid and never
// panic.
func TestLoadRegistryInvalidDocument(t *testing.T) {
	configDir := withConfigDir(t)
	tests := []struct {
		name    string
		content string
		hint    string
	}{
		{"empty file", "", "EOF"},
		{"top-level array", `[]`, "cannot unmarshal array"},
		{"unknown field", `{"version":1,"projects":[],"extra":1}`, "unknown field"},
		{"trailing JSON", `{"version":1,"projects":[]} {}`, "trailing data"},
		{"trailing ]", `{"version":1,"projects":[]}]`, "trailing data"},
		{"trailing }", `{"version":1,"projects":[]}}`, "trailing data"},
		{"version 0 (missing)", `{"projects":[]}`, "unsupported version 0"},
		{"version 2", `{"version":2,"projects":[]}`, "unsupported version 2"},
		{"projects absent", `{"version":1}`, `"projects" is required`},
		{"projects null", `{"version":1,"projects":null}`, `"projects" is required`},
		{"projects non-array", `{"version":1,"projects":{}}`, `"projects" is required`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			writeRegistryFile(t, configDir, tt.content)
			reg, err := LoadRegistry()
			if reg != nil {
				t.Errorf("LoadRegistry = %+v, want nil on schema error", reg)
			}
			if !errors.Is(err, ErrRegistryInvalid) {
				t.Fatalf("err = %v, want errors.Is ErrRegistryInvalid", err)
			}
			if !strings.Contains(err.Error(), tt.hint) {
				t.Errorf("err = %q, want hint %q", err, tt.hint)
			}
		})
	}
}

// TestLoadRegistryInvalidEntry pins the per-entry validation errors
// (plan §2). Paths are built inside the test sandbox so the general-store
// duplicate case uses the real built-in location.
func TestLoadRegistryInvalidEntry(t *testing.T) {
	configDir := withConfigDir(t)
	root := t.TempDir()
	general := filepath.Join(configDir, registryConfigDir, generalStoreDirName)
	dup := filepath.Join(root, "dup")
	tests := []struct {
		name     string
		projects []map[string]string
		hint     string
	}{
		{"duplicate name", []map[string]string{entry("alpha", filepath.Join(root, "a")), entry("alpha", filepath.Join(root, "b"))}, `duplicate name "alpha"`},
		{"duplicate name after TrimSpace", []map[string]string{entry(" alpha ", filepath.Join(root, "a")), entry("alpha", filepath.Join(root, "b"))}, `duplicate name "alpha"`},
		{"duplicate path", []map[string]string{entry("alpha", dup), entry("beta", dup)}, "duplicates projects[0]"},
		{"duplicate path via Clean spelling", []map[string]string{entry("alpha", dup), entry("beta", dup+string(filepath.Separator))}, "duplicates projects[0]"},
		{"path is built-in general store", []map[string]string{entry("alpha", general)}, "built-in general store"},
		{"reserved name general", []map[string]string{entry("general", filepath.Join(root, "a"))}, `name "general" is reserved`},
		{"relative path", []map[string]string{entry("alpha", filepath.Join("rel", "store"))}, "not absolute"},
		{"tilde path", []map[string]string{entry("alpha", "~/store")}, "not absolute"},
		{"empty path", []map[string]string{entry("alpha", "")}, "path is empty"},
		{"empty name", []map[string]string{entry("", filepath.Join(root, "a"))}, "name is empty"},
		{"whitespace name", []map[string]string{entry("   ", filepath.Join(root, "a"))}, "name is empty"},
		{"CR in name", []map[string]string{entry("al\rpha", filepath.Join(root, "a"))}, "contains CR/LF"},
		{"LF in name", []map[string]string{entry("al\npha", filepath.Join(root, "a"))}, "contains CR/LF"},
		{"comma in name", []map[string]string{entry("a,b", filepath.Join(root, "a"))}, "contains a comma"},
		{"CR/LF in description", []map[string]string{{"name": "alpha", "path": filepath.Join(root, "a"), "description": "x\ny"}}, "description contains CR/LF"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			writeRegistryFile(t, configDir, registryJSON(t, tt.projects))
			reg, err := LoadRegistry()
			if reg != nil {
				t.Errorf("LoadRegistry = %+v, want nil on entry error", reg)
			}
			if !errors.Is(err, ErrRegistryInvalid) {
				t.Fatalf("err = %v, want errors.Is ErrRegistryInvalid", err)
			}
			if !strings.Contains(err.Error(), tt.hint) {
				t.Errorf("err = %q, want hint %q", err, tt.hint)
			}
		})
	}
}

// TestLoadRegistryConfigDirError pins the os.UserConfigDir seam failure:
// RegistryPath, GeneralStoreDir and LoadRegistry all report
// ErrRegistryUnavailable.
func TestLoadRegistryConfigDirError(t *testing.T) {
	breakConfigDir(t)
	if _, err := RegistryPath(); !errors.Is(err, ErrRegistryUnavailable) {
		t.Errorf("RegistryPath err = %v, want errors.Is ErrRegistryUnavailable", err)
	}
	if _, err := GeneralStoreDir(); !errors.Is(err, ErrRegistryUnavailable) {
		t.Errorf("GeneralStoreDir err = %v, want errors.Is ErrRegistryUnavailable", err)
	}
	if _, err := LoadRegistry(); !errors.Is(err, ErrRegistryUnavailable) {
		t.Errorf("LoadRegistry err = %v, want errors.Is ErrRegistryUnavailable", err)
	}
}
