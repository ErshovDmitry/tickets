package cli

import (
	"fmt"
	"testing"

	"ticket/internal/domain"
	"ticket/internal/index"
)

func checkMsg(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, want %q", name, got, want)
	}
}
func TestIndexMessages_RUEN(t *testing.T) {
	ru := indexMessagesFor(domain.LangRU)
	en := indexMessagesFor(domain.LangEN)
	checkMsg(t, "usage differs", fmt.Sprint(ru.usage == en.usage), "false")
	cases := []struct {
		name, ru, en, wantRU, wantEN string
		arg                          any
	}{
		{"pairs/usage", ru.usage, en.usage, "ticket: index: ожидается rebuild, status, dump или watch", "ticket: index: expected rebuild, status, dump, or watch", nil},
		{"pairs/watchSubscribe", ru.watchSubscribe, en.watchSubscribe, "ticket: watch: не удалось подписаться на события индекса: %v", "ticket: watch: cannot subscribe to index events: %v", nil},
		{"pairs/watchEvent", ru.watchEvent, en.watchEvent, "ticket: watch: обновлено: %q", "ticket: watch: updated: %q", nil},
		{"pairs/watchOverflow", ru.watchOverflow, en.watchOverflow, "ticket: watch: переполнение очереди; полное пересканирование", "ticket: watch: queue overflow; full rescan", nil},
		{"pairs/watchRescan", ru.watchRescan, en.watchRescan, "ticket: watch: периодическое пересканирование", "ticket: watch: periodic rescan", nil},
		{"pairs/watchWriteFailed", ru.watchWriteFailed, en.watchWriteFailed, "ticket: watch: не удалось обновить индекс: %v", "ticket: watch: cannot update index: %v", nil},
		{"pairs/watchUnavailable", ru.watchUnavailable, en.watchUnavailable, "ticket: watch: индекс недоступен; периодическое пересканирование продолжается", "ticket: watch: index unavailable; periodic rescan remains active", nil},
		{"render/watchSubscribe", ru.watchSubscribe, en.watchSubscribe, "ticket: watch: не удалось подписаться на события индекса: boom", "ticket: watch: cannot subscribe to index events: boom", "boom"},
		{"render/watchEvent", ru.watchEvent, en.watchEvent, "ticket: watch: обновлено: \"a\\nb\"", "ticket: watch: updated: \"a\\nb\"", "a\nb"},
		{"render/watchWriteFailed", ru.watchWriteFailed, en.watchWriteFailed, "ticket: watch: не удалось обновить индекс: boom", "ticket: watch: cannot update index: boom", "boom"},
		{"pairs/rebuilt", ru.rebuilt, en.rebuilt, "ticket: индекс пересобран: %d тикетов", "ticket: index rebuilt: %d tickets", nil},
		{"pairs/dump", ru.dumpUnavailable, en.dumpUnavailable, "ticket: индекс недоступен или повреждён; дамп пуст", "ticket: index is unavailable or corrupt; dump is empty", nil},
		{"pairs/write", ru.rebuildWriteFailed, en.rebuildWriteFailed, "ticket: не удалось записать индекс: %v", "ticket: could not write the index: %v", nil},
		{"pairs/state", ru.state, en.state, "ticket: состояние индекса: %s", "ticket: index state: %s", nil},
		{"pairs/tickets", ru.tickets, en.tickets, "ticket: тикетов: %d", "ticket: tickets: %d", nil},
		{"pairs/built", ru.built, en.built, "ticket: собран: %s", "ticket: built: %s", nil},
		{"pairs/format", ru.format, en.format, "ticket: формат: %d", "ticket: format: %d", nil},
		{"pairs/readOnly", ru.readOnly, en.readOnly, "ticket: только чтение: %t", "ticket: read-only: %t", nil},
		{"pairs/pending", ru.pending, en.pending, "ticket: ожидают изменения: %d", "ticket: pending changes: %d", nil},
		{"pairs/unreadable", ru.unreadable, en.unreadable, "ticket: нечитаемых источников: %d", "ticket: unreadable sources: %d", nil},
		{"pairs/hint", ru.hint, en.hint, "ticket: сверка идёт по метаданным; после восстановления из бэкапа или изменения прав выполните ticket index rebuild", "ticket: reconciliation uses metadata; after a backup restore or a permission change run ticket index rebuild", nil},
		{"render/rebuilt", ru.rebuilt, en.rebuilt, "ticket: индекс пересобран: 7 тикетов", "ticket: index rebuilt: 7 tickets", 7},
		{"render/write", ru.rebuildWriteFailed, en.rebuildWriteFailed, "ticket: не удалось записать индекс: boom", "ticket: could not write the index: boom", "boom"},
		{"render/state", ru.state, en.state, "ticket: состояние индекса: ok", "ticket: index state: ok", "ok"},
		{"render/tickets", ru.tickets, en.tickets, "ticket: тикетов: 3", "ticket: tickets: 3", 3},
		{"render/built", ru.built, en.built, "ticket: собран: 2026-01-02", "ticket: built: 2026-01-02", "2026-01-02"},
		{"render/format", ru.format, en.format, "ticket: формат: 1", "ticket: format: 1", 1},
		{"render/readOnly", ru.readOnly, en.readOnly, "ticket: только чтение: true", "ticket: read-only: true", true},
		{"render/pending", ru.pending, en.pending, "ticket: ожидают изменения: 2", "ticket: pending changes: 2", 2},
		{"render/unreadable", ru.unreadable, en.unreadable, "ticket: нечитаемых источников: 4", "ticket: unreadable sources: 4", 4},
	}
	for _, c := range cases {
		gotRU, gotEN := c.ru, c.en
		if c.arg != nil {
			gotRU, gotEN = fmt.Sprintf(c.ru, c.arg), fmt.Sprintf(c.en, c.arg)
		}
		checkMsg(t, c.name+" RU", gotRU, c.wantRU)
		checkMsg(t, c.name+" EN", gotEN, c.wantEN)
	}
	checkMsg(t, "unknown lang fallback", fmt.Sprintf("%+v", indexMessagesFor(domain.Lang("zz"))), fmt.Sprintf("%+v", en))
	checkMsg(t, "zz unavailable", indexStateText(domain.Lang("zz"), index.StateUnavailable), "unavailable")
}

