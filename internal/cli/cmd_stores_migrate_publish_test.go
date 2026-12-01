package cli

// T-0256: white-box tests of the publication rules (LOCK L19) and of the
// inventory filter (И-1). They live in package cli because they replace the
// package seams and classify entries directly; the sandbox is migUnitSandbox.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestMigrateTmpRemovalRollsBack covers И-11: when the temp name cannot be
// dropped after a successful link, the published file is rolled back, so the
// target store never keeps a ticket only under a temporary name, and the legacy
// store is untouched.
func TestMigrateTmpRemovalRollsBack(t *testing.T) {
	_, leg, gen := migUnitSandbox(t)
	migUnitWrite(t, leg, "T-0001-open.md", "body of the ticket\n")
	prevRemove := migrateRemoveTmpFn
	t.Cleanup(func() { migrateRemoveTmpFn = prevRemove })
	migrateRemoveTmpFn = func(string) error { return errors.New("simulated tmp removal failure") }

	code, _, stderr := migRun(t, "stores", "migrate", "--yes")
	if code != 1 {
		t.Fatalf("failed tmp removal = %d, want 1; stderr: %q", code, stderr)
	}
	if !strings.Contains(stderr, "remove tmp") {
		t.Errorf("stderr = %q, want the tmp-removal detail", stderr)
	}
	if got := migTickets(migList(t, gen)); len(got) != 0 {
		t.Errorf("target store = %v, want the published file rolled back", got)
	}
	if _, err := os.Stat(filepath.Join(leg, "T-0001-open.md")); err != nil {
		t.Errorf("the legacy ticket is gone after a failed publication: %v", err)
	}
}

// TestMigrateTargetRaceIsConflict covers LOCK L4: a target name that appears
// between the byte comparison and the publication is reported as a conflict
// with the usual all-or-nothing abort, not as an internal publish failure.
func TestMigrateTargetRaceIsConflict(t *testing.T) {
	_, leg, _ := migUnitSandbox(t)
	migUnitWrite(t, leg, "T-0001-open.md", "legacy body\n")
	prevLink := migrateLinkFn
	t.Cleanup(func() { migrateLinkFn = prevLink })
	migrateLinkFn = func(_, newname string) error {
		if err := os.WriteFile(newname, []byte("different body\n"), 0o644); err != nil {
			t.Errorf("plant the raced target: %v", err)
		}
		return &os.LinkError{Op: "link", Old: "tmp", New: newname, Err: fs.ErrExist}
	}

	code, _, stderr := migRun(t, "stores", "migrate", "--yes")
	if code != 1 {
		t.Fatalf("raced publication = %d, want 1; stderr: %q", code, stderr)
	}
	if !strings.Contains(stderr, "conflict: T-0001-open.md") {
		t.Errorf("stderr = %q, want the conflict line", stderr)
	}
	if !strings.Contains(stderr, "aborted: 1 conflict(s), nothing was changed") {
		t.Errorf("stderr = %q, want the abort line", stderr)
	}
	if strings.Contains(stderr, "migration failed") {
		t.Errorf("stderr = %q, a raced name is not an internal failure", stderr)
	}
	if _, err := os.Stat(filepath.Join(leg, "T-0001-open.md")); err != nil {
		t.Errorf("the legacy ticket is gone after the abort: %v", err)
	}
}

// TestLegacySkipReason covers И-1: every non-transferable entry has a class,
// and only a canonical ticket name has none.
func TestLegacySkipReason(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"T-0001-open.md", "notes.txt", "NUL", "COM1.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			if !errors.Is(err, fs.ErrExist) {
				t.Fatalf("write %s: %v", name, err)
			}
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "subdir"), 0o700); err != nil {
		t.Fatal(err)
	}
	got := make(map[string]string)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		got[e.Name()] = legacySkipReason(e)
	}
	want := map[string]string{
		"T-0001-open.md": "",
		"notes.txt":      skipNotATicket,
		"subdir":         skipNotRegular,
	}
	if runtime.GOOS != "windows" {
		// NUL and COM1.md cannot be created through the Windows API, so the
		// class of a device name is only observable on the other platforms.
		want["NUL"] = skipReservedName
		want["COM1.md"] = skipReservedName
	}
	for name, reason := range want {
		if got[name] != reason {
			t.Errorf("%s: reason %q, want %q", name, got[name], reason)
		}
	}
}

// TestIsReservedMigrateName pins the device-name set Windows resolves whatever
// the directory is (И-10), so a store written on unix is never published under
// such a name.
func TestIsReservedMigrateName(t *testing.T) {
	for _, tc := range []struct {
		name     string
		reserved bool
	}{
		{"NUL", true},
		{"nul.md", true},
		{"COM1", true},
		{"com9.txt", true},
		{"LPT1", true},
		{"CON", true},
		{"PRN ", true},
		{"AUX", true},
		{"COM0", false},
		{"COM10", false},
		{"T-0001-open.md", false},
		{"notes.txt", false},
	} {
		if got := isReservedMigrateName(tc.name); got != tc.reserved {
			t.Errorf("%q: reserved = %v, want %v", tc.name, got, tc.reserved)
		}
	}
}
