package cli_test

// T-0249: the multi-store list error matrix (plan §4/§6): every
// usage/config/unknown-name error exits 1 with EMPTY stdout — the error is
// reported before any output. The happy paths live in
// cmd_list_multi_test.go.

import (
	"strings"
	"testing"
)

// TestListMultiUsageErrors covers the flag-combination refusals: repeated
// store name, empty element, unknown name, both scope flags, a repeated
// scope flag, a missing --stores value and multi+--json.
func TestListMultiUsageErrors(t *testing.T) {
	multiFixture(t)
	for _, tc := range []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"repeated store name", []string{"list", "--stores", "alpha,alpha"},
			"ticket: repeated store name: alpha"},
		{"empty element", []string{"list", "--stores", "alpha,,beta"},
			"ticket: a store name in --stores must not be empty"},
		{"trailing empty element", []string{"list", "--stores", "alpha,"},
			"ticket: a store name in --stores must not be empty"},
		{"unknown name", []string{"list", "--stores", "gamma"},
			"ticket: unknown store: gamma"},
		{"both scope flags", []string{"list", "--all-projects", "--stores", "alpha"},
			"ticket: --all-projects and --stores are mutually exclusive"},
		{"repeated --stores", []string{"list", "--stores", "alpha", "--stores", "beta"},
			"ticket: repeated flag --stores"},
		{"repeated --all-projects", []string{"list", "--all-projects", "--all-projects"},
			"ticket: repeated flag --all-projects"},
		{"missing --stores value", []string{"list", "--stores"},
			"ticket: flag --stores requires a value"},
		{"all-projects with --json", []string{"list", "--all-projects", "--json"},
			"ticket: --json cannot be combined with --all-projects or --stores"},
		{"stores with --json", []string{"list", "--stores", "alpha", "--json"},
			"ticket: --json cannot be combined with --all-projects or --stores"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runRegCLI(t, tc.args, map[string]string{"TICKET_LANG": "en"})
			if code != 1 {
				t.Fatalf("%v = %d, want 1", tc.args, code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty (error before any output)", stdout)
			}
			if !strings.Contains(stderr, tc.wantErr) {
				t.Errorf("stderr %q missing %q", stderr, tc.wantErr)
			}
		})
	}
}

// TestListMultiUsageErrorsRU spot-checks the RU localization of the scope
// errors (plan §6: RU/EN parity).
func TestListMultiUsageErrorsRU(t *testing.T) {
	multiFixture(t)
	code, stdout, stderr := runRegCLI(t, []string{"list", "--stores", "alpha,alpha"}, map[string]string{})
	if code != 1 {
		t.Fatalf("list --stores alpha,alpha = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "повторяющееся имя хранилища: alpha") {
		t.Errorf("stderr %q missing the RU duplicate-name error", stderr)
	}
}

// TestListMultiBrokenRegistry pins the localized exit 1 for a scoped list
// on a broken registry (plan §2/§6), before any output.
func TestListMultiBrokenRegistry(t *testing.T) {
	root := regSandbox(t)
	regWriteBrokenRegistry(t, root)
	code, stdout, stderr := runRegCLI(t, []string{"list", "--all-projects"}, map[string]string{"TICKET_LANG": "en"})
	if code != 1 {
		t.Fatalf("list --all-projects = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "cannot read registry") {
		t.Errorf("stderr %q missing the localized registry error", stderr)
	}
}
