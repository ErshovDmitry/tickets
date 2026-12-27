package cli

import (
	"errors"
	"strings"
	"testing"

	"ticket/internal/domain"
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
