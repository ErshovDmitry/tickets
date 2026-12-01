package cli_test

// T-0256: the applying half of the end-to-end migration tests — conflicts,
// publication, the backup archive and the retry. Split from
// cmd_stores_migrate_test.go (the dry-run half) so both files stay inside the
// 300-line budget.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// migFindBackup returns the single backup directory of the sandbox config tree.
func migFindBackup(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(regTicketConfigDir(root), "backups")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read backups: %v", err)
	}
	var names []string
	for _, e := range entries {
		// A parked .partial copy is not a backup (LOCK L6): it is the name a
		// failed cross-device copy is left under.
		if strings.HasPrefix(e.Name(), "legacy-tickets-") && !strings.HasSuffix(e.Name(), ".partial") {
			names = append(names, e.Name())
		}
	}
	if len(names) != 1 {
		t.Fatalf("backup directories = %v, want exactly one", names)
	}
	return filepath.Join(dir, names[0])
}

// TestMigrateConflictAborts covers И-4: a same-named file with different bytes
// aborts the whole run before any write — the legacy store, the target store and
// the backup area are untouched.
func TestMigrateConflictAborts(t *testing.T) {
	root := regSandbox(t)
	leg := migLegacyDir(root)
	gen := regGeneralDir(root)
	migWriteFile(t, leg, "T-0001-open.md", migTicketBody(1, "legacy"))
	migWriteFile(t, leg, "T-0002-done.md", migTicketBody(2, "legacy"))
	migWriteFile(t, gen, "T-0001-open.md", migTicketBody(1, "target"))
	before := migSnapshot(t, root)

	code, stdout, stderr := runRegCLI(t, []string{"stores", "migrate", "--yes"}, map[string]string{"TICKET_LANG": "en"})
	if code != 1 {
		t.Fatalf("stores migrate --yes = %d, want 1; stdout: %q", code, stdout)
	}
	if !strings.Contains(stderr, "conflict: T-0001-open.md") {
		t.Errorf("stderr = %q, want the conflict line", stderr)
	}
	if !strings.Contains(stderr, "aborted: 1 conflict(s), nothing was changed") {
		t.Errorf("stderr = %q, want the abort line", stderr)
	}
	if strings.Contains(stdout, "T-0002-done.md") {
		t.Errorf("stdout = %q: an apply run must not print the plan", stdout)
	}
	migSameSnapshot(t, before, migSnapshot(t, root))
}

// TestMigrateAppliesArchiveAndBackup covers И-5/И-6/И-9/И-11/И-12: identical
// bytes count as already migrated, the rest is published with its bytes and
// names intact, and the legacy directory becomes the timestamped backup.
func TestMigrateAppliesArchiveAndBackup(t *testing.T) {
	root := regSandbox(t)
	leg := migLegacyDir(root)
	gen := regGeneralDir(root)
	bodies := migSeedStore(t, leg)
	present := migWriteFile(t, gen, "T-0005-open.md", migTicketBody(5, "already"))
	migWriteFile(t, leg, "T-0005-open.md", migTicketBody(5, "already"))

	code, stdout, stderr := runRegCLI(t, []string{"stores", "migrate", "--yes"}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("stores migrate --yes = %d, want 0; stderr: %q", code, stderr)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	if !strings.Contains(stdout, "migrated 3 file(s)") {
		t.Errorf("stdout = %q, want the applied line with 3 published files", stdout)
	}
	for rel, body := range bodies {
		got, err := os.ReadFile(filepath.Join(gen, rel))
		if err != nil {
			t.Fatalf("read migrated %s: %v", rel, err)
		}
		if string(got) != body {
			t.Errorf("%s migrated with different bytes", rel)
		}
	}
	if got, err := os.ReadFile(present); err != nil || string(got) != migTicketBody(5, "already") {
		t.Errorf("the already-migrated file changed: %v", err)
	}
	if _, err := os.Stat(leg); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("legacy store still exists after the migration: %v", err)
	}

	bak := migFindBackup(t, root)
	for rel, body := range bodies {
		got, err := os.ReadFile(filepath.Join(bak, rel))
		if err != nil {
			t.Fatalf("read backup %s: %v", rel, err)
		}
		if string(got) != body {
			t.Errorf("backup %s differs from the legacy bytes", rel)
		}
	}
	if runtime.GOOS != "windows" {
		// Windows synthesizes the permission bits (always rwx for a directory),
		// so the modes only carry meaning on unix.
		if got := migMode(t, gen, 0o077); got != 0 {
			t.Errorf("target store mode %#o: group/other bits must be clear", got)
		}
		if got := migMode(t, filepath.Dir(bak), 0o077); got != 0 {
			t.Errorf("backup parent mode %#o: group/other bits must be clear", got)
		}
		// The rename carries the legacy mode over; the backup holds ticket
		// bodies, so it is narrowed like the config tree (LOCK L9).
		if got := migMode(t, bak, 0o077); got != 0 {
			t.Errorf("backup mode %#o: group/other bits must be clear", got)
		}
		if got := migMode(t, filepath.Join(gen, "archive"), 0o022); got != 0 {
			t.Errorf("archive mode %#o: must not be group/other writable", got)
		}
	}
}

