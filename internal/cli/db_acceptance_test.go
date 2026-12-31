package cli

import (
	"strconv"
	"strings"
	"testing"

	"ticket/internal/domain"
)

const acceptanceResetParamSQL = "DO $$ BEGIN EXECUTE format('ALTER DATABASE %I RESET ticket.env_label', current_database()); END $$"

func TestAcceptanceCLI(t *testing.T) {
	acceptanceRequireEnv(t)
	work := acceptanceWorkDir(t)
	en := domain.LangEN
	t.Run("ping", func(t *testing.T) { acceptancePing(t, en) })
	t.Run("migrate", func(t *testing.T) { acceptanceMigrate(t, en) })
	t.Run("init", func(t *testing.T) { acceptanceInit(t, en) })
	t.Run("status states", func(t *testing.T) { acceptanceStatusStates(t, domain.LangRU) })
	acceptanceAssertCleanDir(t, work)
}

func acceptancePing(t *testing.T, lang domain.Lang) {
	t.Helper()
	owner, app, admin := testDB(t)
	env := acceptanceLangEnv(lang, true)
	ok := acceptanceRun{code: exitOK, stdout: domain.DBPingOK(lang) + "\n", stderr: domain.DBBanner(lang, domain.StateLabelNotSet, "", "") + "\n"}
	for _, dsn := range []string{owner, app} {
		acceptanceExpect(t, "ping", acceptanceExec(t, env, "db", "ping", "--db", dsn), ok)
	}
	leading := acceptanceExec(t, env, "--db", owner, "db", "ping")
	acceptanceExpect(t, "leading --db", leading, ok)
	acceptanceExpect(t, "trailing --db", acceptanceExec(t, env, "db", "ping", "--db", owner), leading)
	acceptanceExpectRefused(t, "unreachable --db", acceptanceExec(t, env, "db", "ping", "--db", unreachableDSN), lang)
	unknown := strings.Replace(admin, "/postgres", "/tickets_unknown", 1)
	acceptanceExpectRefused(t, "unknown database", acceptanceExec(t, env, "db", "ping", "--db", unknown), lang)
	pwDSN := strings.Replace(unreachableDSN, "ticket_app@", "ticket_app:"+acceptanceCLISecret+"@", 1)
	acceptanceExpectError(t, "password in --db", acceptanceExec(t, env, "db", "ping", "--db", pwDSN), lang, domain.DBConfigError(lang)+"\n")
	cfg := writeConfig(t, `{"db":"`+unreachableDSN+`","db_password":"`+acceptanceCLISecret+`"}`, 0o600)
	acceptanceExpect(t, "config db overridden by --db", acceptanceExec(t, env, "db", "ping", "--config", cfg, "--db", owner), ok)
	broken := writeConfig(t, `{"db_password":"`+acceptanceCLISecret+`","bad":1}`, 0o600)
	acceptanceExpectError(t, "broken config", acceptanceExec(t, env, "db", "ping", "--config", broken), lang, domain.DBConfigError(lang)+"\n")
	acceptanceFileMode(t, lang)
}

func acceptanceFileMode(t *testing.T, lang domain.Lang) {
	t.Helper()
	env := map[string]string{"TICKET_LANG": string(lang), "TICKETS_DIR": t.TempDir()}
	noDB := writeConfig(t, `{"as":"alice"}`, 0o600)
	for _, args := range [][]string{{"--config", noDB, "list"}, {"--as", "alice", "list"}} {
		got := acceptanceExec(t, env, args...)
		if got.code != exitOK || got.stderr != "" || strings.Contains(got.stdout, domain.DBModeNotImplemented(lang)) {
			t.Fatalf("%v: mode D must stay off, got %+v", args, got)
		}
	}
}

func acceptanceMigrate(t *testing.T, lang domain.Lang) {
	t.Helper()
	owner, app, _ := testDB(t)
	env := acceptanceLangEnv(lang, false)
	want := acceptanceRun{code: exitOK, stdout: domain.DBSchemaVersion(lang, acceptanceCLIVersion) + "\n", stderr: domain.DBBanner(lang, domain.StateLabelNotSet, "", "") + "\n"}
	acceptanceExpect(t, "migrate", acceptanceExec(t, env, "db", "migrate", "--db", owner), want)
	acceptanceExpect(t, "migrate repeat", acceptanceExec(t, env, "db", "migrate", "--db", owner), want)
	rows := dbInitQuery(t, owner, "SELECT count(*)::text FROM ticket.schema_migrations")
	if rows != strconv.Itoa(acceptanceCLIVersion) {
		t.Fatalf("schema_migrations rows = %s, want %d", rows, acceptanceCLIVersion)
	}
	acceptanceExpectError(t, "migrate under ticket_app", acceptanceExec(t, env, "db", "migrate", "--db", app), lang, domain.DBMigrateNeedsOwner(lang)+"\n")
}

