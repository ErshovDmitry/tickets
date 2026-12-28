package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ticket/internal/domain"
)

func runSearchCLI(t *testing.T, dir, lang string, args ...string) (string, string, int) {
	t.Helper()
	all := append([]string{"search"}, args...)
	return runDeleteCLI(t, dir, lang, all...)
}

func seedSearchLocations(t *testing.T, dir string) {
	t.Helper()
	newTicketPath(t, dir, "en", "QuasarCross main item", "-t", "BUG", "-p", "high", "-P", "AlphaProj")
	archPath := newTicketPath(t, dir, "en", "QuasarCross archive item", "-t", "OPS", "-p", "low", "-P", "alphaproj")
	if _, se, code := runDeleteCLI(t, dir, "en", "set", "2", "done"); code != 0 {
		t.Fatalf("set 2 done: code=%d stderr=%q", code, se)
	}
	if _, se, code := runDeleteCLI(t, dir, "en", "archive", "2"); code != 0 {
		t.Fatalf("archive 2: code=%d stderr=%q (created %s)", code, se, archPath)
	}
	delPath := newTicketPath(t, dir, "en", "QuasarCross deleted item", "-t", "TD", "-p", "normal", "-P", "AlphaProj")
	deleteTicketByPath(t, dir, "en", delPath)
}

func TestSearchCLI_ThreeLocationsExactPlainFormat(t *testing.T) {
	dir := resolvedTempDir(t)
	seedSearchLocations(t, dir)

	so, se, code := runSearchCLI(t, dir, "en", "QuasarCross")
	if code != 0 || se != "" {
		t.Fatalf("search: code=%d stderr=%q, want 0 and empty stderr", code, se)
	}
	want := "T-0001  open     main     BUG: QuasarCross main item\n    ↳ title,summary: # T-0001 · BUG: QuasarCross main item\n" +
		"T-0002  done     archive  OPS: QuasarCross archive item\n    ↳ title,summary: # T-0002 · OPS: QuasarCross archive item\n" +
		"T-0003  deleted  deleted  TD: QuasarCross deleted item\n    ↳ title,summary: # T-0003 · TD: QuasarCross deleted item\n"
	if so != want {
		t.Errorf("stdout mismatch:\n got: %q\nwant: %q", so, want)
	}

	so, se, code = runSearchCLI(t, dir, "en", "QuasarCross", "--where", "archive", "--where", "deleted")
	wantLocs := "T-0002  done     archive  OPS: QuasarCross archive item\n    ↳ title,summary: # T-0002 · OPS: QuasarCross archive item\n" +
		"T-0003  deleted  deleted  TD: QuasarCross deleted item\n    ↳ title,summary: # T-0003 · TD: QuasarCross deleted item\n"
	if code != 0 || se != "" || so != wantLocs {
		t.Errorf("--where archive --where deleted: code=%d stderr=%q\n got: %q\nwant: %q", code, se, so, wantLocs)
	}

	so, _, code = runSearchCLI(t, dir, "en", "QuasarCross", "--where", "main")
	if code != 0 || !strings.Contains(so, "main     BUG") || strings.Contains(so, "archive") || strings.Contains(so, "deleted") {
		t.Errorf("--where main stdout = %q", so)
	}
}

func TestSearchCLI_AndTermsAndSections(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "OrionNeedle header", "-d", "bodytoken lives here\nsecond line")

	so, se, code := runSearchCLI(t, dir, "en", "OrionNeedle", "bodytoken")
	want := "T-0001  open     main     BUG: OrionNeedle header\n    ↳ title,summary,details: # T-0001 · BUG: OrionNeedle header\n"
	if code != 0 || se != "" || so != want {
		t.Errorf("AND match: code=%d stderr=%q\n got: %q\nwant: %q", code, se, so, want)
	}

	so, se, code = runSearchCLI(t, dir, "en", "OrionNeedle", "missingtoken")
	if code != 0 || se != "" || so != "No matches.\n" {
		t.Errorf("AND miss: code=%d stdout=%q stderr=%q", code, so, se)
	}

	so, _, code = runSearchCLI(t, dir, "en", "bodytoken")
	if code != 0 || !strings.Contains(so, "    ↳ details: bodytoken lives here\n") {
		t.Errorf("details-only match sections/snippet: %q", so)
	}
}

