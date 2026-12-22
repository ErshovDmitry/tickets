package cli

import (
	"bytes"
	"strings"
	"testing"

	"ticket/internal/domain"
)

type stubLockRaced struct{ raced bool }

func (s stubLockRaced) LockRaced() bool { return s.raced }

func TestWarnLockRaced(t *testing.T) {
	cases := []struct {
		name  string
		code  int
		raced bool
		lang  domain.Lang
	}{
		{"error exit with raced lock stays silent", exitError, true, domain.LangEN},
		{"ambiguous exit with raced lock stays silent", exitAmbiguous, true, domain.LangRU},
		{"exitOK with intact lock EN stays silent", exitOK, false, domain.LangEN},
		{"exitOK with intact lock RU stays silent", exitOK, false, domain.LangRU},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			warnLockRaced(stubLockRaced{tc.raced}, tc.code, tc.lang, &stderr)
			if stderr.Len() != 0 {
				t.Fatalf("code=%d raced=%v: stderr=%q, want empty", tc.code, tc.raced, stderr.String())
			}
		})
	}
	en, ru := domain.WarnLockRaced(domain.LangEN), domain.WarnLockRaced(domain.LangRU)
	if en == ru {
		t.Fatalf("EN and RU warning texts are identical: %q", en)
	}
	for _, lang := range []domain.Lang{domain.LangEN, domain.LangRU} {
		t.Run("prints exact single warning line for "+string(lang), func(t *testing.T) {
			var stderr bytes.Buffer
			warnLockRaced(stubLockRaced{true}, exitOK, lang, &stderr)
			want := domain.WarnLockRaced(lang) + "\n"
			if stderr.String() != want || strings.Count(stderr.String(), "\n") != 1 || !strings.HasSuffix(stderr.String(), "\n") {
				t.Fatalf("stderr = %q, want exact single newline-terminated line %q", stderr.String(), want)
			}
		})
	}
}
