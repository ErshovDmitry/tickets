package domain

import (
	"strings"
	"testing"
	"unicode"
)

func dbIsCyrillicRune(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }

func TestDBStatusLineMessages(t *testing.T) {
	cases := []struct {
		state      DBState
		table, prm string
		en, ru     string
	}{
		{StateOK, "TEST", "", "env: TEST", "env: TEST"},
		{StateMismatch, "PROD", "TEST", "env: PROD (mismatch: parameter TEST)", "env: PROD (расхождение: параметр TEST)"},
		{StateMissingParam, "PROD", "TEST", "env: PROD (parameter not set, mismatch)", "env: PROD (параметр не задан, расхождение)"},
		{StateMissingRow, "IGNORED", "PROD", "env: PROD (no table row, mismatch)", "env: PROD (нет строки в таблице, расхождение)"},
		{StateLabelNotSet, "PROD", "TEST", "env: label not set", "env: метка не задана"},
	}
	for _, tc := range cases {
		t.Run(tc.en, func(t *testing.T) {
			if got := DBStatusLine(LangEN, tc.state, tc.table, tc.prm); got != tc.en || strings.ContainsFunc(got, dbIsCyrillicRune) {
				t.Errorf("EN DBStatusLine = %q, want %q (no Cyrillic)", got, tc.en)
			}
			if got := DBStatusLine(LangRU, tc.state, tc.table, tc.prm); got != tc.ru {
				t.Errorf("RU DBStatusLine = %q, want %q", got, tc.ru)
			}
		})
	}
	if got := DBStatusLine(LangRU, StateLabelNotSet, "", ""); !strings.Contains(got, "метка не задана") {
		t.Errorf("RU label-not-set line = %q, want substring %q", got, "метка не задана")
	}
}

func TestDBBannerMessages(t *testing.T) {
	cases := []struct {
		state      DBState
		table, prm string
		en, ru     string
	}{
		{StateOK, "TEST", "", "ticket: env: TEST", "ticket: env: TEST"},
		{StateMismatch, "PROD", "TEST", "ticket: env: PROD (mismatch: parameter TEST)", "ticket: env: PROD (расхождение: параметр TEST)"},
		{StateMissingParam, "PROD", "TEST", "ticket: env: PROD (parameter not set, mismatch)", "ticket: env: PROD (параметр не задан, расхождение)"},
		{StateMissingRow, "PROD", "PROD", "ticket: env: PROD (no table row, mismatch)", "ticket: env: PROD (нет строки в таблице, расхождение)"},
		{StateLabelNotSet, "", "", "ticket: env: label not set", "ticket: env: метка не задана"},
	}
	for _, tc := range cases {
		if got := DBBanner(LangEN, tc.state, tc.table, tc.prm); got != tc.en || strings.ContainsFunc(got, dbIsCyrillicRune) {
			t.Errorf("EN DBBanner = %q, want %q (no Cyrillic)", got, tc.en)
		}
		if got := DBBanner(LangRU, tc.state, tc.table, tc.prm); got != tc.ru {
			t.Errorf("RU DBBanner = %q, want %q", got, tc.ru)
		}
	}
}

