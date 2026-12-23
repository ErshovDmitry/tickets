package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ticket/internal/domain"
)

const sanitizeBody = "# T-0001 · BUG: title \x1b[31m\n\n" +
	"- Status (Статус): open\n- Priority (Приоритет): normal\n" +
	"- Created (Создан): 2026-12-24 10:00 · by (кем): tester\n- Project (Проект): tickets\n\n" +
	"## Summary (Кратко)\nsummary \x1b]52;c;QQ==\x07\n\n" +
	"## Details (Подробности)\ndetails \x7f\u009b\u202e\ttab\n\n" +
	"## Journal (Журнал)\n- 2026-12-24 10:00 — ticket created (tester).\n"

type sanitizeRecorder struct {
	calls, n int
	last     []byte
	err      error
}

func (w *sanitizeRecorder) Write(p []byte) (int, error) {
	w.calls++
	w.last = append([]byte(nil), p...)
	if w.err != nil {
		return 0, w.err
	}
	if w.n > 0 {
		return w.n, nil
	}
	return len(p), nil
}

func sanitizeDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "tickets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "T-0001-open.md"), []byte(sanitizeBody), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runSanitizeCLI(t *testing.T, dir string, args ...string) (string, string, int) {
	t.Helper()
	var so, se bytes.Buffer
	env := map[string]string{"TICKETS_DIR": dir, "TICKET_LANG": "en", "USER": "tester"}
	code := Run(args, env, &so, &se)
	return so.String(), se.String(), code
}

func rawControlRune(r rune) bool {
	switch {
	case r < 0x20, r == 0x7f:
		return true
	case r >= 0x80 && r <= 0x9f,
		r >= 0x200b && r <= 0x200f,
		r >= 0x202a && r <= 0x202e,
		r >= 0x2060 && r <= 0x2064,
		r >= 0x2066 && r <= 0x2069,
		r == 0xfeff:
		return true
	}
	return false
}

func assertNoRawControl(t *testing.T, s string) {
	t.Helper()
	for _, r := range s {
		if r == '\n' || r == '	' || !rawControlRune(r) {
			continue
		}
		t.Errorf("raw rune U+%04X reached the output: %q", r, s)
	}
}

func TestSanitizeWriterContract(t *testing.T) {
	p := []byte("a\x1b[31mb")
	orig := string(p)
	rec := &sanitizeRecorder{}
	n, err := newSanitizeWriter(rec).Write(p)
	if n != len(p) || err != nil {
		t.Fatalf("Write = (%d, %v), want (%d, nil)", n, err, len(p))
	}
	if rec.calls != 1 || string(rec.last) != `a\x1b[31mb` || string(p) != orig {
		t.Errorf("calls = %d, payload = %q, input = %q", rec.calls, rec.last, p)
	}
	for _, want := range []int{2, 1000} {
		got, err := newSanitizeWriter(&sanitizeRecorder{n: want}).Write(p)
		if got != 0 || !errors.Is(err, io.ErrShortWrite) {
			t.Errorf("underlying n=%d: Write = (%d, %v), want (0, io.ErrShortWrite)", want, got, err)
		}
	}
	boom := errors.New("boom")
	if n, err := newSanitizeWriter(&sanitizeRecorder{err: boom}).Write(p); n != 0 || !errors.Is(err, boom) {
		t.Errorf("failed write = (%d, %v), want (0, %v)", n, err, boom)
	}
	raw := &bytes.Buffer{}
	payload := []byte("{\"a\":\"\x1b\x7f\u009b\u202e\"}\n")
	if _, err := withoutSanitize(newSanitizeWriter(raw)).Write(payload); err != nil || !bytes.Equal(raw.Bytes(), payload) {
		t.Errorf("withoutSanitize wrote %q (err %v), want %q", raw.Bytes(), err, payload)
	}
	if withoutSanitize(io.Writer(raw)) != io.Writer(raw) {
		t.Errorf("withoutSanitize must return an unwrapped writer unchanged")
	}
}

