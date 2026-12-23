package cli_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ticket/internal/domain"
)

func snapshotTicketDir(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	snap := make(map[string][]byte, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			snap[e.Name()] = []byte("<dir>")
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("ReadFile %s: %v", e.Name(), err)
		}
		snap[e.Name()] = b
	}
	return snap
}

func TestEditCTLAndNonUTF8Refused(t *testing.T) {
	wantEditField := domain.ErrEditFieldNewline(domain.LangRU)
	cases := []struct {
		name    string
		args    []string
		wantMsg string
	}{
		{"project ESC", []string{"edit", "1", "--project", "p\x1b[5;1mBLINK\x1b[0m"}, wantEditField},
		{"project C1 NEL", []string{"edit", "1", "--project", "p\u0085x"}, wantEditField},
		{"project invalid UTF-8", []string{"edit", "1", "--project", "p\x9bx"}, wantEditField},
		{"title C1 NEL", []string{"edit", "1", "--title", "t\u0085x"}, domain.ErrTitleCTL(domain.LangRU)},
		{"title invalid UTF-8", []string{"edit", "1", "--title", "t\x9bx"}, domain.ErrTitleCTL(domain.LangRU)},
		{"title ESC still CTL", []string{"edit", "1", "--title", "t\x1b[5mx"}, domain.ErrTitleCTL(domain.LangRU)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			createTestTicket(t, dir)
			before := snapshotTicketDir(t, dir)
			stdout, stderr, code := editRun(t, dir, tc.args...)
			if code != 1 {
				t.Fatalf("Run(%q) = %d, want 1; stderr: %q", tc.args, code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if strings.TrimSpace(stderr) != tc.wantMsg {
				t.Errorf("stderr = %q, want %q", stderr, tc.wantMsg)
			}
			if after := snapshotTicketDir(t, dir); !reflect.DeepEqual(after, before) {
				t.Errorf("directory changed on refused edit:\nbefore: %q\nafter: %q", before, after)
			}
		})
	}
}

func TestEditFieldNewlineENCTL(t *testing.T) {
	dir := t.TempDir()
	if _, stderr, code := runEN(t, dir, "new", "seed ticket"); code != 0 {
		t.Fatalf("seed new = %d; stderr: %q", code, stderr)
	}
	before := snapshotTicketDir(t, dir)
	_, stderr, code := runEN(t, dir, "edit", "1", "--project", "p\x1b[5mx")
	if code != 1 {
		t.Fatalf("EN project ESC edit = %d, want 1; stderr: %q", code, stderr)
	}
	if strings.TrimSpace(stderr) != domain.ErrEditFieldNewline(domain.LangEN) {
		t.Errorf("stderr = %q, want %q", stderr, domain.ErrEditFieldNewline(domain.LangEN))
	}
	if after := snapshotTicketDir(t, dir); !reflect.DeepEqual(after, before) {
		t.Errorf("directory changed on refused EN edit")
	}
}

func TestEditUnsafeOldValueRefusedInJournalComment(t *testing.T) {
	dir := t.TempDir()
	createTestTicket(t, dir)
	path := filepath.Join(dir, "T-0001-open.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	patched := strings.Replace(string(raw), "- Project (Проект): ", "- Project (Проект): evil\x1b[5m", 1)
	if patched == string(raw) {
		t.Fatal("project meta row not found to patch")
	}
	if err := os.WriteFile(path, []byte(patched), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	before := snapshotTicketDir(t, dir)
	stdout, stderr, code := editRun(t, dir, "edit", "1", "--project", "cleanproj")
	if code != 1 {
		t.Fatalf("edit with unsafe old project in file = %d, want 1; stderr: %q", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if strings.TrimSpace(stderr) != domain.ErrEditFieldNewline(domain.LangRU) {
		t.Errorf("stderr = %q, want localized ErrEditFieldNewline %q", stderr, domain.ErrEditFieldNewline(domain.LangRU))
	}
	if after := snapshotTicketDir(t, dir); !reflect.DeepEqual(after, before) {
		t.Errorf("directory changed on refused comment edit")
	}
}

func TestEditTabAndEmojiAllowed(t *testing.T) {
	cases := []struct {
		name      string
		flag      string
		value     string
		wantInCfg string
	}{
		{"title TAB", "--title", "a\tb", "# T-0001 · BUG: a\tb"},
		{"title emoji", "--title", "x 😀", "# T-0001 · BUG: x 😀"},
		{"project TAB", "--project", "a\tb", "- Project (Проект): a\tb"},
		{"project emoji", "--project", "p 😀", "- Project (Проект): p 😀"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			createTestTicket(t, dir)
			stdout, stderr, code := editRun(t, dir, "edit", "1", tc.flag, tc.value)
			if code != 0 {
				t.Fatalf("Run = %d, want 0; stderr: %q", code, stderr)
			}
			if stdout != "" || stderr != "" {
				t.Errorf("streams = %q/%q, want empty", stdout, stderr)
			}
			body := readTicket(t, dir)
			if !strings.Contains(body, tc.wantInCfg) {
				t.Errorf("body missing %q:\n%s", tc.wantInCfg, body)
			}
			if !strings.Contains(body, tc.value) {
				t.Errorf("journal/body missing value %q:\n%s", tc.value, body)
			}
		})
	}
}
