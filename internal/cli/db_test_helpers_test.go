package cli

import (
	"strings"
	"testing"
)

func enEnv() map[string]string { return map[string]string{"TICKET_LANG": "en"} }

func assertNoLeak(t *testing.T, out string, secrets ...string) {
	t.Helper()
	for _, s := range secrets {
		if s != "" && strings.Contains(out, s) {
			t.Fatalf("secret leaked: %q in %q", s, out)
		}
	}
}
