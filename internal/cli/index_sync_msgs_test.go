package cli

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"ticket/internal/domain"
	"ticket/internal/index"
)

func TestIndexSyncMessages_RUEN(t *testing.T) {
	const ruFallback = "ticket: индекс недоступен или повреждён; выполняю прямой скан"
	const ruWrite = "ticket: не удалось записать индекс; выполняю прямой скан: %v"
	const enFallback = "ticket: index is unavailable or corrupt; falling back to a direct scan"
	const enWrite = "ticket: could not write the index; falling back to a direct scan: %v"
	cases := []struct {
		name         string
		lang         domain.Lang
		wantFallback string
		wantWrite    string
	}{
		{"RU", domain.LangRU, ruFallback, ruWrite},
		{"EN", domain.LangEN, enFallback, enWrite},
		{"unknown", domain.Lang("de"), enFallback, enWrite},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := indexSyncMessagesFor(tc.lang)
			if got.fallback != tc.wantFallback {
				t.Errorf("fallback\nwant %q\n got %q", tc.wantFallback, got.fallback)
			}
			if got.writeFailed != tc.wantWrite {
				t.Errorf("writeFailed\nwant %q\n got %q", tc.wantWrite, got.writeFailed)
			}
			if warnIndexFallback(tc.lang) != tc.wantFallback {
				t.Errorf("warnIndexFallback\nwant %q\n got %q", tc.wantFallback, warnIndexFallback(tc.lang))
			}
			if strings.Count(tc.wantWrite, "%v") != 1 {
				t.Errorf("write failure must carry exactly one %%v, got %q", tc.wantWrite)
			}
			err := errors.New("disk full")
			want := strings.Replace(tc.wantWrite, "%v", err.Error(), 1)
			if got := warnIndexWriteFailed(tc.lang, err); got != want {
				t.Errorf("warnIndexWriteFailed\nwant %q\n got %q", want, got)
			}
		})
	}
}

func TestIndexSyncMessages_NoCyrillicEN(t *testing.T) {
	langs := []domain.Lang{domain.LangEN, domain.Lang("de")}
	err := errors.New("boom")
	for _, lang := range langs {
		if s := warnIndexFallback(lang); hasCyrillic(s) {
			t.Errorf("EN fallback must not contain Cyrillic: %q", s)
		}
		if s := warnIndexWriteFailed(lang, err); hasCyrillic(s) {
			t.Errorf("EN write failure must not contain Cyrillic: %q", s)
		}
	}
	if !strings.Contains(warnIndexWriteFailed(domain.LangRU, err), err.Error()) {
		t.Error("RU write failure must contain the error text")
	}
}

func TestIndexSyncMessages_ScaleWarning(t *testing.T) {
	const enFmt = "ticket: warning: index contains %d tickets (over %d); a future DB backend may be preferable"
	const ruFmt = "ticket: внимание: индекс содержит %d тикетов (больше %d); в будущем предпочтительнее backend на БД"
	cases := []struct {
		name string
		lang domain.Lang
		want string
		cyr  bool
	}{
		{"EN", domain.LangEN, enFmt, false},
		{"unknown", domain.Lang("de"), enFmt, false},
		{"RU", domain.LangRU, ruFmt, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := indexSyncMessagesFor(tc.lang).scaleWarning; got != tc.want {
				t.Errorf("scaleWarning\nwant %q\n got %q", tc.want, got)
			}
			want := fmt.Sprintf(tc.want, 10001, 10000)
			got := warnScale(tc.lang, 10001, 10000)
			if got != want {
				t.Errorf("warnScale\nwant %q\n got %q", want, got)
			}
			if hasCyrillic(got) != tc.cyr {
				t.Errorf("warnScale Cyrillic = %v, want %v: %q", hasCyrillic(got), tc.cyr, got)
			}
		})
	}
}

func TestScale_SyncWarningOnceAndReadOnlySilent(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Scale ticket")
	snap := func(n int) *index.Snapshot { return &index.Snapshot{Records: make([]index.Record, n)} }
	warn := warnScale(domain.LangEN, 10001, index.ScaleWarnThreshold) + "\n"
	cases := []struct {
		name string
		res  index.SyncResult
		want string
	}{
		{"over threshold", index.SyncResult{Snapshot: snap(10001)}, warn},
		{"at threshold", index.SyncResult{Snapshot: snap(10000)}, ""},
		{"read-only", index.SyncResult{Snapshot: snap(10001), ReadOnly: true}, ""},
		{"no snapshot", index.SyncResult{}, ""},
	}
	prev := syncIndex
	t.Cleanup(func() { syncIndex = prev })
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			syncIndex = func(string, bool) index.SyncResult { return tc.res }
			_, se, code := runDeleteCLI(t, dir, "en", "list")
			if code != 0 || se != tc.want {
				t.Fatalf("list = %d stderr=%q, want %q", code, se, tc.want)
			}
		})
	}
}
