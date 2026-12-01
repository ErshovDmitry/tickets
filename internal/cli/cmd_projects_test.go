package cli_test

// T-0249: tests for `ticket projects` (plan §4/§6) plus the shared registry
// sandbox helpers used by the cmd_stores / cmd_list_multi / cmd_show_project
// / cmd_new_attribution tests. Every fixture lives in t.TempDir(): the
// userConfigDir seam is driven through HOME/XDG_CONFIG_HOME/APPDATA, never
// the real HOME, and no test touches the real tickets dir.

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"ticket/internal/cli"
)

// regSandbox points os.UserConfigDir at a fresh sandbox root (in-process
// tests). t.Setenv is process-wide, so these tests must never be parallel.
func regSandbox(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, kv := range regHomeEnv(root) {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	return root
}

// regHomeEnv is regSandbox as extraEnv pairs for runBinEnv subprocesses.
func regHomeEnv(root string) []string {
	return []string{
		"HOME=" + root,
		"XDG_CONFIG_HOME=" + filepath.Join(root, ".config"),
		"APPDATA=" + filepath.Join(root, "AppData"),
	}
}

// regUserConfigDir mirrors os.UserConfigDir for the sandboxed environment.
func regUserConfigDir(root string) string {
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(root, "AppData")
	case "darwin":
		return filepath.Join(root, "Library", "Application Support")
	default:
		return filepath.Join(root, ".config")
	}
}

// regTicketConfigDir is the ticket config dir: <userConfig>/ticket.
func regTicketConfigDir(root string) string {
	return filepath.Join(regUserConfigDir(root), "ticket")
}

// regGeneralDir is the built-in general store: <userConfig>/ticket/tickets.
func regGeneralDir(root string) string {
	return filepath.Join(regTicketConfigDir(root), "tickets")
}

// regWriteRegistry writes a valid v1 registry with the given projects JSON
// array elements (already comma-separated; empty means an empty registry).
func regWriteRegistry(t *testing.T, root, projects string) {
	t.Helper()
	dir := regTicketConfigDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"version":1,"projects":[` + projects + `]}`
	if err := os.WriteFile(filepath.Join(dir, "ticket.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// regWriteBrokenRegistry writes a registry file that fails strict decoding.
func regWriteBrokenRegistry(t *testing.T, root string) {
	t.Helper()
	dir := regTicketConfigDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ticket.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// regProjectJSON renders one registry entry.
func regProjectJSON(name, path, description string) string {
	return fmt.Sprintf(`{"name":%q,"path":%q,"description":%q}`, name, path, description)
}

// regMakeStore creates a store directory and returns it.
func regMakeStore(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeStoreTicket writes a valid v2 ticket file with full field control
// (type/priority are not fixed, unlike writeJSONTicket).
func writeStoreTicket(t *testing.T, dir, name string, num int, status, typ, prio, title, project string) {
	t.Helper()
	body := fmt.Sprintf(`# T-%04d · %s: %s

- Status (Статус): %s
- Priority (Приоритет): %s
- Created (Создан): 2026-09-08 12:00 · by (кем): tester
- Project (Проект): %s

## Summary (Кратко)
%s

## Details (Подробности)
details of %s

## User comments (Комментарии от пользователя)

## Comments (Комментарии)