func TestSearchCLI_FiltersAND(t *testing.T) {
	dir := resolvedTempDir(t)
	seedSearchLocations(t, dir)
	wipPath := newTicketPath(t, dir, "en", "QuasarCross wip item")
	if _, se, code := runDeleteCLI(t, dir, "en", "set", "4", "wip"); code != 0 {
		t.Fatalf("set 4 wip (%s): %s", wipPath, se)
	}
	newTicketPath(t, dir, "en", "QuasarCross closed item")
	if _, se, code := runDeleteCLI(t, dir, "en", "set", "5", "done"); code != 0 {
		t.Fatalf("set 5 done: %s", se)
	}
	if _, se, code := runDeleteCLI(t, dir, "en", "set", "5", "closed"); code != 0 {
		t.Fatalf("set 5 closed: %s", se)
	}

	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"type OPS", []string{"QuasarCross", "--type", "OPS"}, []string{"T-0002"}},
		{"type miss", []string{"QuasarCross", "--type", "ENH"}, nil},
		{"priority high", []string{"QuasarCross", "--priority", "high"}, []string{"T-0001"}},
		{"project AlphaProj", []string{"QuasarCross", "-P", "AlphaProj"}, []string{"T-0001", "T-0003"}},
		{"project alphaproj case", []string{"QuasarCross", "-P", "alphaproj"}, []string{"T-0002"}},
		{"project upper miss", []string{"QuasarCross", "-P", "ALPHAPROJ"}, nil},
		{"status open", []string{"QuasarCross", "--status", "open"}, []string{"T-0001"}},
		{"status wip", []string{"QuasarCross", "--status", "wip"}, []string{"T-0004"}},
		{"status done", []string{"QuasarCross", "--status", "done"}, []string{"T-0002"}},
		{"status closed", []string{"QuasarCross", "--status", "closed"}, []string{"T-0005"}},
		{"where archive status done", []string{"QuasarCross", "--where", "archive", "--status", "done"}, []string{"T-0002"}},
		{"where archive status open", []string{"QuasarCross", "--where", "archive", "--status", "open"}, nil},
		{"AND all", []string{"QuasarCross", "--type", "BUG", "--priority", "high", "-P", "AlphaProj"}, []string{"T-0001"}},
		{"AND mismatch", []string{"QuasarCross", "--type", "BUG", "--priority", "low"}, nil},
		{"mixed terms flags", []string{"QuasarCross", "--type", "OPS", "archive"}, []string{"T-0002"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			so, se, code := runSearchCLI(t, dir, "en", tc.args...)
			if code != 0 || se != "" {
				t.Fatalf("code=%d stderr=%q", code, se)
			}
			if len(tc.want) == 0 {
				if so != "No matches.\n" {
					t.Errorf("stdout = %q, want No matches.", so)
				}
				return
			}
			lines := strings.Split(strings.TrimSuffix(so, "\n"), "\n")
			if len(lines) != 2*len(tc.want) {
				t.Fatalf("got %d lines, want %d: %q", len(lines), 2*len(tc.want), so)
			}
			for i, num := range tc.want {
				if !strings.HasPrefix(lines[2*i], num+"  ") {
					t.Errorf("line %d = %q, want prefix %s", 2*i, lines[2*i], num)
				}
			}
		})
	}
}

