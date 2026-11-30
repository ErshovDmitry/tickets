package cli_test

// T-0249 CR4: granular registry error localization (plan §2): a typed
// paths.RegistryError renders its specific localized message — no internal
// "paths:" prefix leaks, and the config path is named at most once.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// regAbsPath returns a platform-absolute path for registry fixtures: a
// Unix-literal "/a" is NOT absolute on Windows (filepath.IsAbs is false),
// which would fire the path-must-be-absolute error instead of the intended
// validation (T-0249 CR6).
func regAbsPath(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// regWriteRawRegistry writes a raw registry document into the sandbox.
func regWriteRawRegistry(t *testing.T, root, body string) {
	t.Helper()
	dir := regTicketConfigDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ticket.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestProjectsRegistryErrorMessages pins the specific localized message per
// registry failure kind (EN), exit 1 and empty stdout, and asserts the
// internal wrap prefix never leaks and the config path appears at most once.
func TestProjectsRegistryErrorMessages(t *testing.T) {
	// Fixture paths are absolute on every platform and JSON-quoted via
	// strconv.Quote below (Windows backslashes stay valid JSON).
	absA := regAbsPath(t, "store-cr4-a")
	absB := regAbsPath(t, "store-cr4-b")
	absDup := regAbsPath(t, "dup-store-cr4")
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{"bad version", `{"version":3,"projects":[]}`, "ticket: unsupported registry version 3 (expected 1 or 2)"},
		{"projects missing", `{"version":1}`, "ticket: registry is missing the projects key"},
		{"projects null", `{"version":1,"projects":null}`, "ticket: registry projects is null"},
		{"projects not array", `{"version":1,"projects":{}}`, "ticket: registry projects is not an array"},
		{"unknown field", `{"version":1,"projects":[],"extra":1}`, "ticket: unknown registry field: extra"},
		{"trailing JSON", `{"version":1,"projects":[]} {}`, "ticket: trailing JSON after the registry object"},
		{"empty name", `{"version":1,"projects":[{"name":"  ","path":` + strconv.Quote(absA) + `}]}`, `ticket: invalid registry project name: ""`},
		{"comma in name", `{"version":1,"projects":[{"name":"a,b","path":` + strconv.Quote(absA) + `}]}`, "ticket: registry project name must not contain a line break or a comma: a,b"},
		{"reserved name", `{"version":1,"projects":[{"name":"general","path":` + strconv.Quote(absA) + `}]}`, "ticket: project name general is reserved"},
		{"duplicate name", `{"version":1,"projects":[{"name":"alpha","path":` + strconv.Quote(absA) + `},{"name":"alpha","path":` + strconv.Quote(absB) + `}]}`, "ticket: duplicate project name in the registry: alpha"},
		{"duplicate path", `{"version":1,"projects":[{"name":"alpha","path":` + strconv.Quote(absDup) + `},{"name":"beta","path":` + strconv.Quote(absDup) + `}]}`, "ticket: duplicate project path in the registry: " + absDup},
		{"relative path", `{"version":1,"projects":[{"name":"alpha","path":"rel/store"}]}`, "ticket: registry project path must be absolute: rel/store"},
		{"description newline", `{"version":1,"projects":[{"name":"alpha","path":` + strconv.Quote(absA) + `,"description":"x\ny"}]}`, "ticket: registry project description must not contain a line break"},
		{"malformed JSON", `{`, "ticket: cannot read registry"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := regSandbox(t)
			regWriteRawRegistry(t, root, tt.body)
			code, stdout, stderr := runRegCLI(t, []string{"projects"}, map[string]string{"TICKET_LANG": "en"})
			if code != 1 {
				t.Fatalf("projects = %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, tt.wantErr) {
				t.Errorf("stderr %q missing %q", stderr, tt.wantErr)
			}
			if strings.Contains(stderr, "paths:") {
				t.Errorf("stderr %q leaks the internal paths prefix", stderr)
			}
			configPath := filepath.Join(regTicketConfigDir(root), "ticket.json")
			if n := strings.Count(stderr, configPath); n > 1 {
				t.Errorf("stderr %q names the config path %d times, want at most 1", stderr, n)
			}
		})
	}
}

// TestProjectsRegistryReadNamesPathOnce pins CR5: an unreadable registry
// file (chmod 000) renders the localized read error naming the config path
// EXACTLY once — the *os.PathError cause is stripped to the bare errno, so
// the path embedded in the cause is not repeated. Skips where chmod cannot
// produce the condition (Windows, root).
func TestProjectsRegistryReadNamesPathOnce(t *testing.T) {
	skipRootOrWindows(t)
	root := regSandbox(t)
	regWriteRegistry(t, root, "")
	configPath := filepath.Join(regTicketConfigDir(root), "ticket.json")
	if err := os.Chmod(configPath, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(configPath, 0o644) })
	code, stdout, stderr := runRegCLI(t, []string{"projects"}, map[string]string{"TICKET_LANG": "en"})
	if code != 1 {
		t.Fatalf("projects = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if n := strings.Count(stderr, configPath); n != 1 {
		t.Errorf("stderr %q names the config path %d times, want exactly 1", stderr, n)
	}
	if !strings.Contains(stderr, "permission denied") {
		t.Errorf("stderr %q missing the bare errno cause", stderr)
	}
	if strings.Contains(stderr, "paths:") {
		t.Errorf("stderr %q leaks the internal paths prefix", stderr)
	}
}

// TestProjectsRegistryErrorMessagesRU pins the RU rendering of the granular
// messages (plan §6: RU/EN parity).
func TestProjectsRegistryErrorMessagesRU(t *testing.T) {
	absA := regAbsPath(t, "store-cr4-a")
	absB := regAbsPath(t, "store-cr4-b")
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{"bad version", `{"version":3,"projects":[]}`, "ticket: неподдерживаемая версия реестра 3 (ожидается 1 или 2)"},
		{"duplicate name", `{"version":1,"projects":[{"name":"alpha","path":` + strconv.Quote(absA) + `},{"name":"alpha","path":` + strconv.Quote(absB) + `}]}`, "ticket: дубликат имени проекта в реестре: alpha"},
		{"unknown field", `{"version":1,"projects":[],"extra":1}`, "ticket: неизвестное поле реестра: extra"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := regSandbox(t)
			regWriteRawRegistry(t, root, tt.body)
			code, stdout, stderr := runRegCLI(t, []string{"projects"}, map[string]string{"TICKET_LANG": "ru"})
			if code != 1 {
				t.Fatalf("projects = %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, tt.wantErr) {
				t.Errorf("stderr %q missing %q", stderr, tt.wantErr)
			}
			if strings.Contains(stderr, "paths:") {
				t.Errorf("stderr %q leaks the internal paths prefix", stderr)
			}
		})
	}
}