## Journal (Журнал)
- 2026-09-08 12:00 — ticket created (tester).
`, num, typ, title, status, prio, project, title, title)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// runRegCLI is runJSONList with a caller-supplied env map.
func runRegCLI(t *testing.T, args []string, env map[string]string) (int, string, string) {
	t.Helper()
	var stdout, stderr strings.Builder
	code := cli.Run(args, env, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// TestProjectsInventoryEN covers the full inventory table (plan §4/§6):
// general first, then registry JSON order; a missing registry path is
// exists=no stale=yes tickets=- with a stderr warning; the ticket count
// spans main + archive + deleted; the exit stays 0.
func TestProjectsInventoryEN(t *testing.T) {
	root := regSandbox(t)
	gen := regMakeStore(t, regGeneralDir(root))
	writeStoreTicket(t, gen, "T-0001-open.md", 1, "open", "BUG", "normal", "General one", "general")
	alpha := regMakeStore(t, filepath.Join(root, "alpha", "tickets"))
	writeStoreTicket(t, alpha, "T-0001-open.md", 1, "open", "BUG", "normal", "Alpha one", "alpha")
	writeStoreTicket(t, alpha, "T-0002-done.md", 2, "done", "BUG", "normal", "Alpha two", "alpha")
	writeStoreTicket(t, filepath.Join(alpha, "archive"), "T-0003-done.md", 3, "done", "BUG", "normal", "Alpha archived", "alpha")
	writeStoreTicket(t, filepath.Join(alpha, "deleted"), "T-0004-closed.md", 4, "closed", "BUG", "normal", "Alpha deleted", "alpha")
	betaPath := filepath.Join(root, "beta", "tickets") // never created
	regWriteRegistry(t, root,
		regProjectJSON("alpha", alpha, "Alpha tracker")+","+regProjectJSON("beta", betaPath, ""))

	code, stdout, stderr := runRegCLI(t, []string{"projects"}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("projects = %d, want 0; stderr: %q", code, stderr)
	}
	want := strings.Join([]string{
		"PROJECT PATH EXISTS TICKETS STALE DESCRIPTION",
		fmt.Sprintf("general %s yes 1 no ", gen),
		fmt.Sprintf("alpha %s yes 4 no Alpha tracker", alpha),
		fmt.Sprintf("beta %s no - yes ", betaPath),
	}, "\n") + "\n"
	if stdout != want {
		t.Errorf("stdout mismatch:\n got: %q\nwant: %q", stdout, want)
	}
	wantWarn := fmt.Sprintf("ticket: warning: project beta was moved or deleted (%s)\n", betaPath)
	if stderr != wantWarn {
		t.Errorf("stderr = %q, want %q", stderr, wantWarn)
	}
}

// TestProjectsGeneralMissingRU pins the RU table and the pre-init general
// store (plan §2/§6): exists=no is normal, stale=no, no moved/deleted
// message, exit 0.
func TestProjectsGeneralMissingRU(t *testing.T) {
	root := regSandbox(t)
	regWriteRegistry(t, root, "")
	code, stdout, stderr := runRegCLI(t, []string{"projects"}, map[string]string{})
	if code != 0 {
		t.Fatalf("projects = %d, want 0; stderr: %q", code, stderr)
	}
	want := "ПРОЕКТ ПУТЬ СУЩЕСТВУЕТ ТИКЕТЫ УСТАРЕЛ ОПИСАНИЕ\n" +
		fmt.Sprintf("general %s no - no \n", regGeneralDir(root))
	if stdout != want {
		t.Errorf("stdout mismatch:\n got: %q\nwant: %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty (no stale message for general)", stderr)
	}
}

// TestProjectsBrokenRegistry covers the localized exit 1 for projects on a
// broken registry (plan §2/§6), in both languages.
func TestProjectsBrokenRegistry(t *testing.T) {
	for _, tc := range []struct {
		name, lang, wantErr string
	}{
		{"en", "en", "cannot read registry"},
		{"ru", "ru", "не удалось прочитать реестр"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := regSandbox(t)
			regWriteBrokenRegistry(t, root)
			code, stdout, stderr := runRegCLI(t, []string{"projects"}, map[string]string{"TICKET_LANG": tc.lang})
			if code != 1 {
				t.Fatalf("projects = %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, tc.wantErr) {
				t.Errorf("stderr %q missing %q", stderr, tc.wantErr)
			}
		})
	}
}

// TestProjectsExtraArgsRejected pins the usage-error exit for arguments.
func TestProjectsExtraArgsRejected(t *testing.T) {
	regSandbox(t)
	code, _, _ := runRegCLI(t, []string{"projects", "extra"}, map[string]string{})
	if code != 1 {
		t.Fatalf("projects extra = %d, want 1", code)
	}
}

// TestProjectsLegacyHintAdded covers T-0256/К-5 for the projects inventory: the
// hint is a stderr-only addition and the table plus the exit code are unchanged.
func TestProjectsLegacyHintAdded(t *testing.T) {
	root := regSandbox(t)
	regWriteRegistry(t, root, "")
	code, stdout, stderr := runRegCLI(t, []string{"projects"}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 || stderr != "" {
		t.Fatalf("projects = %d (stderr %q), want 0 with empty stderr", code, stderr)
	}
	legacy := filepath.Join(regUserConfigDir(root), "tickets")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	withHint, hintedStdout, hintedStderr := runRegCLI(t, []string{"projects"}, map[string]string{"TICKET_LANG": "en"})
	if withHint != code {
		t.Errorf("exit changed by the hint: %d, want %d", withHint, code)
	}
	if hintedStdout != stdout {
		t.Errorf("stdout changed by the hint:\n%q\n->\n%q", stdout, hintedStdout)
	}
	if !strings.Contains(hintedStderr, "legacy store found at "+legacy) {
		t.Errorf("stderr = %q, want the legacy-store hint", hintedStderr)
	}
}