func TestSearchCLI_Limits(t *testing.T) {
	dir := resolvedTempDir(t)
	for i := 0; i < 51; i++ {
		newTicketPath(t, dir, "en", fmt.Sprintf("BulkNeedle item %02d", i))
	}

	so, se, code := runSearchCLI(t, dir, "en", "BulkNeedle")
	if code != 0 {
		t.Fatalf("default limit code=%d stderr=%q", code, se)
	}
	if lines := strings.Count(so, "\n"); lines != 100 {
		t.Errorf("default limit lines = %d, want 100 (50 two-line hits)", lines)
	}
	if !strings.Contains(so, "T-0050  ") || strings.Contains(so, "T-0051  ") {
		t.Errorf("default limit cut wrong tickets: tail %q", so[len(so)-200:])
	}
	if want := domain.SearchTruncated(domain.LangEN, 50, 51) + "\n"; se != want {
		t.Errorf("stderr = %q, want %q", se, want)
	}

	so, se, code = runSearchCLI(t, dir, "en", "BulkNeedle", "--limit", "2")
	if code != 0 || strings.Count(so, "\n") != 4 || strings.Contains(so, "T-0003") {
		t.Errorf("--limit 2: code=%d stdout lines=%d", code, strings.Count(so, "\n"))
	}
	if want := domain.SearchTruncated(domain.LangEN, 2, 51) + "\n"; se != want {
		t.Errorf("--limit 2 stderr = %q, want %q", se, want)
	}

	so, se, code = runSearchCLI(t, dir, "en", "BulkNeedle", "--limit", "0")
	if code != 0 || strings.Count(so, "\n") != 102 || se != "" {
		t.Errorf("--limit 0: code=%d lines=%d stderr=%q, want 0/102/empty", code, strings.Count(so, "\n"), se)
	}

	so, se, code = runSearchCLI(t, dir, "en", "BulkNeedle", "--limit", "51")
	if code != 0 || strings.Count(so, "\n") != 102 || se != "" {
		t.Errorf("--limit 51 (exact fit): code=%d lines=%d stderr=%q, want no truncation", code, strings.Count(so, "\n"), se)
	}
}

func TestSearchCLI_NoMatchesAndWarnings(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "PresentOnly")

	code, so, se := runCLI(t, []string{"search", "absentzz"}, map[string]string{"TICKETS_DIR": dir, "TICKET_LANG": "en", "USER": "tester"})
	if code != 0 || so != "No matches.\n" || se != "" {
		t.Errorf("no matches EN: code=%d stdout=%q stderr=%q", code, so, se)
	}
	so, se, code = runSearchCLI(t, dir, "en", "absentzz", "--json")
	if code != 0 || so != "[]\n" || se != "" {
		t.Errorf("no matches JSON: code=%d stdout=%q stderr=%q", code, so, se)
	}

	bad := filepath.Join(dir, "T-0002-open.md")
	if err := os.WriteFile(bad, []byte("# T-0099 · TD: wrong h1\n\n- Status: open\n"), 0o644); err != nil {
		t.Fatalf("write broken file: %v", err)
	}
	so, se, code = runSearchCLI(t, dir, "en", "PresentOnly")
	if code != 0 || !strings.Contains(so, "T-0001") {
		t.Errorf("broken sibling: code=%d stdout=%q, want good hit and exit 0", code, so)
	}
	if !strings.Contains(se, "ticket: ") || !strings.Contains(se, "T-0002-open.md") {
		t.Errorf("broken sibling stderr = %q, want ticket: warning naming T-0002-open.md", se)
	}
}

func TestSearchCLI_DuplicateMainArchiveWarns(t *testing.T) {
	dir := resolvedTempDir(t)
	p := newTicketPath(t, dir, "en", "DupNeedle ticket")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read main ticket: %v", err)
	}
	archDir := filepath.Join(dir, "archive")
	if err := os.MkdirAll(archDir, 0o755); err != nil {
		t.Fatalf("mkdir archive: %v", err)
	}
	archCopy := filepath.Join(archDir, filepath.Base(p))
	if err := os.WriteFile(archCopy, data, 0o644); err != nil {
		t.Fatalf("write archive copy: %v", err)
	}
	so, se, code := runSearchCLI(t, dir, "en", "DupNeedle")
	if code != 0 || strings.Count(so, "T-0001  ") != 2 {
		t.Errorf("duplicate hits: code=%d stdout=%q, want both copies listed", code, so)
	}
	wantPrefix := domain.WarnAmbiguousNumber(domain.LangEN, 1, "")
	if !strings.Contains(se, wantPrefix) {
		t.Errorf("stderr = %q, want ambiguity warning containing %q", se, wantPrefix)
	}
	if !strings.Contains(se, p) || !strings.Contains(se, archCopy) {
		t.Errorf("stderr = %q, want both paths %s and %s", se, p, archCopy)
	}
}
