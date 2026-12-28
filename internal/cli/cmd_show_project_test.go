package cli_test

// T-0249: tests for `ticket show N --project P` (plan §4/§6): store
// selection from a foreign cwd, the general store, the selector refusals
// (unknown/stale/missing value/repeat/glued → 1), the in-store duplicate
// (→ 2), the preserved --json/--section modes and the legacy no-selector
// behaviour (extra args → warning + 0).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// showFixture builds the general + alpha stores and registers alpha plus
// the missing beta; it returns the sandbox root and the alpha store dir.
func showFixture(t *testing.T) (root, alpha string) {
	t.Helper()
	root = regSandbox(t)
	gen := regMakeStore(t, regGeneralDir(root))
	writeStoreTicket(t, gen, "T-0001-open.md", 1, "open", "BUG", "normal", "General ticket", "general")
	alpha = regMakeStore(t, filepath.Join(root, "alpha", "tickets"))
	writeStoreTicket(t, alpha, "T-0001-open.md", 1, "open", "BUG", "normal", "Alpha ticket", "alpha")
	regWriteRegistry(t, root,
		regProjectJSON("alpha", alpha, "")+","+regProjectJSON("beta", filepath.Join(root, "beta", "tickets"), ""))
	return root, alpha
}

// readTicketFile reads a fixture ticket file for byte comparison.
func readTicketFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestShowProjectSelectsStore pins the core matrix case (plan §6): the
// selector picks exactly the named store — alpha's ticket from any cwd,
// and the built-in general store works too. Plain ticket bytes are
// unchanged.
func TestShowProjectSelectsStore(t *testing.T) {
	root, alpha := showFixture(t)
	code, stdout, stderr := runRegCLI(t, []string{"show", "1", "--project", "alpha"}, map[string]string{})
	if code != 0 {
		t.Fatalf("show 1 --project alpha = %d, want 0; stderr: %q", code, stderr)
	}
	if want := readTicketFile(t, filepath.Join(alpha, "T-0001-open.md")); stdout != want {
		t.Errorf("stdout = %q, want the alpha ticket bytes %q", stdout, want)
	}
	code, stdout, stderr = runRegCLI(t, []string{"show", "1", "--project", "general"}, map[string]string{})
	if code != 0 {
		t.Fatalf("show 1 --project general = %d, want 0; stderr: %q", code, stderr)
	}
	if want := readTicketFile(t, filepath.Join(regGeneralDir(root), "T-0001-open.md")); stdout != want {
		t.Errorf("stdout = %q, want the general ticket bytes %q", stdout, want)
	}
	assertIndexMissing(t, alpha)
	assertIndexMissing(t, regGeneralDir(root))
}

// TestShowProjectForeignCWD runs the selector from a foreign temp cwd as a
// subprocess (plan §4: the command bypasses the mandatory cwd resolve).
func TestShowProjectForeignCWD(t *testing.T) {
	requireBin(t)
	root := t.TempDir()
	alpha := regMakeStore(t, filepath.Join(root, "alpha", "tickets"))
	writeStoreTicket(t, alpha, "T-0001-open.md", 1, "open", "BUG", "normal", "Alpha ticket", "alpha")
	regWriteRegistry(t, root, regProjectJSON("alpha", alpha, ""))
	out, stderr, code := runBinEnv(t, ticketBin, t.TempDir(), "", regHomeEnv(root),
		"show", "1", "--project", "alpha")
	if code != 0 {
		t.Fatalf("show 1 --project alpha = %d, want 0; stderr: %q", code, stderr)
	}
	if !strings.Contains(out, "Alpha ticket") {
		t.Errorf("stdout %q missing the alpha ticket", out)
	}
}

// TestShowProjectSelectorErrors covers the selector refusals (plan §4/§6):
// unknown, stale, missing value, repeat and the glued form all exit 1
// before any output.
func TestShowProjectSelectorErrors(t *testing.T) {
	showFixture(t)
	for _, tc := range []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"unknown project", []string{"show", "1", "--project", "gamma"},
			"ticket: unknown project: gamma"},
		{"stale project", []string{"show", "1", "--project", "beta"},
			"ticket: project beta was moved or deleted"},
		{"missing value", []string{"show", "1", "--project"},
			"ticket: flag --project requires a value"},
		{"repeated flag", []string{"show", "1", "--project", "alpha", "--project", "beta"},
			"ticket: repeated flag --project"},
		{"glued form", []string{"show", "1", "--project=alpha"},
			"ticket: flag --project does not support the --project=name form"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runRegCLI(t, tc.args, map[string]string{"TICKET_LANG": "en"})
			if code != 1 {
				t.Fatalf("%v = %d, want 1", tc.args, code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, tc.wantErr) {
				t.Errorf("stderr %q missing %q", stderr, tc.wantErr)
			}
		})
	}
}

