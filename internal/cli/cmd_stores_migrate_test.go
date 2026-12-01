package cli_test

// T-0256: end-to-end tests of `ticket stores migrate` in a sandbox. Every
// fixture lives in t.TempDir() behind HOME/XDG_CONFIG_HOME/APPDATA, so the real
// ~/.config/tickets, ~/.config/ticket and the repository tickets/ are never
// touched. The command runs in-process through cli.Run, which is what makes the
// "zero writes on a dry run" assertion exact: the whole config tree is hashed
// before and after.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// migLegacyDir is the pre-T-0249 store inside the sandbox.
func migLegacyDir(root string) string {
	return filepath.Join(regUserConfigDir(root), "tickets")
}

// migWriteFile writes one fixture file, creating its directory.
func migWriteFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// migTicketBody renders a body distinctive enough to detect a rewrite.
func migTicketBody(number int, extra string) string {
	return "# T-" + fourDigits(number) + " · ENH: ticket " + extra + "\n\n## Details\n" + extra + "\n"
}

// fourDigits renders n as %04d.
func fourDigits(n int) string {
	return fmt.Sprintf("%04d", n)
}

// migSnapshot records every entry below dir as "mode|sha256" (directories carry
// the mode and an empty digest), so a dry run that created even one directory
// or lock file is visible.
func migSnapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	snap := make(map[string]string)
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(dir, path)
		if rerr != nil {
			return rerr
		}
		info, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		if d.IsDir() {
			snap[rel] = info.Mode().Perm().String()
			return nil
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		sum := sha256.Sum256(data)
		snap[rel] = info.Mode().Perm().String() + "|" + hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", dir, err)
	}
	return snap
}

// migSameSnapshot fails the test when the two snapshots differ.
func migSameSnapshot(t *testing.T, before, after map[string]string) {
	t.Helper()
	for rel, want := range before {
		if got, ok := after[rel]; !ok {
			t.Errorf("%s disappeared", rel)
		} else if got != want {
			t.Errorf("%s changed: %q -> %q", rel, want, got)
		}
	}
	for rel := range after {
		if _, ok := before[rel]; !ok {
			t.Errorf("%s appeared", rel)
		}
	}
}

// migSeedStore writes the three transferable directories of a legacy store.
func migSeedStore(t *testing.T, leg string) map[string]string {
	t.Helper()
	bodies := map[string]string{
		"T-0001-open.md":           migTicketBody(1, "main"),
		"archive/T-0002-done.md":   migTicketBody(2, "archive"),
		"deleted/T-0007-closed.md": migTicketBody(7, "deleted"),
	}
	files := make(map[string]string, len(bodies))
	for rel, body := range bodies {
		files[rel] = migWriteFile(t, filepath.Join(leg, filepath.Dir(rel)), filepath.Base(rel), body)
	}
	return bodies
}

// TestMigrateDryRunWritesNothing covers И-1/И-3: the plan lists the transferable
// tickets, ignores everything else, and the run writes not one byte — no target
// store, no backup directory, no lock and no temp file.
func TestMigrateDryRunWritesNothing(t *testing.T) {
	root := regSandbox(t)
	leg := migLegacyDir(root)
	migSeedStore(t, leg)
	migWriteFile(t, leg, ".lock", "")
	migWriteFile(t, leg, "notes.txt", "not a ticket")
	migWriteFile(t, leg, "draft.tmp", "")
	if err := os.MkdirAll(filepath.Join(leg, "subdir"), 0o700); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(leg, "notes.txt"), filepath.Join(leg, "T-0009-open.md")); err != nil {
			t.Fatal(err)
		}
	}
	before := migSnapshot(t, root)

	code, stdout, stderr := runRegCLI(t, []string{"stores", "migrate"}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("stores migrate = %d, want 0; stderr: %q", code, stderr)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	for _, want := range []string{"T-0001-open.md new", "archive/T-0002-done.md new", "deleted/T-0007-closed.md new"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("plan is missing %q; got:\n%s", want, stdout)
		}
	}
	for _, unwanted := range []string{"notes.txt", "draft.tmp", ".lock", "subdir", "T-0009-open.md"} {
		if strings.Contains(stdout, unwanted) {
			t.Errorf("plan must not mention %q; got:\n%s", unwanted, stdout)
		}
	}
	if !strings.Contains(stdout, "file(s) into") {
		t.Errorf("plan summary is missing; got:\n%s", stdout)
	}
	if _, err := os.Stat(regGeneralDir(root)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("dry run created the target store: %v", err)
	}
	if _, err := os.Stat(filepath.Join(regTicketConfigDir(root), "backups")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("dry run created the backup directory: %v", err)
	}
	migSameSnapshot(t, before, migSnapshot(t, root))
}

// TestMigrateNothingToMigrate covers И-2: no legacy store, and a legacy store
// with nothing transferable, are both an exit 0 no-op.
func TestMigrateNothingToMigrate(t *testing.T) {
	t.Run("absent", func(t *testing.T) {
		root := regSandbox(t)
		before := migSnapshot(t, root)
		code, stdout, stderr := runRegCLI(t, []string{"stores", "migrate"}, map[string]string{"TICKET_LANG": "en"})
		if code != 0 || stderr != "" {
			t.Fatalf("stores migrate = %d (stderr %q), want 0 with empty stderr", code, stderr)
		}
		if !strings.Contains(stdout, "nothing to migrate") {
			t.Errorf("stdout = %q, want the nothing-to-migrate line", stdout)
		}
		migSameSnapshot(t, before, migSnapshot(t, root))
	})

	t.Run("no transferable tickets", func(t *testing.T) {
		root := regSandbox(t)
		leg := migLegacyDir(root)
		migWriteFile(t, leg, ".lock", "")
		migWriteFile(t, leg, "notes.txt", "not a ticket")
		before := migSnapshot(t, root)
		code, stdout, _ := runRegCLI(t, []string{"stores", "migrate", "--yes"}, map[string]string{"TICKET_LANG": "en"})
		if code != 0 {
			t.Fatalf("stores migrate --yes = %d, want 0", code)
		}
		if !strings.Contains(stdout, "nothing to migrate") {
			t.Errorf("stdout = %q, want the nothing-to-migrate line", stdout)
		}
		migSameSnapshot(t, before, migSnapshot(t, root))
	})
}

// TestMigrateRefusesSymlinkedStore covers the refusal half of И-2: a symlink in
// the legacy slot is not a store.
func TestMigrateRefusesSymlinkedStore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation needs a privilege on windows")
	}
	root := regSandbox(t)
	target := filepath.Join(root, "elsewhere")
	migWriteFile(t, target, "T-0001-open.md", migTicketBody(1, "main"))
	if err := os.MkdirAll(regUserConfigDir(root), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, migLegacyDir(root)); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := runRegCLI(t, []string{"stores", "migrate"}, map[string]string{"TICKET_LANG": "en"})
	if code != 1 {
		t.Fatalf("stores migrate over a symlink = %d, want 1", code)
	}
	if !strings.Contains(stderr, "cannot read the legacy store") {
		t.Errorf("stderr = %q, want the legacy-store refusal", stderr)
	}
}
