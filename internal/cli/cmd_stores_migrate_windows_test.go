//go:build windows

package cli

// T-0256 (И-10): the Windows-only half of the migration tests. Two properties
// cannot be exercised on unix at all: the errno classification (ERROR_ACCESS_DENIED,
// ERROR_SHARING_VIOLATION, ERROR_NOT_SAME_DEVICE have nothing to do with the unix
// numbers) and the fact that the commit rename happens after every handle this
// process opened inside the legacy store is closed.

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestMigrateWindowsErrnoClassification pins the per-OS errno mapping: only the
// Windows sharing errors are retried and only ERROR_NOT_SAME_DEVICE starts the
// copy fallback.
func TestMigrateWindowsErrnoClassification(t *testing.T) {
	wrap := func(errno syscall.Errno) error {
		return &os.LinkError{Op: "rename", Old: "a", New: "b", Err: errno}
	}
	for _, tc := range []struct {
		name      string
		errno     syscall.Errno
		transient bool
		crossDev  bool
	}{
		{"access denied", windows.ERROR_ACCESS_DENIED, true, false},
		{"sharing violation", windows.ERROR_SHARING_VIOLATION, true, false},
		{"not same device", windows.ERROR_NOT_SAME_DEVICE, false, true},
		{"directory not empty", syscall.ERROR_DIR_NOT_EMPTY, false, false},
		{"file not found", windows.ERROR_FILE_NOT_FOUND, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := wrap(tc.errno)
			if got := isTransientMigrateErr(err); got != tc.transient {
				t.Errorf("isTransientMigrateErr = %v, want %v", got, tc.transient)
			}
			if got := isCrossDeviceErr(err); got != tc.crossDev {
				t.Errorf("isCrossDeviceErr = %v, want %v", got, tc.crossDev)
			}
		})
	}
	if isTransientMigrateErr(errors.New("plain")) || isCrossDeviceErr(errors.New("plain")) {
		t.Error("a plain error must be classified as neither transient nor cross-device")
	}
}

// TestMigrateWindowsCommitAfterHandlesClosed pins the ordering requirement
// (И-10): Windows refuses to rename a directory that still has an open handle
// inside it, so the commit rename only succeeds once nothing holds the legacy
// store. The refused run must leave the store intact, and the retry after the
// handle is released must finish the job.
func TestMigrateWindowsCommitAfterHandlesClosed(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	_, leg, gen := migUnitSandbox(t)
	migUnitWrite(t, leg, "T-0001-open.md", "body of the ticket\n")
	held, err := os.Open(filepath.Join(leg, "T-0001-open.md"))
	if err != nil {
		t.Fatal(err)
	}

	code, _, stderr := migRun(t, "stores", "migrate", "--yes")
	if code != 1 {
		t.Fatalf("migration with an open handle = %d, want 1; stderr: %q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(leg, "T-0001-open.md")); err != nil {
		t.Errorf("the refused run removed the legacy ticket: %v", err)
	}

	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := migRun(t, "stores", "migrate", "--yes")
	if code != 0 {
		t.Fatalf("retry after releasing the handle = %d, want 0; stderr: %q", code, stderr)
	}
	if !strings.Contains(stdout, "migrated") {
		t.Errorf("stdout = %q", stdout)
	}
	if _, err := os.Stat(filepath.Join(gen, "T-0001-open.md")); err != nil {
		t.Errorf("the ticket did not land in the target store: %v", err)
	}
	if _, err := os.Stat(leg); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the legacy store survived the commit: %v", err)
	}
}

// TestMigrateWindowsReservedNames covers the second half of И-10: Windows
// resolves NUL, COM1 and the rest to devices whatever the directory is, so such
// a name is never transferable and the legacy store keeps it. The names cannot
// be created through the Windows API, so the filter is asserted on the
// classifier the inventory uses; the exclusion itself is what the dry-run test
// pins for the names a sandbox can hold.
func TestMigrateWindowsReservedNames(t *testing.T) {
	for _, name := range []string{"NUL", "nul", "Nul.txt", "COM1", "com9.log", "LPT1", "CON.md", "PRN ", "AUX"} {
		if !isReservedMigrateName(name) {
			t.Errorf("%q: not classified as a device name", name)
		}
	}
	for _, name := range []string{"T-0001-open.md", "notes.txt", "COM0", "COM10", "CONSOLE.md"} {
		if isReservedMigrateName(name) {
			t.Errorf("%q: wrongly classified as a device name", name)
		}
	}
}

// TestMigrateWindowsBackupRaceNotRetried covers LOCK L26: a lost race for the
// backup name stops the run at once — no transient backoff — and the legacy
// store stays where it is.
func TestMigrateWindowsBackupRaceNotRetried(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	leg := filepath.Join(dir, "legacy")
	if err := os.MkdirAll(filepath.Join(leg, "archive"), 0o700); err != nil {
		t.Fatal(err)
	}
	// A non-empty target directory makes the rename fail non-transiently.
	taken := filepath.Join(dir, "taken")
	if err := os.MkdirAll(taken, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(taken, "occupied"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	if err := migrateRename(root, "legacy", "taken"); err == nil {
		t.Fatal("renaming onto an existing directory must fail")
	}
	// The full transient backoff takes about 1.5 s; anything under half a
	// second means the race was not retried.
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Errorf("the lost race was retried for %v", elapsed)
	}
	if _, err := os.Stat(leg); err != nil {
		t.Errorf("the legacy store is gone after the refused rename: %v", err)
	}
}

// TestMigrateWindowsCrossDeviceRelocks covers LOCK L25 on Windows: the commit
// rename has to release the legacy lock (the directory cannot be renamed with an
// open handle inside it), so the copy path takes the lock again before it
// deletes anything and the run still ends with the legacy store gone.
func TestMigrateWindowsCrossDeviceRelocks(t *testing.T) {
	_, leg, gen := migUnitSandbox(t)
	migUnitWrite(t, leg, "T-0001-open.md", "body of the ticket\n")
	prev := migrateRenameFn
	t.Cleanup(func() { migrateRenameFn = prev })
	migrateRenameFn = func(_ *os.Root, oldname, newname string) error {
		return &os.LinkError{Op: "rename", Old: oldname, New: newname, Err: windows.ERROR_NOT_SAME_DEVICE}
	}

	code, _, stderr := migRun(t, "stores", "migrate", "--yes")
	if code != 0 {
		t.Fatalf("cross-device migration = %d, want 0; stderr: %q", code, stderr)
	}
	if _, err := os.Stat(leg); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("legacy store still exists after the copy path: %v", err)
	}
	if got := migTickets(migList(t, gen)); len(got) != 1 {
		t.Errorf("target store = %v, want the migrated ticket", got)
	}
	if got := migTickets(migList(t, filepath.Join(filepath.Dir(gen), "backups"))); len(got) != 0 {
		t.Errorf("backups gained a ticket at its root: %v", got)
	}
}
