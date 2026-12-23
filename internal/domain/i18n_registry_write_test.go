package domain

// T-0255: white-box tests of the registry write messages — the renderers,
// the RU/EN parity of every new key and the placeholder-count rules that
// guard the four-placeholder success lines.

import (
	"strings"
	"testing"
)

// TestRegistryWriteMessagesRender pins the rendered text of the new
// messages in both languages, including the empty-timestamp fallback.
func TestRegistryWriteMessagesRender(t *testing.T) {
	tests := []struct {
		name string
		got  func(Lang) string
		en   string
		ru   string
	}{
		{"added", func(l Lang) string { return MsgRegistryAdded(l, "alpha", "c", "u") },
			"ticket: project alpha added (created c, updated u)",
			"ticket: проект alpha добавлен (создан c, изменён u)"},
		{"updated", func(l Lang) string { return MsgRegistryUpdated(l, "alpha", RegistryTimestamp(l, ""), "u") },
			"ticket: project alpha updated (created unknown, updated u)",
			"ticket: проект alpha изменён (создан неизвестно, изменён u)"},
		{"removed", func(l Lang) string { return MsgRegistryRemoved(l, "alpha") },
			"ticket: project alpha removed",
			"ticket: проект alpha удалён"},
		{"reason required", func(l Lang) string { return ErrRegistryReasonRequired(l, "edit") },
			"ticket: --reason is required for ticket projects edit",
			"ticket: для ticket projects edit обязателен --reason"},
		{"project not found", func(l Lang) string { return ErrRegistryProjectNotFound(l, "gamma") },
			"ticket: no such project in the registry: gamma",
			"ticket: такого проекта нет в реестре: gamma"},
		{"no fields", func(l Lang) string { return ErrRegistryNoFields(l) },
			"ticket: ticket projects edit needs at least one of --path or --description",
			"ticket: ticket projects edit требует хотя бы один из флагов --path или --description"},
		{"no change", func(l Lang) string { return ErrRegistryNoChange(l, "alpha") },
			"ticket: project alpha: no fields changed",
			"ticket: проект alpha: ни одно поле не изменилось"},
		{"config dir unsafe", func(l Lang) string { return ErrRegistryConfigDirUnsafe(l, "/cfg/ticket") },
			"ticket: config directory /cfg/ticket is a symlink or a file; registry write refused",
			"ticket: каталог конфига /cfg/ticket — симлинк или файл; запись реестра запрещена"},
		{"write failed", func(l Lang) string { return ErrRegistryWriteFailed(l, "/cfg/ticket.json", errStub{}) },
			"ticket: cannot write registry /cfg/ticket.json: boom",
			"ticket: не удалось записать реестр /cfg/ticket.json: boom"},
		{"default reason", func(l Lang) string { return RegistryReasonDefault(l) },
			"no reason given", "причина не указана"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.got(LangEN); got != tt.en {
				t.Errorf("EN = %q, want %q", got, tt.en)
			}
			if got := tt.got(LangRU); got != tt.ru {
				t.Errorf("RU = %q, want %q", got, tt.ru)
			}
		})
	}
}

// errStub is a fixed-cause error for the write-failure rendering.
type errStub struct{}

func (errStub) Error() string { return "boom" }

// TestRegistryTimestamp covers the L3 fallback: an empty stamp (a v1 entry
// has no timestamps) renders as the localized "unknown", a present one is
// returned verbatim.
func TestRegistryTimestamp(t *testing.T) {
	if got := RegistryTimestamp(LangEN, ""); got != "unknown" {
		t.Errorf("EN empty stamp = %q, want \"unknown\"", got)
	}
	if got := RegistryTimestamp(LangRU, ""); got != "неизвестно" {
		t.Errorf("RU empty stamp = %q, want \"неизвестно\"", got)
	}
	const stamp = "2026-12-01T09:15:04Z"
	if got := RegistryTimestamp(LangEN, stamp); got != stamp {
		t.Errorf("stamp = %q, want it returned verbatim", got)
	}
}

// TestRegistryWritePlaceholderCounts breaks one placeholder count of a new
// key at a time: the field stays non-empty, only the slot count is wrong.
func TestRegistryWritePlaceholderCounts(t *testing.T) {
	tests := []struct {
		key     string
		value   string
		wantErr string
	}{
		{"errRegistryReasonRequired", "%s%s", "errRegistryReasonRequired: expected 1 %s, got 2"},
		{"errRegistryWriteFailed", "%s", "errRegistryWriteFailed: expected 1 %v, got 0"},
		{"errRegistryWriteFailed", "%v", "errRegistryWriteFailed: expected 1 %s, got 0"},
		{"errRegistryProjectNotFound", "%s%s", "errRegistryProjectNotFound: expected 1 %s, got 2"},
		{"errRegistryNoFields", "%s", "errRegistryNoFields: expected 0 %s, got 1"},
		{"errRegistryNoChange", "%s%s", "errRegistryNoChange: expected 1 %s, got 2"},
		{"errRegistryConfigDirUnsafe", "%s%s", "errRegistryConfigDirUnsafe: expected 1 %s, got 2"},
		{"errRegistryConfigDirUnsafe", "plain", "errRegistryConfigDirUnsafe: expected 1 %s, got 0"},
		{"msgRegistryAdded", "%s%s", "msgRegistryAdded: expected 3 %s, got 2"},
		{"msgRegistryUpdated", "%s%s", "msgRegistryUpdated: expected 3 %s, got 2"},
		{"msgRegistryRemoved", "%s%s", "msgRegistryRemoved: expected 1 %s, got 2"},
		{"registryReasonDefault", "%s", "registryReasonDefault: expected 0 %s, got 1"},
		{"registryTimestampUnknown", "%s", "registryTimestampUnknown: expected 0 %s, got 1"},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			dj := validDict(t)
			setter, ok := stringFieldSetters(&dj)[tt.key]
			if !ok {
				t.Fatalf("no setter for key %q", tt.key)
			}
			*setter = tt.value
			_, err := validateDictJSON(dj)
			if err == nil {
				t.Fatalf("validateDictJSON accepted %s=%q", tt.key, tt.value)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %q, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// TestRegistryWriteKeysNonEmpty covers the nonEmpty rule of every new key:
// an empty value is a validation failure naming the key.
func TestRegistryWriteKeysNonEmpty(t *testing.T) {
	keys := []string{
		"errRegistryReasonRequired", "errRegistryWriteFailed", "errRegistryProjectNotFound",
		"errRegistryNoFields", "errRegistryNoChange", "errRegistryConfigDirUnsafe", "msgRegistryAdded", "msgRegistryUpdated",
		"msgRegistryRemoved", "registryReasonDefault", "registryTimestampUnknown",
	}
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			dj := validDict(t)
			setter, ok := stringFieldSetters(&dj)[key]
			if !ok {
				t.Fatalf("no setter for key %q", key)
			}
			*setter = ""
			_, err := validateDictJSON(dj)
			if err == nil {
				t.Fatalf("validateDictJSON accepted an empty %s", key)
			}
			if !strings.Contains(err.Error(), key+": empty") {
				t.Errorf("error = %q, want the key name and the empty refusal", err)
			}
		})
	}
}