// TestShowProjectGeneralStale pins the stale refusal for the built-in
// general store (plan §2): a missing general dir is stale on access.
func TestShowProjectGeneralStale(t *testing.T) {
	root := regSandbox(t)
	regWriteRegistry(t, root, "") // no general dir created
	code, stdout, stderr := runRegCLI(t, []string{"show", "1", "--project", "general"},
		map[string]string{"TICKET_LANG": "en"})
	if code != 1 {
		t.Fatalf("show 1 --project general = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "ticket: project general was moved or deleted") {
		t.Errorf("stderr %q missing the stale diagnostic", stderr)
	}
}

// TestShowProjectBrokenRegistry pins the localized exit 1 for the selector
// on a broken registry (plan §2/§6).
func TestShowProjectBrokenRegistry(t *testing.T) {
	root := regSandbox(t)
	regWriteBrokenRegistry(t, root)
	code, stdout, stderr := runRegCLI(t, []string{"show", "1", "--project", "alpha"},
		map[string]string{"TICKET_LANG": "en"})
	if code != 1 {
		t.Fatalf("show 1 --project alpha = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "cannot read registry") {
		t.Errorf("stderr %q missing the localized registry error", stderr)
	}
}

// TestShowProjectDuplicate pins the in-store duplicate exit 2 (plan §4):
// two files with the same number inside the selected store.
func TestShowProjectDuplicate(t *testing.T) {
	_, alpha := showFixture(t)
	writeStoreTicket(t, alpha, "T-0001-done.md", 1, "done", "BUG", "normal", "Alpha duplicate", "alpha")
	code, _, _ := runRegCLI(t, []string{"show", "1", "--project", "alpha"}, map[string]string{})
	if code != 2 {
		t.Fatalf("show 1 --project alpha with a duplicate = %d, want 2", code)
	}
}

// TestShowProjectModesPreserved pins the preserved --json/--section modes
// (plan §4/§6) on the selected store.
func TestShowProjectModesPreserved(t *testing.T) {
	showFixture(t)
	code, stdout, stderr := runRegCLI(t, []string{"show", "1", "--project", "alpha", "--json"}, map[string]string{})
	if code != 0 {
		t.Fatalf("show --json = %d, want 0; stderr: %q", code, stderr)
	}
	if !strings.Contains(stdout, `"number":1`) || !strings.Contains(stdout, "Alpha ticket") {
		t.Errorf("--json stdout %q missing the alpha ticket payload", stdout)
	}
	code, stdout, stderr = runRegCLI(t, []string{"show", "1", "--project", "alpha", "--section", "summary"}, map[string]string{})
	if code != 0 {
		t.Fatalf("show --section = %d, want 0; stderr: %q", code, stderr)
	}
	if stdout != "Alpha ticket\n" {
		t.Errorf("--section stdout = %q, want the summary body", stdout)
	}
}

// TestShowLegacyExtraArgs pins the unchanged legacy behaviour without the
// selector (plan §4/§6): an extra argument is a warning, exit 0.
func TestShowLegacyExtraArgs(t *testing.T) {
	dir := newJSONTicketsDir(t)
	writeStoreTicket(t, dir, "T-0001-open.md", 1, "open", "BUG", "normal", "Plain ticket", "tickets")
	code, stdout, stderr := runRegCLI(t, []string{"show", "1", "junk"}, map[string]string{"TICKETS_DIR": dir})
	if code != 0 {
		t.Fatalf("show 1 junk = %d, want 0; stderr: %q", code, stderr)
	}
	if want := readTicketFile(t, filepath.Join(dir, "T-0001-open.md")); stdout != want {
		t.Errorf("stdout = %q, want the ticket bytes", stdout)
	}
	if !strings.Contains(stderr, "лишние аргументы игнорируются: junk") {
		t.Errorf("stderr %q missing the extra-args warning", stderr)
	}
}
