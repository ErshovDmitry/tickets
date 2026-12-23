package store

// Unit coverage of the two T-0010 helpers: the shared predicate's edges and the
// exact rendering of the rejection preview. Separate from journal_ctl_test.go so
// the real-store integration tests there still compile against the pre-T-0010
// API and can serve as the red-before-fix regression proof.

import (
	"strings"
	"testing"
)

// TestJournalUnsafeBoundaries pins the exact edges of the shared predicate:
// DEL 0x7F and the C1 block 0x80–0x9F are refused, the neighbours either side
// (space 0x20, '~' 0x7E, NBSP 0xA0) and TAB are not, and an invalid UTF-8 byte
// is refused even though it decodes to a printable U+FFFD rune.
func TestJournalUnsafeBoundaries(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"empty", "", false},
		{"space 0x20", " ", false},
		{"tab 0x09", "\t", false},
		{"printable", "a b~", false},
		{"tilde 0x7E", "~", false},
		{"DEL 0x7F", "\x7f", true},
		{"C1 first 0x80", "\u0080", true},
		{"C1 last 0x9F", "\u009f", true},
		{"CSI 0x9B", "\u009b", true},
		{"NBSP 0xA0", "\u00a0", false},
		{"ESC 0x1B", "\x1b", true},
		{"LF", "\n", true},
		{"emoji", "🚀", false},
		{"cyrillic", "тест", false},
		{"raw 0x9B byte", "\x9b", true},
		{"invalid 0xFF byte", "\xff", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := JournalUnsafe(tc.in); got != tc.want {
				t.Fatalf("JournalUnsafe(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

// TestPreviewEscapes pins the exact rendering of the rejection preview: every
// control character becomes a visible \xNN (CR/LF keep their short forms), a
// plain ASCII space and multi-byte runes pass through, and the value is cut at
// 64 bytes with a trailing "...".
func TestPreviewEscapes(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "a b", "a b"},
		{"LF", "a\nb", `a\nb`},
		{"CR", "a\rb", `a\rb`},
		{"ESC", "a\x1bb", `a\x1bb`},
		{"NUL", "a\x00b", `a\x00b`},
		{"DEL", "a\x7fb", `a\x7fb`},
		{"C1 first", "\u0080", `\x80`},
		{"C1 last", "\u009f", `\x9f`},
		{"NBSP stays", "\u00a0", "\u00a0"},
		{"emoji stays", "ok 🚀", "ok 🚀"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := preview(tc.in); got != tc.want {
				t.Fatalf("preview(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}

	truncated := preview(strings.Repeat("x", 70))
	if want := strings.Repeat("x", 64) + "..."; truncated != want {
		t.Fatalf("preview(70 x) = %q, want 64 bytes plus ...", truncated)
	}
}
