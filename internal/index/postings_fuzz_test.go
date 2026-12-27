package index

import (
	"reflect"
	"strings"
	"testing"
	"unicode"
)

func FuzzTokenize(f *testing.F) {
	for _, s := range []string{"", "Тикет-Тикеты_42", "Hello, WORLD!", "## Summary (Кратко)\r\nline\r\n", "привет мир", "a_b 1Ё2"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		orig := text
		first := tokenize(text)
		if text != orig {
			t.Fatal("input modified")
		}
		if second := tokenize(text); !reflect.DeepEqual(first, second) {
			t.Fatalf("unstable tokenize: %v vs %v", first, second)
		}
		for _, tok := range first {
			if tok == "" || tok != strings.ToLower(tok) {
				t.Fatalf("bad token %q", tok)
			}
			for _, r := range tok {
				if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
					t.Fatalf("token %q contains %q", tok, r)
				}
			}
		}
	})
}
