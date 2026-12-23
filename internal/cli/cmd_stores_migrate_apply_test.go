package cli

// T-0256: white-box tests of the migration write path that need the package
// seams (migrateLinkFn, migrateRenameFn, migrateRemoveTmpFn) and therefore live
// in package cli. The sandbox is the same one the external tests use: HOME,
// XDG_CONFIG_HOME and APPDATA point into t.TempDir(), so nothing here can reach
// the real ~/.config/tickets or ~/.config/ticket.

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"ticket/internal/domain"
)

// migUnitSandbox points the config home at a fresh directory and returns the
// sandbox root, the legacy store path and the general store path.
func migUnitSandbox(t *testing.T) (root, leg, gen string) {
	t.Helper()
	root = t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, ".config"))
	t.Setenv("APPDATA", filepath.Join(root, "AppData"))
	switch runtime.GOOS {
	case "windows":
		gen = filepath.Join(root, "AppData", "ticket", "tickets")
		leg = filepath.Join(root, "AppData", "tickets")
	case "darwin":
		gen = filepath.Join(root, "Library", "Application Support", "ticket", "tickets")
		leg = filepath.Join(root, "Library", "Application Support", "tickets")
	default:
		gen = filepath.Join(root, ".config", "ticket", "tickets")
		leg = filepath.Join(root, ".config", "tickets")
	}
	return root, leg, gen
}

