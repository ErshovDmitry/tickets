package cli

import (
	"ticket/internal/domain"
	"ticket/internal/index"
)

type indexMessages struct {
	usage, rebuilt, dumpUnavailable, rebuildWriteFailed string
	state, tickets, built, format, readOnly             string
	pending, unreadable, hint                           string
	stateOK, stateUnavailable, stateCorrupt             string
	watchSubscribe, watchEvent, watchOverflow           string
	watchRescan, watchWriteFailed, watchUnavailable     string
}

func indexMessagesFor(lang domain.Lang) indexMessages {
	if lang == domain.LangRU {
		return indexMessages{
			usage:              "ticket: index: ожидается rebuild, status, dump или watch",
			watchSubscribe:     "ticket: watch: не удалось подписаться на события индекса: %v",
			watchEvent:         "ticket: watch: обновлено: %q",
			watchOverflow:      "ticket: watch: переполнение очереди; полное пересканирование",
			watchRescan:        "ticket: watch: периодическое пересканирование",
			watchWriteFailed:   "ticket: watch: не удалось обновить индекс: %v",
			watchUnavailable:   "ticket: watch: индекс недоступен; периодическое пересканирование продолжается",
			rebuilt:            "ticket: индекс пересобран: %d тикетов",
			dumpUnavailable:    "ticket: индекс недоступен или повреждён; дамп пуст",
			rebuildWriteFailed: "ticket: не удалось записать индекс: %v",
			state:              "ticket: состояние индекса: %s",
			tickets:            "ticket: тикетов: %d",
			built:              "ticket: собран: %s",
			format:             "ticket: формат: %d",
			readOnly:           "ticket: только чтение: %t",
			pending:            "ticket: ожидают изменения: %d",
			unreadable:         "ticket: нечитаемых источников: %d",
			hint:               "ticket: сверка идёт по метаданным; после восстановления из бэкапа или изменения прав выполните ticket index rebuild",
			stateOK:            "ok",
			stateUnavailable:   "недоступен",
			stateCorrupt:       "повреждён",
		}
	}
	return indexMessages{
		usage:              "ticket: index: expected rebuild, status, dump, or watch",
		watchSubscribe:     "ticket: watch: cannot subscribe to index events: %v",
		watchEvent:         "ticket: watch: updated: %q",
		watchOverflow:      "ticket: watch: queue overflow; full rescan",
		watchRescan:        "ticket: watch: periodic rescan",
		watchWriteFailed:   "ticket: watch: cannot update index: %v",
		watchUnavailable:   "ticket: watch: index unavailable; periodic rescan remains active",
		rebuilt:            "ticket: index rebuilt: %d tickets",
		dumpUnavailable:    "ticket: index is unavailable or corrupt; dump is empty",
		rebuildWriteFailed: "ticket: could not write the index: %v",
		state:              "ticket: index state: %s",
		tickets:            "ticket: tickets: %d",
		built:              "ticket: built: %s",
		format:             "ticket: format: %d",
		readOnly:           "ticket: read-only: %t",
		pending:            "ticket: pending changes: %d",
		unreadable:         "ticket: unreadable sources: %d",
		hint:               "ticket: reconciliation uses metadata; after a backup restore or a permission change run ticket index rebuild",
		stateOK:            "ok",
		stateUnavailable:   "unavailable",
		stateCorrupt:       "corrupt",
	}
}

func indexStateText(lang domain.Lang, state index.State) string {
	msg := indexMessagesFor(lang)
	switch state {
	case index.StateOK:
		return msg.stateOK
	case index.StateUnavailable:
		return msg.stateUnavailable
	case index.StateCorrupt:
		return msg.stateCorrupt
	default:
		return "unknown"
	}
}
