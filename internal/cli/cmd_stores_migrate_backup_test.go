package cli

// T-0256: white-box tests of the commit half — the copy fallback that must
// re-check the legacy inventory before deleting it (LOCK L25) and the parking
// of an incomplete backup (LOCK L6). They live in package cli because they
// replace the copy seam.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMoveLegacyCrossDeviceRechecksSource covers LOCK L25: the legacy store can
// change while the copy runs, so the copy path re-verifies it before deleting
// anything — a changed source stops the run with the store intact and the copy
// parked as .partial.
func TestMoveLegacyCrossDeviceRechecksSource(t *testing.T) {
	_, leg, _ := migUnitSandbox(t)
	migUnitWrite(t, leg, "T-0001-open.md", "first\n")
	migUnitWrite(t, leg, "T-0002-open.md", "second\n")
	want, err := scanLegacyStore(leg)
	if err != nil {
		t.Fatal(err)
	}
	bak := filepath.Join(t.TempDir(), "legacy-tickets-test")
	prevCopy := migrateCopyFn
	t.Cleanup(func() { migrateCopyFn = prevCopy })
	migrateCopyFn = func(src, dst string) error {
		if err := copyMigrateTree(src, dst); err != nil {
			return err
		}
		// The source changes after the copy has read it.
		return os.Remove(filepath.Join(leg, "T-0002-open.md"))
	}

	if _, err := moveLegacyCrossDevice(leg, bak, want, nil); err == nil {
		t.Fatal("a source that changed after the copy must stop the migration")
	}
	if _, err := os.Stat(filepath.Join(leg, "T-0001-open.md")); err != nil {
		t.Errorf("the legacy store lost content: %v", err)
	}
	if _, err := os.Stat(bak); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the backup name must be parked as .partial, not kept: %v", err)
	}
	if _, err := os.Stat(bak + migratePartialSuffix); err != nil {
		t.Errorf("the incomplete copy is not marked .partial: %v", err)
	}
}

// TestParkIncompleteBackupReportsFailure covers the parking half of LOCK L6: a
// copy that cannot be renamed to .partial is removed and the parking failure is
// joined with the cause, so nobody mistakes the leftover for a complete backup.
func TestParkIncompleteBackupReportsFailure(t *testing.T) {
	bak := filepath.Join(t.TempDir(), "legacy-tickets-test")
	parked := bak + migratePartialSuffix
	if err := os.MkdirAll(parked, 0o700); err != nil {
		t.Fatal(err)
	}
	// A non-empty .partial directory makes the parking rename fail on every
	// platform: the target exists and cannot be replaced.
	if err := os.WriteFile(filepath.Join(parked, "keep"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bak, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bak, "T-0001-open.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cause := errors.New("simulated copy failure")
	err := parkIncompleteBackup(bak, cause)
	if err == nil {
		t.Fatal("a failed parking must not be silent")
	}
	if !errors.Is(err, cause) {
		t.Errorf("the cause is not preserved: %v", err)
	}
	if !strings.Contains(err.Error(), "park incomplete backup") {
		t.Errorf("the parking failure is not reported: %v", err)
	}
	if _, serr := os.Stat(bak); !errors.Is(serr, os.ErrNotExist) {
		t.Errorf("the partial copy must be removed when it cannot be parked: %v", serr)
	}
}
