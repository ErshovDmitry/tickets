package cli_test

// T-0249: happy-path tests for the multi-store list mode (plan §4/§6):
// --all-projects and --stores, the STORE column, per-store filters, store
// order, the unavailable-store skip and the replacement (not addition) of
// -C/TICKETS_DIR. The error matrix lives in cmd_list_multi_errors_test.go.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ticket/internal/index"
)

func assertIndexMissing(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, index.IndexName)); !os.IsNotExist(err) {
		t.Errorf("read-only command wrote an index in %s: %v", dir, err)
	}
}

// multiRow renders one expected multi-list line (the §4 row contract).
func multiRow(num int, store, status, typ, title string) string {
	return fmt.Sprintf("T-%04d  %-10s  %-7s  %s", num, store, status, typ+": "+title)
}

// multiFixture builds the general + alpha + beta sandbox stores:
// general: T-0001 open BUG normal (project general);
// alpha: T-0001 open BUG normal (alpha), T-0002 done BUG high (alpha),
//
//	T-0003 open BUG normal (custom — STORE must still be alpha),
//	archive T-0009 done, deleted T-0007 closed;
//
// beta: T-0001 open ENH high (beta), archive T-0008 done.
func multiFixture(t *testing.T) string {
	t.Helper()
	root := regSandbox(t)
	gen := regMakeStore(t, regGeneralDir(root))
	writeStoreTicket(t, gen, "T-0001-open.md", 1, "open", "BUG", "normal", "General one", "general")
	alpha := regMakeStore(t, filepath.Join(root, "alpha", "tickets"))
	writeStoreTicket(t, alpha, "T-0001-open.md", 1, "open", "BUG", "normal", "Alpha one", "alpha")
	writeStoreTicket(t, alpha, "T-0002-done.md", 2, "done", "BUG", "high", "Alpha two", "alpha")
	writeStoreTicket(t, alpha, "T-0003-open.md", 3, "open", "BUG", "normal", "Alpha three", "custom")
	writeStoreTicket(t, filepath.Join(alpha, "archive"), "T-0009-done.md", 9, "done", "BUG", "normal", "Alpha archived", "alpha")
	writeStoreTicket(t, filepath.Join(alpha, "deleted"), "T-0007-closed.md", 7, "closed", "BUG", "normal", "Alpha deleted", "alpha")
	beta := regMakeStore(t, filepath.Join(root, "beta", "tickets"))
	writeStoreTicket(t, beta, "T-0001-open.md", 1, "open", "ENH", "high", "Beta one", "beta")
	writeStoreTicket(t, filepath.Join(beta, "archive"), "T-0008-done.md", 8, "done", "BUG", "normal", "Beta archived", "beta")
	regWriteRegistry(t, root,
		regProjectJSON("alpha", alpha, "Alpha")+","+regProjectJSON("beta", beta, "Beta"))
	return root
}

// TestListAllProjectsNoDedup pins the core matrix case (plan §6): two
// stores both owning T-0001 print two rows — no global sort, no dedup —
// each carrying its STORE name.
func TestListAllProjectsNoDedup(t *testing.T) {
	root := regSandbox(t)
	gen := regMakeStore(t, regGeneralDir(root))
	writeStoreTicket(t, gen, "T-0001-open.md", 1, "open", "BUG", "normal", "General one", "general")
	alpha := regMakeStore(t, filepath.Join(root, "alpha", "tickets"))
	writeStoreTicket(t, alpha, "T-0001-open.md", 1, "open", "BUG", "normal", "Alpha one", "alpha")
	regWriteRegistry(t, root, regProjectJSON("alpha", alpha, ""))

	code, stdout, stderr := runRegCLI(t, []string{"list", "--all-projects"}, map[string]string{})
	if code != 0 {
		t.Fatalf("list --all-projects = %d, want 0; stderr: %q", code, stderr)
	}
	want := multiRow(1, "general", "open", "BUG", "General one") + "\n" +
		multiRow(1, "alpha", "open", "BUG", "Alpha one") + "\n"
	if stdout != want {
		t.Errorf("stdout mismatch:\n got: %q\nwant: %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	assertIndexMissing(t, gen)
	assertIndexMissing(t, alpha)
}

// TestListStoresGivenOrder pins the --stores list order (plan §4): beta
// rows come before alpha rows although the registry lists alpha first.
func TestListStoresGivenOrder(t *testing.T) {
	root := multiFixture(t)
	code, stdout, stderr := runRegCLI(t, []string{"list", "--stores", "beta,alpha"}, map[string]string{})
	if code != 0 {
		t.Fatalf("list --stores beta,alpha = %d, want 0; stderr: %q", code, stderr)
	}
	want := multiRow(1, "beta", "open", "ENH", "Beta one") + "\n" +
		multiRow(1, "alpha", "open", "BUG", "Alpha one") + "\n" +
		multiRow(3, "alpha", "open", "BUG", "Alpha three") + "\n"
	if stdout != want {
		t.Errorf("stdout mismatch:\n got: %q\nwant: %q", stdout, want)
	}
	for _, dir := range []string{regGeneralDir(root), filepath.Join(root, "alpha", "tickets"), filepath.Join(root, "beta", "tickets")} {
		assertIndexMissing(t, dir)
	}
}

// TestListMultiFilters covers the AND semantics of -P/status/type/priority
// inside every store (plan §4) and the STORE column carrying the store
// name, never the ticket's own Project field.
func TestListMultiFilters(t *testing.T) {
	multiFixture(t)
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"project filter", []string{"list", "-P", "alpha", "--all-projects"},
			multiRow(1, "alpha", "open", "BUG", "Alpha one") + "\n"},
		{"status filter", []string{"list", "done", "--all-projects"},
			multiRow(2, "alpha", "done", "BUG", "Alpha two") + "\n"},
		{"type filter", []string{"list", "--type", "ENH", "--all-projects"},
			multiRow(1, "beta", "open", "ENH", "Beta one") + "\n"},
		{"priority filter", []string{"list", "--priority", "high", "--all-projects"},
			multiRow(1, "beta", "open", "ENH", "Beta one") + "\n"},
		// t.Project=custom, STORE=alpha (plan §4/§6).
		{"store column is the store name", []string{"list", "-P", "custom", "--all-projects"},
			multiRow(3, "alpha", "open", "BUG", "Alpha three") + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runRegCLI(t, tc.args, map[string]string{})
			if code != 0 {
				t.Fatalf("%v = %d, want 0; stderr: %q", tc.args, code, stderr)
			}
			if stdout != tc.want {
				t.Errorf("stdout = %q, want %q", stdout, tc.want)
			}
		})
	}
}

