package domain

import "testing"

func TestEscapeControl(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"empty", "", ""},
		{"plain ascii", "hello", "hello"},
		{"cyrillic and emoji", "тикет 🚀", "тикет 🚀"},
		{"lf and tab kept", "a\nb\tc", "a\nb\tc"},
		{"esc", "\x1b[31m", `\x1b[31m`},
		{"osc52", "\x1b]52;c;QQ==\x07", `\x1b]52;c;QQ==\x07`},
		{"nul", "a\x00b", `a\x00b`},
		{"cr", "a\rb", `a\x0db`},
		{"del", "a\x7fb", `a\x7fb`},
		{"c1", "a\u009bb", `a\u009bb`},
		{"rlo", "a\u202eb", `a\u202eb`},
		{"zwsp", "a\u200bb", `a\u200bb`},
		{"word joiner", "a\u2060b", `a\u2060b`},
		{"isolate", "a\u2066b", `a\u2066b`},
		{"bom", "a\ufeffb", `a\ufeffb`},
		{"range boundaries", "a\x1f\u0080\u009f\u200f\u202a\u2064\u2069b", `a\x1f\u0080\u009f\u200f\u202a\u2064\u2069b`},
		{"invalid byte", "a\xffb", `a\xffb`},
		{"truncated rune", "a\xe2\x80", `a\xe2\x80`},
		{"valid replacement rune kept", "a\ufffdb", "a\ufffdb"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := EscapeControl(tc.in); got != tc.want {
				t.Errorf("EscapeControl(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
