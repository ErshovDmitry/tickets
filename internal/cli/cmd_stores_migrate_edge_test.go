package cli_test

// T-0256: the remaining branches of the inventory invariants — a legacy slot
// that is not a directory or not readable (И-2) and a target tree an earlier
// version left too wide (И-9). Sandbox only: HOME/XDG_CONFIG_HOME/APPDATA point
// into t.TempDir().

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestMigrateRefusesNonDirectoryStore covers the refusal half of И-2 beyond the
// symlink: a regular file, or a directory this process may not read, is a
// refusal with exit 1 — never "nothing to migrate".
func TestMigrateRefusesNonDirectoryStore(t *testing.T) {
	t.Run("regular file", func(t *testing.T) {
		root := regSandbox(t)
		migWriteFile(t, regUserConfigDir(root), "tickets", migTicketBody(1, "main"))
		code, stdout, stderr := runRegCLI(t, []string{"stores", "migrate"}, map[string]string{"TICKET_LANG": "en"})
		if code != 1 {
			t.Fatalf("stores migrate over a file = %d, want 1; stdout: %q", code, stdout)
		}
		if !strings.Contains(stderr, "cannot read the legacy store") {
			t.Errorf("stderr = %q, want the legacy-store refusal", stderr)
		}
	})

	t.Run("unreadable directory", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("windows has no directory read bit to remove")
		}
		if os.Geteuid() == 0 {
			t.Skip("root bypasses file permission checks")
		}
		root := regSandbox(t)
		leg := migLegacyDir(root)
		migWriteFile(t, leg, "T-0001-open.md", migTicketBody(1, "main"))
		if err := os.Chmod(leg, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(leg, 0o700) })
		code, stdout, stderr := runRegCLI(t, []string{"stores", "migrate"}, map[string]string{"TICKET_LANG": "en"})
		if code != 1 {
			t.Fatalf("stores migrate over an unreadable store = %d, want 1; stdout: %q", code, stdout)
		}
		if !strings.Contains(stderr, "cannot read the legacy store") {
			t.Errorf("stderr = %q, want the legacy-store refusal", stderr)
		}
	})
}

// TestMigrateNarrowsWideModes covers И-9: a target store and a backup parent an
// earlier version left world-writable are narrowed to 0700, the migrated
// directories are 0755 and the migrated files are 0644. The expected tree modes
// are read off control entries the test creates itself, so a strict umask cannot
// make the assertion lie.
func TestMigrateNarrowsWideModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows synthesizes permission bits")
	}
	root := regSandbox(t)
	leg := migLegacyDir(root)
	gen := regGeneralDir(root)
	bakParent := filepath.Join(regTicketConfigDir(root), "backups")
	migSeedStore(t, leg)
	controlFile := migWriteFile(t, filepath.Join(root, "control"), "file.md", "x")
	controlDir := filepath.Join(root, "control", "dir")
	if err := os.MkdirAll(controlDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{gen, bakParent} {
		if err := os.MkdirAll(dir, 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o777); err != nil {
			t.Fatal(err)
		}
	}

	code, _, stderr := runRegCLI(t, []string{"stores", "migrate", "--yes"}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("stores migrate --yes = %d, want 0; stderr: %q", code, stderr)
	}
	if got := migMode(t, gen, 0o777); got != 0o700 {
		t.Errorf("target store mode %#o, want 0700", got)
	}
	if got := migMode(t, bakParent, 0o777); got != 0o700 {
		t.Errorf("backup parent mode %#o, want 0700", got)
	}
	wantDir := migMode(t, controlDir, 0o777)
	for _, dir := range []string{"archive", "deleted"} {
		if got := migMode(t, filepath.Join(gen, dir), 0o777); got != wantDir {
			t.Errorf("%s mode %#o, want %#o", dir, got, wantDir)
		}
	}
	wantFile := migMode(t, controlFile, 0o777)
	for _, rel := range []string{"T-0001-open.md", "archive/T-0002-done.md", "deleted/T-0007-closed.md"} {
		if got := migMode(t, filepath.Join(gen, rel), 0o777); got != wantFile {
			t.Errorf("%s mode %#o, want %#o", rel, got, wantFile)
		}
	}
}
