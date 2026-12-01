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