func acceptanceInit(t *testing.T, lang domain.Lang) {
	t.Helper()
	owner, app, _ := testDB(t)
	env := acceptanceLangEnv(lang, false)
	initWant := func(label string) acceptanceRun {
		return acceptanceRun{code: exitOK, stdout: domain.DBInitialized(lang, label, acceptanceCLIVersion) + "\n", stderr: domain.DBBanner(lang, domain.StateOK, label, label) + "\n"}
	}
	acceptanceExpect(t, "init default", acceptanceExec(t, env, "db", "init", "--db", owner), initWant("TEST"))
	acceptanceStatusOK(t, owner, lang, "TEST")
	if got := dbInitQuery(t, owner, "SHOW ticket.env_label"); got != "TEST" {
		t.Fatalf("new pool parameter = %q, want TEST", got)
	}
	acceptanceExpectError(t, "init repeat", acceptanceExec(t, env, "db", "init", "--db", owner), lang, domain.DBInitNeedsReset(lang)+"\n")
	acceptanceExpectError(t, "init under ticket_app", acceptanceExec(t, env, "db", "init", "--db", app, "--reset"), lang, domain.DBMigrateNeedsOwner(lang)+"\n")
	acceptanceExpect(t, "init --reset", acceptanceExec(t, env, "db", "init", "--db", owner, "--reset"), initWant("TEST"))
	acceptanceExpect(t, "init PROD", acceptanceExec(t, env, "db", "init", "--db", owner, "--env", "PROD", "--reset"), initWant("PROD"))
	acceptanceStatusOK(t, owner, lang, "PROD")
	acceptanceSQL(t, owner, acceptanceRowSQL("PROD"), acceptanceParamSQL("TEST"))
	acceptanceExpectError(t, "init on PROD by row", acceptanceExec(t, env, "db", "init", "--db", owner), lang, domain.DBInitProdRefused(lang)+"\n")
	acceptanceSQL(t, owner, acceptanceRowSQL("TEST"), acceptanceParamSQL("PROD"))
	acceptanceExpectError(t, "init on PROD by param", acceptanceExec(t, env, "db", "init", "--db", owner), lang, domain.DBInitProdRefused(lang)+"\n")
	acceptanceSQL(t, owner, acceptanceRowSQL("PROD"), acceptanceParamSQL("PROD"))
	for _, args := range [][]string{nil, {"--env", "TEST"}, {"--reset"}} {
		acceptanceExpectError(t, "init on PROD", acceptanceExec(t, env, append([]string{"db", "init", "--db", owner}, args...)...), lang, domain.DBInitProdRefused(lang)+"\n")
	}
	acceptanceStatusOK(t, owner, lang, "PROD")
	prodWant := acceptanceStatusWant(lang, domain.StateOK, "PROD", "PROD")
	acceptanceExpect(t, "status on PROD", acceptanceExec(t, env, "db", "status", "--db", owner), prodWant)
	acceptanceExpect(t, "ping on PROD", acceptanceExec(t, env, "db", "ping", "--db", owner), acceptanceRun{code: exitOK, stdout: domain.DBPingOK(lang) + "\n", stderr: prodWant.stderr})
	acceptanceExpectError(t, "init --env BAD", acceptanceExec(t, env, "db", "init", "--db", unreachableDSN, "--env", "BAD"), lang, domain.DBEnvInvalid(lang, "BAD")+"\n")
}

func acceptanceStatusOK(t *testing.T, dsn string, lang domain.Lang, label string) {
	t.Helper()
	acceptanceExpect(t, "status", acceptanceExec(t, acceptanceLangEnv(lang, false), "db", "status", "--db", dsn), acceptanceStatusWant(lang, domain.StateOK, label, label))
}

func acceptanceStatusWant(lang domain.Lang, state domain.DBState, tableLabel, paramLabel string) acceptanceRun {
	return acceptanceRun{
		code:   exitOK,
		stdout: domain.DBStatusLine(lang, state, tableLabel, paramLabel) + "\n" + domain.DBSchemaVersion(lang, acceptanceCLIVersion) + "\n",
		stderr: domain.DBBanner(lang, state, tableLabel, paramLabel) + "\n",
	}
}

func acceptanceStatusStates(t *testing.T, lang domain.Lang) {
	t.Helper()
	env := acceptanceLangEnv(lang, false)
	for _, tc := range []struct {
		name, sql              string
		state                  domain.DBState
		tableLabel, paramLabel string
	}{
		{"ok TEST", "", domain.StateOK, "TEST", "TEST"},
		{"ok PROD", acceptanceRowSQL("PROD") + ";" + acceptanceParamSQL("PROD"), domain.StateOK, "PROD", "PROD"},
		{"mismatch", acceptanceRowSQL("PROD"), domain.StateMismatch, "PROD", "TEST"},
		{"missing param", acceptanceRowSQL("PROD") + ";" + acceptanceResetParamSQL, domain.StateMissingParam, "PROD", ""},
		{"missing row", "DELETE FROM ticket.env_meta;" + acceptanceParamSQL("PROD"), domain.StateMissingRow, "", "PROD"},
		{"label not set", "DELETE FROM ticket.env_meta;" + acceptanceResetParamSQL, domain.StateLabelNotSet, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner, app, _ := testDB(t)
			migrateAndLabel(t, owner)
			acceptanceSQL(t, owner, tc.sql)
			acceptanceRestoreLabel(t, owner, "TEST")
			want := acceptanceStatusWant(lang, tc.state, tc.tableLabel, tc.paramLabel)
			acceptanceExpect(t, "owner status", acceptanceExec(t, env, "db", "status", "--db", owner), want)
			if tc.state == domain.StateOK {
				acceptanceExpect(t, "app status", acceptanceExec(t, env, "db", "status", "--db", app), want)
			}
		})
	}
	acceptanceExpectRefused(t, "status unreachable", acceptanceExec(t, env, "db", "status", "--db", unreachableDSN), lang)
}
