package cli_test

// T-0249: tests for `ticket stores` (plan §4/§6): the selected-store line
// with its tier, the inventory below, the unresolved-store diagnostics
// (tier=none, exit 0), the broken-registry exit 1 and the explicit-store
// degrade with a warning.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStoresTierNone covers the unresolved ordinary store (plan §4/§6):
// selected=- tier=none path=- is diagnostics, not an error — the inventory
// still prints and the exit stays 0. Runs as a subprocess from a foreign
// temp cwd so the upward scan cannot find the repository tickets dir.
func TestStoresTierNone(t *testing.T) {
	requireBin(t)
	for _, tc := range []struct {
		name, lang, wantLine string
	}{
		{"ru", "", "выбрано=- тир=none путь=-"},
		{"en", "en", "selected=- tier=none path=-"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			regWriteRegistry(t, root, "")
			var extra []string
			extra = append(extra, regHomeEnv(root)...)
			if tc.lang != "" {
				extra = append(extra, "TICKET_LANG="+tc.lang)
			}
			out, stderr, code := runBinEnv(t, ticketBin, t.TempDir(), "", extra, "stores")
			if code != 0 {
				t.Fatalf("stores = %d, want 0; stderr: %q", code, stderr)
			}
			first := strings.SplitN(out, "\n", 2)[0]
			if first != tc.wantLine {
				t.Errorf("first line = %q, want %q", first, tc.wantLine)
			}
			if !strings.Contains(out, "general ") {
				t.Errorf("inventory missing the general row: %q", out)
			}
			if stderr != "" {
				t.Errorf("stderr = %q, want empty", stderr)
			}
		})
	}
}

// TestStoresFlagTier covers the explicit -C tier: the selected store is
// attributed (legacy basename without a registry match) and the tier label
// is --tickets-dir.
func TestStoresFlagTier(t *testing.T) {
	root := regSandbox(t)
	regWriteRegistry(t, root, "")
	storeDir := regMakeStore(t, filepath.Join(root, "proj", "tickets"))
	code, stdout, stderr := runRegCLI(t, []string{"-C", storeDir, "stores"}, map[string]string{})
	if code != 0 {
		t.Fatalf("stores -C = %d, want 0; stderr: %q", code, stderr)
	}
	want := fmt.Sprintf("выбрано=proj тир=--tickets-dir путь=%s", mustEval(t, storeDir))
	first := strings.SplitN(stdout, "\n", 2)[0]
	if first != want {
		t.Errorf("first line = %q, want %q", first, want)
	}
}

// TestStoresRegistryTier covers the registry tier: cwd inside the project
// root of a registry entry resolves that store with tier=registry and the
// registry name.
func TestStoresRegistryTier(t *testing.T) {
	requireBin(t)
	root := t.TempDir()
	entryPath := filepath.Join(root, "alpha", "store") // not named "tickets": no scan match
	regMakeStore(t, entryPath)
	regWriteRegistry(t, root, regProjectJSON("alpha", entryPath, ""))
	out, stderr, code := runBinEnv(t, ticketBin, filepath.Join(root, "alpha"), "",
		append(regHomeEnv(root), "TICKET_LANG=en"), "stores")
	if code != 0 {
		t.Fatalf("stores = %d, want 0; stderr: %q", code, stderr)
	}
	want := fmt.Sprintf("selected=alpha tier=registry path=%s", mustEval(t, entryPath))
	first := strings.SplitN(out, "\n", 2)[0]
	if first != want {
		t.Errorf("first line = %q, want %q", first, want)
	}
}

