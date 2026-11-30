package cli_test

// T-0255: refusals of `ticket projects add|edit|remove` (plan C3/C5 AC3,
// AC5, AC6). Every refusal is exit 1 and must leave the registry bytes
// untouched — the write path aborts before the atomic replace.

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestProjectsWriteRefusals covers the contract refusals: a missing
// --reason, an edit without fields, an edit that changes nothing, an unknown
// project name and the unknown-flag/arity guards.
func TestProjectsWriteRefusals(t *testing.T) {
	alpha := "/placeholder"
	tests := []struct {
		name    string
		args    []string
		wantErr string
		wantOut string
	}{
		{"edit without reason", []string{"projects", "edit", "alpha", "--description", "x"},
			"ticket: --reason is required for ticket projects edit", ""},
		{"remove without reason", []string{"projects", "remove", "alpha"},
			"ticket: --reason is required for ticket projects remove", ""},
		{"remove with blank reason", []string{"projects", "remove", "alpha", "--reason", "  "},
			"ticket: --reason is required for ticket projects remove", ""},
		{"edit without fields", []string{"projects", "edit", "alpha", "--reason", "r"},
			"ticket: ticket projects edit needs at least one of --path or --description", ""},
		{"edit same value", []string{"projects", "edit", "alpha", "--description", "Alpha tracker", "--reason", "r"},
			"ticket: project alpha: no fields changed", ""},
		{"edit unknown project", []string{"projects", "edit", "gamma", "--path", alpha, "--reason", "r"},
			"ticket: no such project in the registry: gamma", ""},
		{"remove unknown project", []string{"projects", "remove", "gamma", "--reason", "r"},
			"ticket: no such project in the registry: gamma", ""},
		{"unknown flag", []string{"projects", "add", "alpha", alpha, "--bogus", "x"},
			"ticket: unknown flag: --bogus", ""},
		{"glued flag value", []string{"projects", "add", "alpha", alpha, "--description=x"},
			"ticket: unknown flag: --description=x", ""},
		{"flag on wrong subcommand", []string{"projects", "remove", "alpha", "--path", alpha, "--reason", "r"},
			"ticket: unknown flag: --path", ""},
		{"missing positional", []string{"projects", "add", "alpha"},
			"", "ticket projects"},
		{"surplus positional", []string{"projects", "add", "alpha", alpha, "extra"},
			"ticket: unknown flag: extra", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := regSandbox(t)
			regWriteRegistry(t, root, regProjectJSON("alpha", filepath.Join(root, "alpha"), "Alpha tracker"))
			before := regRawRegistry(t, root)
			code, stdout, stderr := runRegCLI(t, argsForRoot(tt.args, root, alpha), map[string]string{"TICKET_LANG": "en"})
			if code != 1 {
				t.Fatalf("%v = %d, want 1 (stdout=%q stderr=%q)", tt.args, code, stdout, stderr)
			}
			if tt.wantErr != "" && !strings.Contains(stderr, tt.wantErr) {
				t.Errorf("stderr = %q, want %q", stderr, tt.wantErr)
			}
			if tt.wantOut != "" && !strings.Contains(stdout, tt.wantOut) {
				t.Errorf("stdout = %q, want %q", stdout, tt.wantOut)
			}
			if after := regRawRegistry(t, root); after != before {
				t.Errorf("registry changed by a refused command:\nbefore=%s\nafter=%s", before, after)
			}
		})
	}
}

// argsForRoot replaces the platform-independent placeholder path with a real
// absolute one: "/placeholder" is not absolute on Windows, which would fire
// the path-must-be-absolute refusal instead of the intended one.
func argsForRoot(args []string, root, placeholder string) []string {
	real := filepath.Join(root, "new")
	out := make([]string, 0, len(args))
	for _, a := range args {
		if a == placeholder {
			a = real
		}
		out = append(out, a)
	}
	return out
}

