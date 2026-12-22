package domain

import "testing"

func TestWarnLockRaced(t *testing.T) {
	const wantEN = "ticket: warning: the lock file was replaced while held — the change was applied; verify the result"
	const wantRU = "ticket: предупреждение: файл блокировки был подменён во время удержания — изменение применено; проверьте результат"
	for _, tc := range []struct {
		lang Lang
		want string
	}{{LangEN, wantEN}, {LangRU, wantRU}, {Lang("unknown"), wantEN}} {
		if got := WarnLockRaced(tc.lang); got != tc.want {
			t.Errorf("WarnLockRaced(%q) = %q, want %q", tc.lang, got, tc.want)
		}
	}
	dj := validDict(t)
	dj.WarnLockRaced = "replaced: %s"
	_, err := validateDictJSON(dj)
	if err == nil || err.Error() != "warnLockRaced: expected 0 %s, got 1" {
		t.Fatalf("validateDictJSON error = %v, want warnLockRaced placeholder count error", err)
	}
}
