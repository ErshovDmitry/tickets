package cli

import (
	"bytes"
	"io"
	"path/filepath"
	"testing"

	"ticket/internal/domain"
	"ticket/internal/store"
)

// TestNewRejectsCTLInTitle pins T-0075 and its T-0021 widening: a title
// carrying a C0 control character (0x00–0x1F except TAB), DEL (0x7F), a C1
// control (0x80–0x9F, including a raw invalid-UTF-8 0x9B byte) or invalid
// UTF-8 is rejected with rc=1 and the localized errTitleCTL message before
// any store access — no ticket file is created. TAB and multi-byte UTF-8
// (emoji) titles are allowed (rc=0).
func TestNewRejectsCTLInTitle(t *testing.T) {
	cases := []struct {
		name  string
		title string
		want  int
	}{
		{"BEL", "test\x07title", 1},
		{"NUL", "test\x00title", 1},
		{"ESC", "test\x1Btitle", 1},
		{"DEL", "test\x7Ftitle", 1},
		{"C1_raw_0x9B", "t\x9bx", 1},
		{"C1_NEL_U+0085", "t\u0085x", 1},
		{"C1_CSI_U+009B", "t\u009bx", 1},
		{"LF", "test\ntitle", 1},
		{"TAB_allowed", "test\ttitle", 0},
		{"emoji_allowed", "test 🚀 title", 0},
	}

	for _, lang := range []domain.Lang{domain.LangEN, domain.LangRU} {
		t.Run(string(lang), func(t *testing.T) {
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					tmpDir := t.TempDir()
					st, err := store.New(tmpDir)
					if err != nil {
						t.Fatal(err)
					}
					var stderrBuf bytes.Buffer
					rc := cmdNew(st, []string{tc.title, "-t", "BUG", "-p", "low"}, "test", "prj", lang, io.Discard, &stderrBuf)
					if rc != tc.want {
						t.Fatalf("cmdNew(%q) = %d, want %d; stderr: %q", tc.title, rc, tc.want, stderrBuf.String())
					}
					if tc.want == 0 {
						return
					}
					wantStderr := domain.ErrTitleCTL(lang) + "\n"
					if stderrBuf.String() != wantStderr {
						t.Fatalf("stderr = %q, want %q", stderrBuf.String(), wantStderr)
					}
					if created, _ := filepath.Glob(filepath.Join(tmpDir, "T-*.md")); len(created) != 0 {
						t.Fatalf("ticket file created despite CTL title: %v", created)
					}
				})
			}
		})
	}
}
