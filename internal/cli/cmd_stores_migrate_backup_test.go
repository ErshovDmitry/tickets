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

	"ticket/internal/domain"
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

// TestMoveLegacyStorePostCommitFailure covers the stage split of a failed
// commit: once the rename has moved the store, a verification or permission
// failure is a POST-COMMIT failure — the migration is applied and the backup
// exists, so a rerun cannot complete it and the report must say so.
func TestMoveLegacyStorePostCommitFailure(t *testing.T) {
	_, leg, _ := migUnitSandbox(t)
	migUnitWrite(t, leg, "T-0001-open.md", "body\n")
	bakDir := filepath.Join(filepath.Dir(leg), "ticket", "backups")
	// The real run creates the backup parent before the commit (LOCK L9).
	if err := os.MkdirAll(filepath.Join(filepath.Dir(leg), "ticket"), migrateDirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bakDir, migrateDirMode); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(filepath.Dir(leg))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })

	// A wrong digest makes the post-rename inventory check fail, while the
	// rename itself succeeds.
	want := []migrateFile{{rel: "T-0001-open.md"}}
	bak, renamed, err := moveLegacyStore(root, filepath.Base(leg), filepath.Join("ticket", "backups"), want, nil)
	var post *postCommitMigrateError
	if !errors.As(err, &post) {
		t.Fatalf("a failed post-commit check = %v, want a postCommitMigrateError", err)
	}
	if !renamed {
		t.Error("the rename committed, so renamed must be true")
	}
	if bak == "" || !strings.HasPrefix(bak, filepath.Join(bakDir, migrateBackupPrefix)) {
		t.Errorf("backup = %q, want a %s* directory below %s", bak, migrateBackupPrefix, bakDir)
	}
	if _, serr := os.Stat(filepath.Join(bak, "T-0001-open.md")); serr != nil {
		t.Errorf("the backup does not hold the migrated ticket: %v", serr)
	}
	if _, serr := os.Stat(leg); !errors.Is(serr, os.ErrNotExist) {
		t.Errorf("the legacy store survived the commit rename: %v", serr)
	}
	if !strings.Contains(err.Error(), bak) {
		t.Errorf("the failure does not name the backup: %v", err)
	}
}

// TestFailMigrateBackupStages covers the two reports of the changeover: a
// post-commit failure names its own stage and the backup, a refused rename keeps
// the backup stage.
func TestFailMigrateBackupStages(t *testing.T) {
	cause := errors.New("simulated chmod failure")
	post := &postCommitMigrateError{bak: "/cfg/ticket/backups/legacy-tickets-x", err: cause}

	var stderr strings.Builder
	if code := failMigrateBackup(domain.LangEN, post, &stderr); code != exitError {
		t.Errorf("post-commit failure = %d, want %d", code, exitError)
	}
	line := stderr.String()
	for _, want := range []string{"(post-commit)", "migration applied", post.bak, "chmod failure", "nothing to migrate"} {
		if !strings.Contains(line, want) {
			t.Errorf("post-commit report %q does not contain %q", line, want)
		}
	}

	stderr.Reset()
	if code := failMigrateBackup(domain.LangEN, cause, &stderr); code != exitError {
		t.Errorf("refused rename = %d, want %d", code, exitError)
	}
	if got := stderr.String(); !strings.Contains(got, "(backup)") {
		t.Errorf("refused rename report %q, want the backup stage", got)
	}
}

// TestLostBackupNameWrapsRace covers the lost-race report: the wrapper names the
// taken backup name and keeps the transient rename failure in its chain, and a
// free name is not reported at all.
func TestLostBackupNameWrapsRace(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	if err := os.MkdirAll(filepath.Join(dir, "taken"), 0o700); err != nil {
		t.Fatal(err)
	}
	transient := errors.New("simulated sharing violation")

	if got := lostBackupName(root, "free", transient); got != nil {
		t.Errorf("a free backup name = %v, want nil so the retry continues", got)
	}
	err = lostBackupName(root, "taken", transient)
	var taken *backupNameTakenError
	if !errors.As(err, &taken) {
		t.Fatalf("a taken backup name = %v, want a backupNameTakenError", err)
	}
	if !errors.Is(err, transient) {
		t.Errorf("the transient rename failure is not preserved: %v", err)
	}
	for _, want := range []string{"taken", "was taken by another run", "sharing violation"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("race report %q does not contain %q", err.Error(), want)
		}
	}
}
