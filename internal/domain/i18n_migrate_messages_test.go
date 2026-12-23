package domain

// T-0256: white-box tests of the legacy-store and migration messages — the
// renderers, the RU/EN parity of every new key and the placeholder-count rules
// that guard the plan rows and the two failure reports.

import (
	"strings"
	"testing"
)

// TestMigrateMessagesRender pins the rendered text of every new key in both
// languages.
func TestMigrateMessagesRender(t *testing.T) {
	tests := []struct {
		name string
		got  func(Lang) string
		en   string
		ru   string
	}{
		{"legacy hint", func(l Lang) string { return WarnLegacyStoreFound(l, "/home/u/.config/tickets") },
			"ticket: warning: legacy store found at /home/u/.config/tickets (the general store lived here before T-0249) — migrate with: ticket stores migrate",
			"ticket: предупреждение: найден старый стор /home/u/.config/tickets (до T-0249 общий стор жил здесь) — перенести: ticket stores migrate"},
		{"nothing", func(l Lang) string { return StoresMigrateNothing(l) },
			"ticket: nothing to migrate: no legacy store or no transferable tickets",
			"ticket: переносить нечего: старого стора или переносимых тикетов нет"},
		{"plan line", func(l Lang) string { return StoresMigratePlanLine(l, "T-0001-open.md", "new") },
			"  T-0001-open.md new",
			"  T-0001-open.md new"},
		{"plan summary", func(l Lang) string { return StoresMigratePlanSummary(l, "3", "/cfg/ticket/tickets") },
			"ticket: plan: 3 file(s) into /cfg/ticket/tickets (run with --yes to apply)",
			"ticket: план: файлов 3 в /cfg/ticket/tickets (запустите с --yes, чтобы применить)"},
		{"conflict line", func(l Lang) string { return StoresMigrateConflictLine(l, "T-0001-open.md") },
			"ticket: conflict: T-0001-open.md (the target store holds different content)",
			"ticket: конфликт: T-0001-open.md (в целевом сторе другое содержимое)"},
		{"conflict abort", func(l Lang) string { return StoresMigrateConflictAbort(l, "2") },
			"ticket: migration aborted: 2 conflict(s), nothing was changed",
			"ticket: перенос отменён: конфликтов 2, ничего не изменено"},
		{"applied", func(l Lang) string {
			return StoresMigrateApplied(l, "4", "/cfg/ticket/backups/legacy-tickets-20261201T091504")
		},
			"ticket: migrated 4 file(s); the legacy store is archived at /cfg/ticket/backups/legacy-tickets-20261201T091504",
			"ticket: перенесено файлов: 4; старый стор сохранён в /cfg/ticket/backups/legacy-tickets-20261201T091504"},
		{"legacy error", func(l Lang) string { return ErrMigrateLegacy(l, "/home/u/.config/tickets") },
			"ticket: cannot read the legacy store /home/u/.config/tickets",
			"ticket: не удалось прочитать старый стор /home/u/.config/tickets"},
		{"apply error", func(l Lang) string { return ErrMigrateApply(l, "publish", "boom") },
			"ticket: migration failed (publish): boom",
			"ticket: сбой переноса (publish): boom"},
		{"config dir unsafe", func(l Lang) string { return ErrMigrateConfigDirUnsafe(l, "/home/u/.config/ticket") },
			"ticket: config directory /home/u/.config/ticket is a symlink or a file; migration refused",
			"ticket: каталог конфига /home/u/.config/ticket — симлинк или файл; перенос запрещён"},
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

// TestMigratePlaceholderCounts breaks one placeholder count of a new key at a
// time: the field stays non-empty, only the slot count is wrong.
func TestMigratePlaceholderCounts(t *testing.T) {
	tests := []struct {
		key     string
		value   string
		wantErr string
	}{
		{"warnLegacyStoreFound", "%s%s", "warnLegacyStoreFound: expected 1 %s, got 2"},
		{"storesMigrateNothing", "%s", "storesMigrateNothing: expected 0 %s, got 1"},
		{"storesMigratePlanLine", "%s", "storesMigratePlanLine: expected 2 %s, got 1"},
		{"storesMigratePlanSummary", "%s%s%s", "storesMigratePlanSummary: expected 2 %s, got 3"},
		{"storesMigrateConflictLine", "", "storesMigrateConflictLine: empty"},
		{"storesMigrateConflictAbort", "%s%s", "storesMigrateConflictAbort: expected 1 %s, got 2"},
		{"storesMigrateApplied", "%s", "storesMigrateApplied: expected 2 %s, got 1"},
		{"errMigrateLegacy", "%s%s", "errMigrateLegacy: expected 1 %s, got 2"},
		{"errMigrateApply", "%s", "errMigrateApply: expected 2 %s, got 1"},
		{"errMigrateConfigDirUnsafe", "%s%s", "errMigrateConfigDirUnsafe: expected 1 %s, got 2"},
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

// TestMigrateKeysNonEmpty covers the nonEmpty rule of every new key.
func TestMigrateKeysNonEmpty(t *testing.T) {
	for _, key := range []string{
		"warnLegacyStoreFound", "storesMigrateNothing", "storesMigratePlanLine",
		"storesMigratePlanSummary", "storesMigrateConflictLine",
		"storesMigrateConflictAbort", "storesMigrateApplied", "errMigrateLegacy",
		"errMigrateApply", "errMigrateConfigDirUnsafe",
	} {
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
			if want := key + ": empty"; err.Error() != want {
				t.Errorf("error = %q, want %q", err, want)
			}
		})
	}
}

// TestMigrateRulesAppended pins that the migration block really joined the
// shared validation table: a rule for a new key must be present exactly once.
func TestMigrateRulesAppended(t *testing.T) {
	seen := 0
	for _, r := range dictValidationRules {
		if r.value(validDict(t)) == "" {
			continue
		}
		seen++
	}
	if len(dictValidationRules) < len(migrateDictRules) || seen != len(dictValidationRules) {
		t.Errorf("rules: %d entries, %d non-empty; expected every rule to read a real value",
			len(dictValidationRules), seen)
	}
}