// migUnitWrite writes one ticket file below dir.
func migUnitWrite(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// migRun runs the command in-process and returns its exit code and output.
func migRun(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr strings.Builder
	code := Run(args, map[string]string{"TICKET_LANG": "en"}, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// migList returns the entry names of a directory, or nil when it is absent.
func migList(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// migAssertNoTmp fails when a publication temp file survived in dir: the
// filter is by the migration prefix, not by suffix, because a temp name never
// starts with "T-" and would otherwise be invisible.
func migAssertNoTmp(t *testing.T, dir string) {
	t.Helper()
	for _, name := range migList(t, dir) {
		if strings.HasPrefix(name, migrateTmpPrefix) {
			t.Errorf("temp file survived: %s", name)
		}
	}
}

// migTickets filters a listing down to the ticket files: the store's own .lock
// (created by the migration run, as by every store command) is not a ticket.
func migTickets(names []string) []string {
	tickets := make([]string, 0, len(names))
	for _, name := range names {
		if strings.HasPrefix(name, "T-") {
			tickets = append(tickets, name)
		}
	}
	return tickets
}

// TestUniqueMigratePathCoversCollisions covers И-6: a second migration within the
// same second must not share a backup directory.
func TestUniqueMigratePathCoversCollisions(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	const base = "legacy-tickets-20261201T090000"
	if got := uniqueMigratePath(root, base); got != base {
		t.Fatalf("free name: got %q, want %q", got, base)
	}
	for _, name := range []string{base, base + "-2"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := uniqueMigratePath(root, base), base+"-3"; got != want {
		t.Errorf("collision: got %q, want %q", got, want)
	}
}

// TestMigratePartialPublicationIsRetryable covers И-7: a failure in the middle of
// the publication stops the run with the legacy store intact and no temp file
// left, and the next run finishes the job (identical bytes count as migrated).
func TestMigratePartialPublicationIsRetryable(t *testing.T) {
	_, leg, gen := migUnitSandbox(t)
	for _, name := range []string{"T-0001-open.md", "T-0002-open.md", "T-0003-open.md"} {
		migUnitWrite(t, leg, name, "body of "+name+"\n")
	}
	prevLink := migrateLinkFn
	t.Cleanup(func() { migrateLinkFn = prevLink })
	calls := 0
	migrateLinkFn = func(oldname, newname string) error {
		calls++
		if calls == 2 {
			return errors.New("simulated publication failure")
		}
		return os.Link(oldname, newname)
	}

	code, _, stderr := migRun(t, "stores", "migrate", "--yes")
	if code != 1 {
		t.Fatalf("partial publication = %d, want 1; stderr: %q", code, stderr)
	}
	if got := migTickets(migList(t, leg)); len(got) != 3 {
		t.Errorf("legacy store = %v, want all three tickets", got)
	}
	if got := migTickets(migList(t, gen)); len(got) != 1 {
		t.Errorf("target store = %v, want the single published ticket", got)
	}
	migAssertNoTmp(t, gen)
	if _, err := os.Stat(filepath.Join(leg, migrateLockName)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the failed run left its legacy lock behind: %v", err)
	}

	migrateLinkFn = prevLink
	code, stdout, stderr := migRun(t, "stores", "migrate", "--yes")
	if code != 0 {
		t.Fatalf("retry = %d, want 0; stderr: %q", code, stderr)
	}
	if !strings.Contains(stdout, "migrated 2 file(s)") {
		t.Errorf("retry published the remainder? stdout: %q", stdout)
	}
	if _, err := os.Stat(leg); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("legacy store still exists after the retry: %v", err)
	}
	if got := migTickets(migList(t, gen)); len(got) != 3 {
		t.Errorf("target store = %v, want all three tickets", got)
	}
	migAssertNoTmp(t, gen)
}

// TestMigrateCrossDeviceFallback covers И-8: only a classified cross-device error
// switches to the copy path, which verifies the copy and then deletes the
// source. Anything else is a plain failure and leaves the legacy store alone.
func TestMigrateCrossDeviceFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("EXDEV is the unix spelling; the windows classification has its own test")
	}
	t.Run("cross device copies and removes", func(t *testing.T) {
		_, leg, gen := migUnitSandbox(t)
		for _, name := range []string{"T-0001-open.md", "T-0002-open.md"} {
			migUnitWrite(t, leg, name, "body of "+name+"\n")
		}
		prev := migrateRenameFn
		t.Cleanup(func() { migrateRenameFn = prev })
		migrateRenameFn = func(_ *os.Root, oldname, newname string) error {
			return &os.LinkError{Op: "rename", Old: oldname, New: newname, Err: syscall.EXDEV}
		}

		code, stdout, stderr := migRun(t, "stores", "migrate", "--yes")
		if code != 0 {
			t.Fatalf("cross-device migration = %d, want 0; stderr: %q", code, stderr)
		}
		if !strings.Contains(stdout, "archived at") {
			t.Errorf("stdout = %q, want the applied line", stdout)
		}
		if _, err := os.Stat(leg); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("legacy store still exists: %v", err)
		}
		if got := migTickets(migList(t, gen)); len(got) != 2 {
			t.Errorf("target store = %v, want both tickets", got)
		}
		// The backup lives in <config>/ticket/backups, the parent of the general
		// store. Deriving it from gen keeps the assertion off any one platform's
		// config root: on darwin it is ~/Library/Application Support, on windows
		// %APPDATA%, and only the linux default is ~/.config.
		backups := migList(t, filepath.Join(filepath.Dir(gen), "backups"))
		if len(backups) != 1 || !strings.HasPrefix(backups[0], migrateBackupPrefix) {
			t.Errorf("backups = %v, want one legacy-tickets-* directory", backups)
		}
		// The copy path verifies CONTENT, not sizes (LOCK L6/И-8): the backup
		// must hold the legacy bytes.
		bak := filepath.Join(filepath.Dir(gen), "backups", backups[0])
		for _, name := range []string{"T-0001-open.md", "T-0002-open.md"} {
			got, err := os.ReadFile(filepath.Join(bak, name))
			if err != nil {
				t.Fatalf("read backup %s: %v", name, err)
			}
			if string(got) != "body of "+name+"\n" {
				t.Errorf("backup %s = %q, want the legacy bytes", name, got)
			}
		}
	})

	t.Run("other errors keep the legacy store", func(t *testing.T) {
		_, leg, _ := migUnitSandbox(t)
		migUnitWrite(t, leg, "T-0001-open.md", "body\n")
		prev := migrateRenameFn
		t.Cleanup(func() { migrateRenameFn = prev })
		migrateRenameFn = func(*os.Root, string, string) error { return errors.New("simulated ENOTEMPTY") }

		code, _, stderr := migRun(t, "stores", "migrate", "--yes")
		if code != 1 {
			t.Fatalf("failed commit = %d, want 1; stderr: %q", code, stderr)
		}
		if _, err := os.Stat(filepath.Join(leg, "T-0001-open.md")); err != nil {
			t.Errorf("the legacy ticket is gone after a failed commit: %v", err)
		}
	})
}

// TestMoveLegacyCrossDeviceRefusesMismatch covers the re-verify guard and the
// .partial marker: a copy that does not match the inventory is never treated as
// a backup, and the source is left untouched.
func TestMoveLegacyCrossDeviceRefusesMismatch(t *testing.T) {
	_, leg, _ := migUnitSandbox(t)
	migUnitWrite(t, leg, "T-0001-open.md", "body\n")
	bak := filepath.Join(t.TempDir(), "legacy-tickets-test")

	want := []migrateFile{{rel: "T-0001-open.md"}} // zero digest: never matches
	if _, err := moveLegacyCrossDevice(leg, bak, want, nil); err == nil {
		t.Fatal("a mismatching copy must not be accepted as a backup")
	}
	if _, err := os.Stat(bak); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the backup name must be parked as .partial, not kept: %v", err)
	}
	if _, err := os.Stat(bak + migratePartialSuffix); err != nil {
		t.Errorf("the incomplete copy is not marked .partial: %v", err)
	}
	if _, err := os.Stat(filepath.Join(leg, "T-0001-open.md")); err != nil {
		t.Errorf("the legacy ticket was removed without a verified backup: %v", err)
	}
}

func TestApplyMigrateRefusesLstatFailureBeforeWrites(t *testing.T) {
	_, leg, _ := migUnitSandbox(t)
	badCfg := filepath.Join(t.TempDir(), "broken") + "\x00"
	var stdout, stderr strings.Builder
	code := applyMigrate(domain.LangEN, leg, filepath.Join(badCfg, "tickets"), migratePlan{}, &stdout, &stderr)
	if code != exitError {
		t.Fatalf("applyMigrate with an Lstat failure = %d, want %d; stderr: %q", code, exitError, stderr.String())
	}
	if !strings.Contains(stderr.String(), "migration failed (prepare):") {
		t.Errorf("stderr = %q, want a prepare-stage failure", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
}