// migMode returns the permission bits of path selected by mask.
func migMode(t *testing.T, path string, mask os.FileMode) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return info.Mode().Perm() & mask
}

// TestMigrateSecondRunIsNoOp covers И-8/AC6: after a successful migration there
// is nothing left to migrate, so a repeated run is an exit 0 no-op.
func TestMigrateSecondRunIsNoOp(t *testing.T) {
	root := regSandbox(t)
	migSeedStore(t, migLegacyDir(root))
	if code, _, stderr := runRegCLI(t, []string{"stores", "migrate", "--yes"}, map[string]string{"TICKET_LANG": "en"}); code != 0 {
		t.Fatalf("first run = %d, want 0; stderr: %q", code, stderr)
	}
	before := migSnapshot(t, root)
	code, stdout, _ := runRegCLI(t, []string{"stores", "migrate", "--yes"}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("second run = %d, want 0", code)
	}
	if !strings.Contains(stdout, "nothing to migrate") {
		t.Errorf("stdout = %q, want the nothing-to-migrate line", stdout)
	}
	migSameSnapshot(t, before, migSnapshot(t, root))
}

// TestMigrateKeepsNumbersAndRegistry covers И-12/И-13/И-14: the names and the
// numbers survive, the numbering continues from the migrated maximum, and the
// project registry is neither read nor rewritten (no "general" entry appears).
func TestMigrateKeepsNumbersAndRegistry(t *testing.T) {
	root := regSandbox(t)
	leg := migLegacyDir(root)
	gen := regGeneralDir(root)
	regWriteRegistry(t, root, regProjectJSON("alpha", filepath.Join(root, "alpha", "tickets"), "Alpha"))
	registryPath := filepath.Join(regTicketConfigDir(root), "ticket.json")
	beforeRegistry, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	migSeedStore(t, leg)

	if code, _, stderr := runRegCLI(t, []string{"stores", "migrate", "--yes"}, map[string]string{"TICKET_LANG": "en"}); code != 0 {
		t.Fatalf("stores migrate --yes = %d, want 0; stderr: %q", code, stderr)
	}
	afterRegistry, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(afterRegistry) != string(beforeRegistry) {
		t.Errorf("the registry changed:\n%s", afterRegistry)
	}
	if strings.Contains(string(afterRegistry), "general") {
		t.Error("the registry gained a general entry")
	}
	for _, rel := range []string{"T-0001-open.md", "archive/T-0002-done.md", "deleted/T-0007-closed.md"} {
		if _, err := os.Stat(filepath.Join(gen, rel)); err != nil {
			t.Errorf("%s was not migrated to its own directory: %v", rel, err)
		}
	}

	code, stdout, stderr := runRegCLI(t, []string{"-C", gen, "new", "After migration", "-d", "body"}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("new after migration = %d, want 0; stderr: %q", code, stderr)
	}
	if !strings.Contains(stdout, "T-0008-open.md") {
		t.Errorf("next number must continue after the migrated maximum (7): %q", stdout)
	}
}
