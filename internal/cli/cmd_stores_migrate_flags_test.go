package cli_test

// T-0256: the flag surface of `ticket stores migrate` and the promise that an
// explicit store flag changes nothing. -C/--tickets-dir and $TICKETS_DIR are
// ignored on purpose: the source and the target are the global locations, so a
// project flag can neither redirect the migration nor turn a usage error into a
// different one.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMigrateFlagSurface covers К-1: only a bare --yes is accepted, at most
// once; help exits 0, every other shape is a usage error with exit 1.
func TestMigrateFlagSurface(t *testing.T) {
	refused := [][]string{
		{"stores", "migrate", "--yes", "--yes"},
		{"stores", "migrate", "--yes=true"},
		{"stores", "migrate", "-y"},
		{"stores", "migrate", "--force"},
		{"stores", "migrate", "foo"},
		{"stores", "migrate", "--yes", "foo"},
	}
	for _, args := range refused {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			regSandbox(t)
			code, _, _ := runRegCLI(t, args, map[string]string{"TICKET_LANG": "en"})
			if code != 1 {
				t.Errorf("%v = %d, want 1", args, code)
			}
		})
	}
	for _, args := range [][]string{
		{"stores", "migrate", "-h"},
		{"stores", "migrate", "--help"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			regSandbox(t)
			code, stdout, _ := runRegCLI(t, args, map[string]string{"TICKET_LANG": "en"})
			if code != 0 {
				t.Errorf("%v = %d, want 0", args, code)
			}
			if !strings.Contains(stdout, "ticket stores migrate") {
				t.Errorf("usage is missing the migrate block: %q", stdout)
			}
		})
	}
}

// TestMigrateBareStores covers the last shape of К-1: `stores` without a
// subcommand still runs the inventory and succeeds.
func TestMigrateBareStores(t *testing.T) {
	regSandbox(t)
	code, stdout, stderr := runRegCLI(t, []string{"stores"}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("stores = %d, want 0; stderr: %q", code, stderr)
	}
	if !strings.Contains(stdout, "general") || !strings.Contains(stdout, "PROJECT") {
		t.Errorf("stdout = %q, want the stores inventory", stdout)
	}
}

// TestMigrateIgnoresExplicitStore covers К-4: a -C value and $TICKETS_DIR point
// at an unrelated store, which stays empty while the global locations are the
// ones that move.
func TestMigrateIgnoresExplicitStore(t *testing.T) {
	root := regSandbox(t)
	leg := migLegacyDir(root)
	migWriteFile(t, leg, "T-0001-open.md", migTicketBody(1, "main"))
	other := regMakeStore(t, filepath.Join(root, "other", "tickets"))
	otherBefore := migSnapshot(t, other)

	code, stdout, stderr := runRegCLI(t,
		[]string{"-C", other, "stores", "migrate"},
		map[string]string{"TICKET_LANG": "en", "TICKETS_DIR": other})
	if code != 0 {
		t.Fatalf("stores migrate = %d, want 0; stderr: %q", code, stderr)
	}
	if !strings.Contains(stdout, regGeneralDir(root)) {
		t.Errorf("plan = %q, want the general store named as the target", stdout)
	}
	if strings.Contains(stdout, other) {
		t.Errorf("plan = %q: the explicit store must not be the target", stdout)
	}
	code, _, stderr = runRegCLI(t,
		[]string{"-C", other, "stores", "migrate", "--yes"},
		map[string]string{"TICKET_LANG": "en", "TICKETS_DIR": other})
	if code != 0 {
		t.Fatalf("stores migrate --yes = %d, want 0; stderr: %q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(regGeneralDir(root), "T-0001-open.md")); err != nil {
		t.Errorf("the ticket did not land in the general store: %v", err)
	}
	migSameSnapshot(t, otherBefore, migSnapshot(t, other))
}