func TestShowJSONIdenticalThroughWrapper(t *testing.T) {
	tk := domain.Ticket{Number: 1, Status: "open", Type: "BUG", Priority: "normal", Title: "t \x1b[31m", Details: "d \x7f\u009b\u202e"}
	var direct, wrapped bytes.Buffer
	directCode := runShowJSON(&direct, io.Discard, domain.LangEN, tk, nil, nil)
	wrappedCode := runShowJSON(newSanitizeWriter(&wrapped), io.Discard, domain.LangEN, tk, nil, nil)
	if directCode != 0 || wrappedCode != 0 {
		t.Fatalf("runShowJSON = %d (direct), %d (wrapped), want 0", directCode, wrappedCode)
	}
	if !bytes.Equal(direct.Bytes(), wrapped.Bytes()) {
		t.Errorf("show --json changed by the wrapper:\n direct %q\nwrapped %q", direct.Bytes(), wrapped.Bytes())
	}
}

func TestRunTextModesEscapeControl(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		stream string
		want   []string
	}{
		{"show plain", []string{"show", "1"}, "out", []string{`\x1b[31m`, `\x1b]52;c;QQ==\x07`, `\x7f`, `\u009b`, `\u202e`, "\ttab"}},
		{"show --section", []string{"show", "1", "--section", "details"}, "out", []string{`details \x7f\u009b\u202e`, "\ttab"}},
		{"list", []string{"list"}, "out", []string{`title \x1b[31m`}},
		{"stderr warning", []string{"show", "1", "extra\x1b[31m"}, "err", []string{`extra\x1b[31m`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			so, se, code := runSanitizeCLI(t, sanitizeDir(t), tc.args...)
			if code != 0 {
				t.Fatalf("code = %d, want 0", code)
			}
			got := so
			if tc.stream == "err" {
				got = se
			}
			assertNoRawControl(t, got)
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("output %q is missing %q", got, want)
				}
			}
		})
	}
}

func TestRunJSONUnchanged(t *testing.T) {
	dir := sanitizeDir(t)
	so, _, code := runSanitizeCLI(t, dir, "show", "1", "--json")
	var doc map[string]any
	if code != 0 || json.Unmarshal([]byte(so), &doc) != nil {
		t.Fatalf("show --json: code=%d stdout=%q", code, so)
	}
	if !strings.Contains(so, `\u001b`) || strings.Contains(so, `\x1b`) || strings.Contains(so, `\u202e`) {
		t.Errorf("JSON escapes changed: %q", so)
	}
	for _, raw := range []string{"\x7f", "\u009b", "\u202e"} {
		if !strings.Contains(so, raw) {
			t.Errorf("raw rune %q must survive in JSON: %q", raw, so)
		}
	}
	if title, _ := doc["title"].(string); !strings.Contains(title, "\x1b[31m") {
		t.Errorf("decoded title = %q, want the original ESC sequence", title)
	}
	lo, _, code := runSanitizeCLI(t, dir, "list", "--json")
	if code != 0 || !strings.Contains(lo, `\u001b`) || strings.Contains(lo, `\x1b`) {
		t.Errorf("list --json: code=%d stdout=%q", code, lo)
	}
	so, _, code = runSanitizeCLI(t, dir, "search", "details", "--json")
	var hits []map[string]any
	if code != 0 || json.Unmarshal([]byte(so), &hits) != nil || len(hits) == 0 {
		t.Fatalf("search --json: code=%d hits=%d stdout=%q", code, len(hits), so)
	}
	if !strings.Contains(so, `\u001b`) {
		t.Errorf("search --json lost the json ESC escape: %q", so)
	}
	for _, esc := range []string{`\x1b`, `\x7f`, `\u007f`, `\u009b`, `\u202e`} {
		if strings.Contains(so, esc) {
			t.Errorf("search --json carries sanitizer escape %q: %q", esc, so)
		}
	}
	for _, raw := range []string{"\x7f", "\u009b", "\u202e"} {
		if !strings.Contains(so, raw) {
			t.Errorf("raw rune %q must survive in search --json: %q", raw, so)
		}
	}
}

func TestRunHelpUnchanged(t *testing.T) {
	so, _, code := runSanitizeCLI(t, sanitizeDir(t), "help")
	assertNoRawControl(t, so)
	if code != 0 || !strings.Contains(so, usageTextEN) {
		t.Fatalf("help: code=%d, stdout does not carry the embedded EN template verbatim", code)
	}
}