// TestProjectsAddValidationRefusals covers the shared ValidateProjects
// rules through the write path: a duplicate name, a relative path and the
// reserved name are refused before the file is replaced.
func TestProjectsAddValidationRefusals(t *testing.T) {
	tests := []struct {
		name    string
		args    func(root string) []string
		wantErr string
	}{
		{"duplicate name", func(root string) []string {
			return []string{"projects", "add", "alpha", filepath.Join(root, "beta")}
		}, "ticket: duplicate project name in the registry: alpha"},
		{"relative path", func(root string) []string {
			return []string{"projects", "add", "beta", "rel/store"}
		}, "ticket: registry project path must be absolute: rel/store"},
		{"reserved name", func(root string) []string {
			return []string{"projects", "add", "general", filepath.Join(root, "beta")}
		}, "ticket: project name general is reserved"},
		{"duplicate path via a trailing separator", func(root string) []string {
			return []string{"projects", "add", "beta", filepath.Join(root, "alpha") + string(filepath.Separator)}
		}, "ticket: duplicate project path in the registry: "},
		{"name with a line break", func(root string) []string {
			return []string{"projects", "add", "be\nta", filepath.Join(root, "beta")}
		}, "ticket: registry project name must not contain a line break or a comma: "},
		{"name with a carriage return", func(root string) []string {
			return []string{"projects", "add", "be\rta", filepath.Join(root, "beta")}
		}, "ticket: registry project name must not contain a line break or a comma: "},
		{"description with CR/LF", func(root string) []string {
			return []string{"projects", "add", "beta", filepath.Join(root, "beta"), "--description", "x\r\ny"}
		}, "ticket: registry project description must not contain a line break: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := regSandbox(t)
			regWriteRegistry(t, root, regProjectJSON("alpha", filepath.Join(root, "alpha"), "Alpha tracker"))
			before := regRawRegistry(t, root)
			code, stdout, stderr := runRegCLI(t, tt.args(root), map[string]string{"TICKET_LANG": "en"})
			if code != 1 {
				t.Fatalf("code = %d, want 1 (stdout=%q stderr=%q)", code, stdout, stderr)
			}
			if !strings.Contains(stderr, tt.wantErr) {
				t.Errorf("stderr = %q, want %q", stderr, tt.wantErr)
			}
			if after := regRawRegistry(t, root); after != before {
				t.Errorf("registry changed by a refused add:\nbefore=%s\nafter=%s", before, after)
			}
		})
	}
}

// TestProjectsWriteBrokenRegistry covers AC5/AC6: a registry that fails
// strict decoding or carries an unsupported version is never overwritten —
// the bytes stay identical and the exit is 1.
func TestProjectsWriteBrokenRegistry(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{"malformed JSON", `{`, "ticket: cannot read registry"},
		{"unknown field", `{"version":1,"projects":[],"extra":1}`, "ticket: unknown registry field: extra"},
		{"unsupported version", `{"version":3,"projects":[]}`, "ticket: unsupported registry version 3 (expected 1 or 2)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := regSandbox(t)
			regWriteRawRegistry(t, root, tt.body)
			code, stdout, stderr := runRegCLI(t, []string{
				"projects", "add", "alpha", filepath.Join(root, "alpha"), "--reason", "r",
			}, map[string]string{"TICKET_LANG": "en"})
			if code != 1 {
				t.Fatalf("code = %d, want 1 (stdout=%q)", code, stdout)
			}
			if !strings.Contains(stderr, tt.wantErr) {
				t.Errorf("stderr = %q, want %q", stderr, tt.wantErr)
			}
			if after := regRawRegistry(t, root); after != tt.body {
				t.Errorf("registry bytes changed: got %q, want %q", after, tt.body)
			}
		})
	}
}

// TestProjectsWriteRefusalsRU pins the RU rendering of the new refusals.
func TestProjectsWriteRefusalsRU(t *testing.T) {
	tests := []struct {
		name    string
		args    func(root string) []string
		wantErr string
	}{
		{"reason required", func(root string) []string {
			return []string{"projects", "edit", "alpha", "--description", "x"}
		}, "ticket: для ticket projects edit обязателен --reason"},
		{"unknown project", func(root string) []string {
			return []string{"projects", "remove", "gamma", "--reason", "r"}
		}, "ticket: такого проекта нет в реестре: gamma"},
		{"no change", func(root string) []string {
			return []string{"projects", "edit", "alpha", "--path", filepath.Join(root, "moved"), "--reason", "r"}
		}, "ticket: проект alpha: ни одно поле не изменилось"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := regSandbox(t)
			regWriteRegistry(t, root, regProjectJSON("alpha", filepath.Join(root, "moved"), ""))
			code, _, stderr := runRegCLI(t, tt.args(root), map[string]string{"TICKET_LANG": "ru"})
			if code != 1 {
				t.Fatalf("code = %d, want 1 (stderr=%q)", code, stderr)
			}
			if !strings.Contains(stderr, tt.wantErr) {
				t.Errorf("stderr = %q, want %q", stderr, tt.wantErr)
			}
		})
	}
}