func TestIndexMessages_States(t *testing.T) {
	cases := []struct {
		lang  domain.Lang
		state index.State
		want  string
	}{
		{domain.LangRU, index.StateOK, "ok"},
		{domain.LangRU, index.StateUnavailable, "недоступен"},
		{domain.LangRU, index.StateCorrupt, "повреждён"},
		{domain.LangEN, index.StateOK, "ok"},
		{domain.LangEN, index.StateUnavailable, "unavailable"},
		{domain.LangEN, index.StateCorrupt, "corrupt"},
		{domain.LangRU, index.State("bogus"), "unknown"},
		{domain.LangEN, index.State(""), "unknown"},
	}
	for _, c := range cases {
		checkMsg(t, fmt.Sprintf("state %s %q", c.lang, c.state), indexStateText(c.lang, c.state), c.want)
	}
}
func TestIndexMessages_NoCyrillicEN(t *testing.T) {
	en := indexMessagesFor(domain.LangEN)
	fields := []string{en.usage, en.rebuilt, en.dumpUnavailable, en.rebuildWriteFailed, en.state, en.tickets, en.built, en.format, en.readOnly, en.pending, en.unreadable, en.hint, en.stateOK, en.stateUnavailable, en.stateCorrupt, en.watchSubscribe, en.watchEvent, en.watchOverflow, en.watchRescan, en.watchWriteFailed, en.watchUnavailable}
	fields = append(fields, indexStateText(domain.LangEN, index.StateOK), indexStateText(domain.LangEN, index.StateUnavailable), indexStateText(domain.LangEN, index.StateCorrupt))
	for _, f := range fields {
		checkMsg(t, "EN no Cyrillic in "+f, fmt.Sprint(hasCyrillic(f)), "false")
	}
}

func TestIndexMessages_WatchFields(t *testing.T) {
	for _, lang := range []domain.Lang{domain.LangEN, domain.LangRU} {
		m := indexMessagesFor(lang)
		fields := []string{m.watchSubscribe, m.watchEvent, m.watchOverflow, m.watchRescan, m.watchWriteFailed, m.watchUnavailable}
		for i, f := range fields {
			if f == "" {
				t.Errorf("%s watch field %d is empty", lang, i)
			}
		}
	}
}