// TestListMultiArchiveDeleted covers the archive/deleted sources acting in
// every store (plan §4).
func TestListMultiArchiveDeleted(t *testing.T) {
	multiFixture(t)
	code, stdout, _ := runRegCLI(t, []string{"list", "archive", "--all-projects"}, map[string]string{})
	if code != 0 {
		t.Fatalf("list archive --all-projects = %d, want 0", code)
	}
	want := multiRow(9, "alpha", "done", "BUG", "Alpha archived") + "\n" +
		multiRow(8, "beta", "done", "BUG", "Beta archived") + "\n"
	if stdout != want {
		t.Errorf("archive stdout = %q, want %q", stdout, want)
	}
	code, stdout, _ = runRegCLI(t, []string{"list", "deleted", "--all-projects"}, map[string]string{})
	if code != 0 {
		t.Fatalf("list deleted --all-projects = %d, want 0", code)
	}
	want = multiRow(7, "alpha", "closed", "BUG", "Alpha deleted") + "\n"
	if stdout != want {
		t.Errorf("deleted stdout = %q, want %q", stdout, want)
	}
}

// TestListStoresMissingSelected covers the unavailable-store skip (plan
// §4/§6): an attributed stderr warning naming the store, the remaining
// rows on stdout, exit 0.
func TestListStoresMissingSelected(t *testing.T) {
	root := regSandbox(t)
	alpha := regMakeStore(t, filepath.Join(root, "alpha", "tickets"))
	writeStoreTicket(t, alpha, "T-0001-open.md", 1, "open", "BUG", "normal", "Alpha one", "alpha")
	betaPath := filepath.Join(root, "beta", "tickets") // never created
	regWriteRegistry(t, root,
		regProjectJSON("alpha", alpha, "")+","+regProjectJSON("beta", betaPath, ""))

	code, stdout, stderr := runRegCLI(t, []string{"list", "--stores", "alpha,beta"},
		map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("list --stores alpha,beta = %d, want 0; stderr: %q", code, stderr)
	}
	want := multiRow(1, "alpha", "open", "BUG", "Alpha one") + "\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if !strings.Contains(stderr, "store beta is unavailable") {
		t.Errorf("stderr %q missing the attributed skip warning", stderr)
	}
}

// TestListStoresSingleName pins the single-name multi-mode (plan §4/§6):
// one --stores name still prints the STORE column and the multi format.
func TestListStoresSingleName(t *testing.T) {
	multiFixture(t)
	code, stdout, _ := runRegCLI(t, []string{"list", "--stores", "alpha"}, map[string]string{})
	if code != 0 {
		t.Fatalf("list --stores alpha = %d, want 0", code)
	}
	want := multiRow(1, "alpha", "open", "BUG", "Alpha one") + "\n" +
		multiRow(3, "alpha", "open", "BUG", "Alpha three") + "\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

// TestListScopeReplacesCFlag pins the replace-not-add rule (plan §4/§6):
// -C names a store, --stores another — only the --stores store is listed.
func TestListScopeReplacesCFlag(t *testing.T) {
	multiFixture(t)
	other := regMakeStore(t, filepath.Join(t.TempDir(), "other", "tickets"))
	writeStoreTicket(t, other, "T-0099-open.md", 99, "open", "BUG", "normal", "Other one", "other")
	code, stdout, stderr := runRegCLI(t, []string{"-C", other, "list", "--stores", "alpha"}, map[string]string{})
	if code != 0 {
		t.Fatalf("list -C other --stores alpha = %d, want 0; stderr: %q", code, stderr)
	}
	if strings.Contains(stdout, "T-0099") {
		t.Errorf("stdout %q must not contain the -C store rows", stdout)
	}
	if !strings.Contains(stdout, "T-0001") || !strings.Contains(stdout, "alpha") {
		t.Errorf("stdout %q missing the alpha rows", stdout)
	}
}

// TestListMultiEmptyResult pins the usual NoTickets line for an empty
// multi-store result (plan §4).
func TestListMultiEmptyResult(t *testing.T) {
	multiFixture(t)
	code, stdout, _ := runRegCLI(t, []string{"list", "closed", "--all-projects"}, map[string]string{})
	if code != 0 {
		t.Fatalf("list closed --all-projects = %d, want 0", code)
	}
	if stdout != "Нет тикетов (closed).\n" {
		t.Errorf("stdout = %q, want the NoTickets line", stdout)
	}
}