// TestStoresBrokenRegistry pins the localized exit 1 for stores on a broken
// registry (plan §2/§6): the inventory load fails before any output.
func TestStoresBrokenRegistry(t *testing.T) {
	root := regSandbox(t)
	regWriteBrokenRegistry(t, root)
	storeDir := regMakeStore(t, filepath.Join(root, "proj", "tickets"))
	code, stdout, stderr := runRegCLI(t, []string{"-C", storeDir, "stores"}, map[string]string{"TICKET_LANG": "en"})
	if code != 1 {
		t.Fatalf("stores = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "cannot read registry") {
		t.Errorf("stderr %q missing the localized registry error", stderr)
	}
}

// TestStoresExplicitBrokenRegistryWarning covers the degrade rule (plan
// §2/§6) for an ordinary command: an explicit store with a broken registry
// keeps the store and the legacy attribution, adds the localized warning to
// stderr and keeps the exit code.
func TestStoresExplicitBrokenRegistryWarning(t *testing.T) {
	root := regSandbox(t)
	regWriteBrokenRegistry(t, root)
	storeDir := regMakeStore(t, filepath.Join(root, "proj", "tickets"))
	code, stdout, stderr := runRegCLI(t, []string{"-C", storeDir, "list"}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("list = %d, want 0; stderr: %q", code, stderr)
	}
	if !strings.Contains(stdout, "No tickets") {
		t.Errorf("stdout %q missing the empty-list line", stdout)
	}
	wantWarn := fmt.Sprintf("ticket: warning: registry %s is unusable — the store was resolved the legacy way",
		filepath.Join(regTicketConfigDir(root), "ticket.json"))
	if !strings.Contains(stderr, wantWarn) {
		t.Errorf("stderr %q missing %q", stderr, wantWarn)
	}
}

// TestStaleRegistryEntryAccess pins the registry-tier stale failure (plan
// §2/§3/§6): the byte-exact paths-layer line stays first on stderr, the
// localized moved/deleted diagnostic with the entry name and path follows,
// exit 1, empty stdout.
func TestStaleRegistryEntryAccess(t *testing.T) {
	requireBin(t)
	root := t.TempDir()
	projRoot := filepath.Join(root, "alpha")
	regMakeStore(t, projRoot)
	entryPath := filepath.Join(projRoot, "tickets") // never created: stale
	regWriteRegistry(t, root, regProjectJSON("alpha", entryPath, ""))
	out, stderr, code := runBinEnv(t, ticketBin, projRoot, "", regHomeEnv(root), "list")
	if code != 1 {
		t.Fatalf("list = %d, want 1; stderr: %q", code, stderr)
	}
	if out != "" {
		t.Errorf("stdout = %q, want empty", out)
	}
	lines := strings.Split(strings.TrimRight(stderr, "\n"), "\n")
	wantFirst := "invalid tickets dir (registry): path does not exist: " + entryPath
	if lines[0] != wantFirst {
		t.Errorf("stderr line 1 = %q, want byte-exact %q", lines[0], wantFirst)
	}
	wantWarn := fmt.Sprintf("ticket: предупреждение: проект alpha переехал или удалён (%s)", entryPath)
	if len(lines) < 2 || lines[1] != wantWarn {
		t.Errorf("stderr line 2 = %q, want %q", lines, wantWarn)
	}
}

// TestStoresExtraArgsRejected pins the usage-error exit for arguments.
func TestStoresExtraArgsRejected(t *testing.T) {
	regSandbox(t)
	code, _, _ := runRegCLI(t, []string{"stores", "extra"}, map[string]string{})
	if code != 1 {
		t.Fatalf("stores extra = %d, want 1", code)
	}
}

// TestStoresLegacyHintAdded covers T-0256/К-5: the inventory gains one stderr
// line naming the pre-T-0249 store, while stdout and the exit code stay exactly
// what they are without it. Existing stores cases are untouched.
func TestStoresLegacyHintAdded(t *testing.T) {
	root := regSandbox(t)
	regWriteRegistry(t, root, "")
	code, _, stderr := runRegCLI(t, []string{"stores"}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("stores = %d, want 0", code)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty without a legacy store", stderr)
	}
	legacy := filepath.Join(regUserConfigDir(root), "tickets")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	withHint, stdout, stderr := runRegCLI(t, []string{"stores"}, map[string]string{"TICKET_LANG": "en"})
	if withHint != code {
		t.Errorf("exit changed by the hint: %d, want %d", withHint, code)
	}
	if stdout == "" {
		t.Error("stdout must keep the inventory")
	}
	if !strings.Contains(stderr, "ticket: warning: legacy store found at "+legacy) {
		t.Errorf("stderr = %q, want the legacy-store hint", stderr)
	}
}
