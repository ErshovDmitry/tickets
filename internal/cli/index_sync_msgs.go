package cli

import (
	"fmt"

	"ticket/internal/domain"
)

type indexSyncMessages struct {
	fallback     string
	writeFailed  string
	scaleWarning string
}

func indexSyncMessagesFor(lang domain.Lang) indexSyncMessages {
	if lang == domain.LangRU {
		return indexSyncMessages{
			fallback:     "ticket: индекс недоступен или повреждён; выполняю прямой скан",
			writeFailed:  "ticket: не удалось записать индекс; выполняю прямой скан: %v",
			scaleWarning: "ticket: внимание: индекс содержит %d тикетов (больше %d); в будущем предпочтительнее backend на БД",
		}
	}
	return indexSyncMessages{
		fallback:     "ticket: index is unavailable or corrupt; falling back to a direct scan",
		writeFailed:  "ticket: could not write the index; falling back to a direct scan: %v",
		scaleWarning: "ticket: warning: index contains %d tickets (over %d); a future DB backend may be preferable",
	}
}

func warnIndexFallback(lang domain.Lang) string {
	return indexSyncMessagesFor(lang).fallback
}

func warnIndexWriteFailed(lang domain.Lang, err error) string {
	return fmt.Sprintf(indexSyncMessagesFor(lang).writeFailed, err)
}

func warnScale(lang domain.Lang, n, threshold int) string {
	return fmt.Sprintf(indexSyncMessagesFor(lang).scaleWarning, n, threshold)
}
