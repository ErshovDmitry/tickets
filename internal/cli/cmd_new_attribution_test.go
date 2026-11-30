package cli_test

// T-0249: uniform Project attribution for `ticket new` (plan §2/§3/§6):
// the built-in general store attributes "general", a registered store
// attributes its registry name through every resolve tier (flag, env, scan,
// registry), a broken registry degrades to the legacy basename with a
// warning, and existing ticket files are never rewritten.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// createdTicketProject runs `new` and returns the Project field of the
// created ticket file.
func createdTicketProject(t *testing.T, storeDir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(mustEval(t, storeDir), name))
	if err != nil {
		t.Fatalf("created ticket not readable: %v", err)
	}
	for line := range strings.Lines(string(data)) {
		if strings.HasPrefix(line, "- Project (Проект): ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "- Project (Проект): "))
		}
	}
	t.Fatalf("created ticket has no Project field:\n%s", data)
	return ""
}

// TestNewGeneralViaFlag pins the RU writer line (plan §6, precedent
// cmd_new_project_test.go): `new` through -C <general path> attributes the
// built-in general store.
func TestNewGeneralViaFlag(t *testing.T) {
	root := regSandbox(t)
	regWriteRegistry(t, root, "")
	gen := regMakeStore(t, regGeneralDir(root))
	code, _, stderr := runRegCLI(t, []string{"-C", gen, "new", "General ticket"}, map[string]string{})
	if code != 0 {
		t.Fatalf("new -C general = %d, want 0; stderr: %q", code, stderr)
	}
	if got := createdTicketProject(t, gen, "T-0001-open.md"); got != "general" {
		t.Errorf("Project = %q, want %q", got, "general")
	}
}

// TestNewRegisteredStoreAttribution covers the explicit tiers (plan §6):
// flag and env both attribute the registry name.
func TestNewRegisteredStoreAttribution(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		env  func(dir string) map[string]string
	}{
		{"flag", []string{"-C", "%DIR%", "new", "Attr ticket"}, func(string) map[string]string { return map[string]string{} }},
		{"env", []string{"new", "Attr ticket"}, func(dir string) map[string]string { return map[string]string{"TICKETS_DIR": dir} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := regSandbox(t)
			alpha := regMakeStore(t, filepath.Join(root, "alpha", "tickets"))
			regWriteRegistry(t, root, regProjectJSON("alpha", alpha, ""))
			args := make([]string, len(tc.args))
			for i, a := range tc.args {
				args[i] = strings.ReplaceAll(a, "%DIR%", alpha)
			}
			code, _, stderr := runRegCLI(t, args, tc.env(alpha))
			if code != 0 {
				t.Fatalf("new = %d, want 0; stderr: %q", code, stderr)
			}
			if got := createdTicketProject(t, alpha, "T-0001-open.md"); got != "alpha" {
				t.Errorf("Project = %q, want %q", got, "alpha")
			}
		})
	}
}

// TestNewScanAttribution covers the scan tier (plan §6): cwd inside the
// project root finds <root>/alpha/tickets upward and the registry supplies
// the name.
func TestNewScanAttribution(t *testing.T) {
	requireBin(t)
	root := t.TempDir()
	alpha := regMakeStore(t, filepath.Join(root, "alpha", "tickets"))
	regWriteRegistry(t, root, regProjectJSON("alpha", alpha, ""))
	_, stderr, code := runBinEnv(t, ticketBin, filepath.Join(root, "alpha"), "", regHomeEnv(root),
		"new", "Scan ticket")
	if code != 0 {
		t.Fatalf("new = %d, want 0; stderr: %q", code, stderr)
	}
	if got := createdTicketProject(t, alpha, "T-0001-open.md"); got != "alpha" {
		t.Errorf("Project = %q, want %q", got, "alpha")
	}
}

// TestNewRegistryTierAttribution covers the registry tier (plan §6): the
// store dir is not named "tickets", so the scan misses and the registry
// match resolves and attributes it.
func TestNewRegistryTierAttribution(t *testing.T) {
	requireBin(t)
	root := t.TempDir()
	storeDir := regMakeStore(t, filepath.Join(root, "alpha", "store"))
	regWriteRegistry(t, root, regProjectJSON("alpha", storeDir, ""))
	_, stderr, code := runBinEnv(t, ticketBin, filepath.Join(root, "alpha"), "", regHomeEnv(root),
		"new", "Registry ticket")
	if code != 0 {
		t.Fatalf("new = %d, want 0; stderr: %q", code, stderr)
	}
	if got := createdTicketProject(t, storeDir, "T-0001-open.md"); got != "alpha" {
		t.Errorf("Project = %q, want %q", got, "alpha")
	}
}

// TestNewBrokenRegistryLegacyAttribution covers the degrade rule (plan
// §2/§6): an explicit store with a broken registry keeps the legacy
// basename attribution, adds the localized warning and keeps exit 0.
func TestNewBrokenRegistryLegacyAttribution(t *testing.T) {
	root := regSandbox(t)
	regWriteBrokenRegistry(t, root)
	storeDir := regMakeStore(t, filepath.Join(root, "proj", "tickets"))
	code, _, stderr := runRegCLI(t, []string{"new", "Legacy ticket"},
		map[string]string{"TICKETS_DIR": storeDir})
	if code != 0 {
		t.Fatalf("new = %d, want 0; stderr: %q", code, stderr)
	}
	if got := createdTicketProject(t, storeDir, "T-0001-open.md"); got != "proj" {
		t.Errorf("Project = %q, want the legacy basename %q", got, "proj")
	}
	if !strings.Contains(stderr, "недоступен") {
		t.Errorf("stderr %q missing the broken-registry warning", stderr)
	}
}

// TestOldTicketsNotRewritten pins the no-rewrite rule (plan §2/§6): a
// pre-existing ticket keeps its own Project field byte-exact through
// projects, a scoped list and a new ticket in the same store.
func TestOldTicketsNotRewritten(t *testing.T) {
	root := regSandbox(t)
	alpha := regMakeStore(t, filepath.Join(root, "alpha", "tickets"))
	writeStoreTicket(t, alpha, "T-0001-open.md", 1, "open", "BUG", "normal", "Old ticket", "oldname")
	regWriteRegistry(t, root, regProjectJSON("alpha", alpha, ""))
	before := readTicketFile(t, filepath.Join(alpha, "T-0001-open.md"))

	for _, args := range [][]string{
		{"projects"},
		{"list", "--all-projects"},
		{"-C", alpha, "new", "Fresh ticket"},
	} {
		if code, _, stderr := runRegCLI(t, args, map[string]string{}); code != 0 {
			t.Fatalf("%v = %d, want 0; stderr: %q", args, code, stderr)
		}
	}
	if after := readTicketFile(t, filepath.Join(alpha, "T-0001-open.md")); after != before {
		t.Errorf("pre-existing ticket rewritten:\n before: %q\n after: %q", before, after)
	}
	if got := createdTicketProject(t, alpha, "T-0002-open.md"); got != "alpha" {
		t.Errorf("new ticket Project = %q, want %q", got, "alpha")
	}
}