func TestDBOtherHelpers(t *testing.T) {
	cases := []struct {
		call   func(Lang) string
		en, ru string
	}{
		{func(l Lang) string { return DBSchemaVersion(l, 3) }, "schema version 3", "версия схемы 3"},
		{DBPingOK, "ticket: db: connection OK", "ticket: db: соединение OK"},
		{func(l Lang) string { return DBInitialized(l, "TEST", 3) }, "ticket: db initialized (env: TEST, schema version 3)", "ticket: db инициализирована (env: TEST, версия схемы 3)"},
		{DBLabelNotWritable, "ticket: db: label not set or mismatch (write refused)", "ticket: db: метка не задана или расхождение (запись запрещена)"},
		{DBMigrateNeedsOwner, "ticket: db: migrations require ticket_owner DSN", "ticket: db: миграции требуют DSN владельца ticket_owner"},
		{DBPrincipalMissing, "ticket: db: user not found or disabled", "ticket: db: пользователь не найден или отключён"},
		{DBModeNotImplemented, "ticket: db: mode D: command not yet implemented (part 2)", "ticket: db: режим D: команда ещё не реализована (часть 2)"},
		{DBNoSubcommand, "ticket: db: specify a subcommand (ping|status|migrate|init)", "ticket: db: укажите подкоманду (ping|status|migrate|init)"},
		{func(l Lang) string { return DBUnknownSubcommand(l, "bogus") }, "ticket: db: unknown subcommand bogus", "ticket: db: неизвестная подкоманда bogus"},
		{func(l Lang) string { return DBEnvInvalid(l, "BAD") }, "ticket: db: --env must be PROD or TEST, got BAD", "ticket: db: --env должен быть PROD или TEST, получено BAD"},
		{DBUsage, "usage: ticket db <ping|status|migrate|init> [--db DSN] [--config PATH] [--env PROD|TEST] [--as LOGIN] [--reset]", "использование: ticket db <ping|status|migrate|init> [--db DSN] [--config PATH] [--env PROD|TEST] [--as LOGIN] [--reset]"},
		{DBConfigError, "ticket: db: invalid database configuration (check --db/--config, file permissions 0600, password only in config/env; allowed JSON keys: db, db_password, as, max_conns, connect_timeout)", "ticket: db: неверная конфигурация базы данных (проверьте --db/--config, права файла 0600, пароль только в config/env; допустимые ключи JSON: db, db_password, as, max_conns, connect_timeout)"},
		{DBInitProdRefused, "ticket: db: base is labelled PROD; ticket does not modify it (use ticket-migrate --prod for migrations)", "ticket: db: база помечена PROD; ticket её не меняет (миграции — ticket-migrate --prod)"},
		{DBInitNeedsReset, "ticket: db: schema ticket already exists; pass --reset to drop it and initialise from scratch", "ticket: db: схема ticket уже есть; укажите --reset, чтобы снести её и инициализировать заново"},
	}
	for i, tc := range cases {
		if got := tc.call(LangEN); got != tc.en || strings.ContainsFunc(got, dbIsCyrillicRune) {
			t.Errorf("case %d EN = %q, want %q (no Cyrillic)", i, got, tc.en)
		}
		if got := tc.call(LangRU); got != tc.ru {
			t.Errorf("case %d RU = %q, want %q", i, got, tc.ru)
		}
	}
}

func TestDBLangFallback(t *testing.T) {
	const xx = Lang("xx")
	for _, st := range []DBState{StateLabelNotSet, StateOK, StateMismatch, StateMissingParam, StateMissingRow} {
		if got, want := DBStatusLine(xx, st, "PROD", "TEST"), DBStatusLine(LangEN, st, "PROD", "TEST"); got != want {
			t.Errorf("DBStatusLine fallback = %q, want %q", got, want)
		}
		if got, want := DBBanner(xx, st, "PROD", "TEST"), DBBanner(LangEN, st, "PROD", "TEST"); got != want {
			t.Errorf("DBBanner fallback = %q, want %q", got, want)
		}
	}
	zeroArg := []func(Lang) string{DBPingOK, DBLabelNotWritable, DBMigrateNeedsOwner, DBPrincipalMissing}
	zeroArg = append(zeroArg, DBModeNotImplemented, DBNoSubcommand, DBUsage, DBConfigError, DBInitProdRefused, DBInitNeedsReset)
	for i, fn := range zeroArg {
		if got, want := fn(xx), fn(LangEN); got != want || got == "" {
			t.Errorf("zero-arg helper %d fallback = %q, want %q", i, got, want)
		}
	}
	for _, c := range [][2]string{
		{DBSchemaVersion(xx, 3), "schema version 3"}, {DBInitialized(xx, "PROD", 7), DBInitialized(LangEN, "PROD", 7)},
		{DBUnknownSubcommand(xx, "foo"), DBUnknownSubcommand(LangEN, "foo")}, {DBEnvInvalid(xx, "foo"), DBEnvInvalid(LangEN, "foo")},
	} {
		if c[0] != c[1] {
			t.Errorf("fallback = %q, want %q", c[0], c[1])
		}
	}
}

func TestDBStatusLinePercentSafe(t *testing.T) {
	const table, prm = "TE%ST%s", "PR%OD%d"
	cases := []struct {
		state DBState
		en    string
	}{
		{StateOK, "env: TE%ST%s"},
		{StateMismatch, "env: TE%ST%s (mismatch: parameter PR%OD%d)"},
		{StateMissingParam, "env: TE%ST%s (parameter not set, mismatch)"},
		{StateMissingRow, "env: PR%OD%d (no table row, mismatch)"},
	}
	for _, lang := range []Lang{LangEN, LangRU} {
		for _, tc := range cases {
			got := DBStatusLine(lang, tc.state, table, prm)
			if strings.Contains(got, "%!") || !strings.Contains(got, "env: ") {
				t.Errorf("lang %s state %d: got %q, want literal labels without format artifacts", lang, tc.state, got)
			}
			if lang == LangEN && got != tc.en {
				t.Errorf("EN got %q, want %q", got, tc.en)
			}
		}
	}
}
