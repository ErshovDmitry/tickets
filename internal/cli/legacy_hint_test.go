package cli_test

// T-0256: tests for the legacy-store hint helper (К-5). The hint is a single
// stderr line derived from one Lstat: it appears for a real directory, stays
// silent for an absent path, a symlink or a regular file, and never touches
// stdout — the "exit codes and stdout are unchanged" property is asserted
// together with the localization in cmd_stores_migrate_i18n_test.go.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestLegacyHintSilentWhenStoreIsNotRealDirectory covers the Lstat semantics:
// only a real directory counts as a legacy store.
func TestLegacyHintSilentWhenStoreIsNotRealDirectory(t *testing.T) {
	t.Run("regular file", func(t *testing.T) {
		root := regSandbox(t)
		if err := os.MkdirAll(regUserConfigDir(root), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(migLegacyDir(root), []byte("not a store"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, stderr := runRegCLI(t, []string{"stores"}, map[string]string{"TICKET_LANG": "en"})
		if strings.Contains(stderr, "legacy store found at") {
			t.Errorf("a regular file must not be reported as a store: %q", stderr)
		}
	})

	t.Run("symlink", func(t *testing.T) {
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
		_, _, stderr := runRegCLI(t, []string{"stores"}, map[string]string{"TICKET_LANG": "en"})
		if strings.Contains(stderr, "legacy store found at") {
			t.Errorf("a symlink must not be reported as a store: %q", stderr)
		}
	})
}

// TestLegacyHintDoesNotCountTickets pins that the hint is content-blind: an
// empty legacy directory is reported and a store full of non-ticket files is
// still reported, with no ticket ever parsed.
func TestLegacyHintDoesNotCountTickets(t *testing.T) {
	root := regSandbox(t)
	empty := migLegacyDir(root)
	if err := os.MkdirAll(empty, 0o700); err != nil {
		t.Fatal(err)
	}
	_, _, stderr := runRegCLI(t, []string{"projects"}, map[string]string{"TICKET_LANG": "en"})
	if !strings.Contains(stderr, "legacy store found at") {
		t.Errorf("an empty legacy store must be reported: %q", stderr)
	}
	migWriteFile(t, empty, "notes.txt", "not a ticket")
	_, _, stderr = runRegCLI(t, []string{"projects"}, map[string]string{"TICKET_LANG": "en"})
	if !strings.Contains(stderr, "legacy store found at") {
		t.Errorf("the hint must not depend on the store content: %q", stderr)
	}
}
