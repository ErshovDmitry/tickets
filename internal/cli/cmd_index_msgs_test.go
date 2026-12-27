package cli

import (
	"fmt"
	"testing"

	"ticket/internal/domain"
	"ticket/internal/index"
)

func TestIndexMessages_RUEN(t *testing.T) {
	ru := indexMessagesFor(domain.LangRU)
	en := indexMessagesFor(domain.LangEN)
	if ru.usage == en.usage {
		t.Fatalf("RU and EN usage must differ: %q", ru.usage)
	}
	pairs := []struct{ name, ru, en, wantRU, wantEN string }{
		{"usage", ru.usage, en.usage, "ticket: index: ожидается rebuild, status или dump", "ticket: index: expected rebuild, status, or dump"}, {"rebuilt", ru.rebuilt, en.rebuilt, "ticket: индекс пересобран: %d тикетов", "ticket: index rebuilt: %d tickets"},
		{"dump", ru.dumpUnavailable, en.dumpUnavailable, "ticket: индекс недоступен или повреждён; дамп пуст", "ticket: index is unavailable or corrupt; dump is empty"}, {"write", ru.rebuildWriteFailed, en.rebuildWriteFailed, "ticket: не удалось записать индекс: %v", "ticket: could not write the index: %v"},
		{"state", ru.state, en.state, "ticket: состояние индекса: %s", "ticket: index state: %s"}, {"tickets", ru.tickets, en.tickets, "ticket: тикетов: %d", "ticket: tickets: %d"},
		{"built", ru.built, en.built, "ticket: собран: %s", "ticket: built: %s"}, {"format", ru.format, en.format, "ticket: формат: %d", "ticket: format: %d"},
		{"readOnly", ru.readOnly, en.readOnly, "ticket: только чтение: %t", "ticket: read-only: %t"}, {"pending", ru.pending, en.pending, "ticket: ожидают изменения: %d", "ticket: pending changes: %d"},
		{"unreadable", ru.unreadable, en.unreadable, "ticket: нечитаемых источников: %d", "ticket: unreadable sources: %d"}, {"hint", ru.hint, en.hint, "ticket: сверка идёт по метаданным; после восстановления из бэкапа или изменения прав выполните ticket index rebuild", "ticket: reconciliation uses metadata; after a backup restore or a permission change run ticket index rebuild"},
	}
	for _, p := range pairs {
		if p.ru != p.wantRU {
			t.Errorf("%s: RU = %q, want %q", p.name, p.ru, p.wantRU)
		}
		if p.en != p.wantEN {
			t.Errorf("%s: EN = %q, want %q", p.name, p.en, p.wantEN)
		}
	}
	formats := []struct {
		ru, en       string
		arg          any
		ruOut, enOut string
	}{
		{ru.rebuilt, en.rebuilt, 7, "ticket: индекс пересобран: 7 тикетов", "ticket: index rebuilt: 7 tickets"}, {ru.rebuildWriteFailed, en.rebuildWriteFailed, "boom", "ticket: не удалось записать индекс: boom", "ticket: could not write the index: boom"}, {ru.state, en.state, "ok", "ticket: состояние индекса: ok", "ticket: index state: ok"},
		{ru.tickets, en.tickets, 3, "ticket: тикетов: 3", "ticket: tickets: 3"}, {ru.built, en.built, "2026-01-02", "ticket: собран: 2026-01-02", "ticket: built: 2026-01-02"}, {ru.format, en.format, 1, "ticket: формат: 1", "ticket: format: 1"},
		{ru.readOnly, en.readOnly, true, "ticket: только чтение: true", "ticket: read-only: true"}, {ru.pending, en.pending, 2, "ticket: ожидают изменения: 2", "ticket: pending changes: 2"}, {ru.unreadable, en.unreadable, 4, "ticket: нечитаемых источников: 4", "ticket: unreadable sources: 4"},
	}
	for _, f := range formats {
		if got := fmt.Sprintf(f.ru, f.arg); got != f.ruOut {
			t.Errorf("RU render = %q, want %q", got, f.ruOut)
		}
		if got := fmt.Sprintf(f.en, f.arg); got != f.enOut {
			t.Errorf("EN render = %q, want %q", got, f.enOut)
		}
	}
}

func TestIndexMessages_States(t *testing.T) {
	cases := []struct {
		lang  domain.Lang
		state index.State
		want  string
	}{
		{domain.LangRU, index.StateOK, "ok"}, {domain.LangRU, index.StateUnavailable, "недоступен"},
		{domain.LangRU, index.StateCorrupt, "повреждён"}, {domain.LangEN, index.StateOK, "ok"},
		{domain.LangEN, index.StateUnavailable, "unavailable"}, {domain.LangEN, index.StateCorrupt, "corrupt"},
		{domain.LangRU, index.State("bogus"), "unknown"}, {domain.LangEN, index.State(""), "unknown"},
	}
	for _, c := range cases {
		if got := indexStateText(c.lang, c.state); got != c.want {
			t.Errorf("indexStateText(%s, %q) = %q, want %q", c.lang, c.state, got, c.want)
		}
	}
}

func TestIndexMessages_NoCyrillicEN(t *testing.T) {
	en := indexMessagesFor(domain.LangEN)
	fields := []string{en.usage, en.rebuilt, en.dumpUnavailable, en.rebuildWriteFailed,
		en.state, en.tickets, en.built, en.format, en.readOnly, en.pending, en.unreadable, en.hint,
		en.stateOK, en.stateUnavailable, en.stateCorrupt}
	for _, f := range fields {
		if hasCyrillic(f) {
			t.Errorf("EN message contains Cyrillic: %q", f)
		}
	}
	for _, st := range []index.State{index.StateOK, index.StateUnavailable, index.StateCorrupt} {
		if hasCyrillic(indexStateText(domain.LangEN, st)) {
			t.Errorf("EN state text for %q contains Cyrillic", st)
		}
	}
}
