package cli

import (
	"context"
	"os"
	"testing"

	"ticket/internal/db"
	"ticket/internal/domain"
)

func TestDBInit(t *testing.T) {
	t.Run("env flag validated before connect", dbInitEnvFlagCase)
	t.Run("help needs no connection", dbInitHelpCase)
	t.Run("broken config", dbInitBrokenConfigCase)
	t.Run("unreachable dsn", dbInitUnreachableCase)
	t.Run("clean database gets TEST label", dbInitCleanCase)
	t.Run("PROD label and downgrade guard", dbInitProdCase)
	t.Run("ticket_app refused after owner init", dbInitAppCase)
	t.Run("default dsn needs owner", dbInitDefaultDSNCase)
	t.Run("leading env flag", dbInitLeadingEnvCase)
	t.Run("mixed env duplicate", dbInitMixedEnvDuplicateCase)
	t.Run("env PROD with reset", dbInitEnvResetCase)
	t.Run("default env label", dbInitDefaultEnvCase)
}
func dbInitEnvFlagCase(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--env", "BAD"}, domain.DBEnvInvalid(domain.LangEN, "BAD") + "\n"},
		{[]string{"--env=BAD"}, domain.DBEnvInvalid(domain.LangEN, "BAD") + "\n"},
		{[]string{"--env="}, "ticket: flag --env requires a non-empty value\n"},
		{[]string{"--env"}, domain.DBEnvInvalid(domain.LangEN, "--db") + "\n"},
	} {
		code, stdout, stderr := runInit(t, append(tc.args, "--db", unreachableDSN)...)
		if code != exitError || stdout != "" || stderr != tc.want {
			t.Fatalf("%v: code=%d stdout=%q stderr=%q", tc.args, code, stdout, stderr)
		}
	}
}
func dbInitHelpCase(t *testing.T) {
	for _, flag := range []string{"-h", "--help"} {
		code, stdout, stderr := runInit(t, flag, "--db", unreachableDSN)
		if code != exitOK || stderr != "" || stdout != domain.DBUsage(domain.LangEN)+"\n" {
			t.Fatalf("%s: code=%d stdout=%q stderr=%q", flag, code, stdout, stderr)
		}
	}
}
func dbInitBrokenConfigCase(t *testing.T) {
	broken := writeConfig(t, `{"db_password":"initcfgpw","bad":1}`, 0o600)
	code, stdout, stderr := runInit(t, "--config", broken)
	if code != exitError || stdout != "" || stderr != domain.DBConfigError(domain.LangEN)+"\n" {
		t.Fatalf("broken config: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	assertNoLeak(t, stderr, "initcfgpw")
}
func dbInitUnreachableCase(t *testing.T) {
	env := map[string]string{"TICKET_LANG": "en", "TICKETS_DB_PASSWORD": "initenvpw"}
	code, stdout, stderr := runDBCapture([]string{"db", "init", "--db", unreachableDSN}, env)
	if code != exitError || stdout != "" || stderr == "" || stderr == domain.DBConfigError(domain.LangEN)+"\n" {
		t.Fatalf("unreachable DSN: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	assertNoLeak(t, stderr, "initenvpw", unreachableDSN)
}
func dbInitCleanCase(t *testing.T) {
	owner, _, _ := testDB(t)
	t.Chdir(t.TempDir())
	assertInitOK(t, "TEST", "--db", owner)
	assertStatus(t, owner, domain.LangEN, domain.StateOK, "TEST", "TEST", 3)
	assertInitLabel(t, owner, "TEST")
	assertInitOK(t, "TEST", "--db", owner, "--reset")
	assertInitLabel(t, owner, "TEST")
	if got := dbInitQuery(t, owner, "SELECT count(*)::text FROM ticket.users"); got != "0" {
		t.Fatalf("users = %s, want 0", got)
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Fatalf("files created in cwd: %v err=%v", entries, err)
	}
}
func dbInitProdCase(t *testing.T) {
	owner, _, _ := testDB(t)
	assertInitOK(t, "TEST", "--db", owner, "--reset")
	assertInitOK(t, "PROD", "--db", owner, "--env", "PROD", "--reset")
	assertStatus(t, owner, domain.LangEN, domain.StateOK, "PROD", "PROD", 3)
	assertInitLabel(t, owner, "PROD")
	for _, args := range [][]string{{"--db", owner}, {"--db", owner, "--env", "TEST"}} {
		code, stdout, stderr := runInit(t, args...)
		if code != exitError || stdout != "" || stderr != domain.DBInitProdRefused(domain.LangEN)+"\n" {
			t.Fatalf("%v on PROD: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
		assertInitLabel(t, owner, "PROD")
	}
}
func dbInitAppCase(t *testing.T) {
	owner, app, _ := testDB(t)
	assertInitOK(t, "TEST", "--db", owner)
	code, stdout, stderr := runInit(t, "--db", app, "--reset")
	if code != exitError || stdout != "" || stderr != domain.DBMigrateNeedsOwner(domain.LangEN)+"\n" {
		t.Fatalf("ticket_app: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}
func dbInitDefaultDSNCase(t *testing.T) {
	_ = requireTestDB(t)
	code, stdout, stderr := runInit(t)
	if code != exitError || stdout != "" || stderr != domain.DBMigrateNeedsOwner(domain.LangEN)+"\n" {
		t.Fatalf("default DSN: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}
func dbInitLeadingEnvCase(t *testing.T) {
	owner, _, _ := testDB(t)
	code, stdout, stderr := runDBCapture([]string{"--env", "PROD", "db", "init", "--db", owner}, enEnv())
	wantOut, wantErr := domain.DBInitialized(domain.LangEN, "PROD", 3)+"\n", domain.DBBanner(domain.LangEN, domain.StateOK, "PROD", "PROD")+"\n"
	if code != exitOK || stdout != wantOut || stderr != wantErr {
		t.Fatalf("leading --env PROD: code=%d stdout=%q stderr=%q, want stdout=%q stderr=%q", code, stdout, stderr, wantOut, wantErr)
	}
	assertInitLabel(t, owner, "PROD")
}
func dbInitMixedEnvDuplicateCase(t *testing.T) {
	owner, _, _ := testDB(t)
	code, stdout, stderr := runDBCapture([]string{"--env", "TEST", "db", "init", "--db", owner, "--env", "PROD"}, enEnv())
	if code != exitError || stdout != "" || stderr != "ticket: duplicate flag --env\n" {
		t.Fatalf("mixed --env duplicate: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got := dbInitQuery(t, owner, "SELECT count(*)::text FROM information_schema.schemata WHERE schema_name = 'ticket'"); got != "0" {
		t.Fatalf("ticket schemas = %s, want 0", got)
	}
}
func dbInitEnvResetCase(t *testing.T) {
	owner, _, _ := testDB(t)
	assertInitOK(t, "TEST", "--db", owner)
	assertInitOK(t, "PROD", "--db", owner, "--env", "PROD", "--reset")
	assertInitLabel(t, owner, "PROD")
}
func dbInitDefaultEnvCase(t *testing.T) {
	owner, _, _ := testDB(t)
	assertInitOK(t, "TEST", "--db", owner)
	assertInitLabel(t, owner, "TEST")
}
func runInit(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return runDBCapture(append([]string{"db", "init"}, args...), enEnv())
}
func assertInitOK(t *testing.T, env string, args ...string) {
	t.Helper()
	code, stdout, stderr := runInit(t, args...)
	wantOut, wantErr := domain.DBInitialized(domain.LangEN, env, 3)+"\n", domain.DBBanner(domain.LangEN, domain.StateOK, env, env)+"\n"
	if code != exitOK || stdout != wantOut || stderr != wantErr {
		t.Fatalf("%v: code=%d stdout=%q stderr=%q, want stdout=%q stderr=%q", args, code, stdout, stderr, wantOut, wantErr)
	}
}
func assertInitLabel(t *testing.T, owner, env string) {
	t.Helper()
	for _, q := range [][2]string{
		{"SHOW ticket.env_label", env},
		{"SELECT shobj_description(oid, 'pg_database') FROM pg_database WHERE datname = current_database()", "ticket env: " + env},
		{"SELECT set_by FROM ticket.env_meta", "db init"},
	} {
		if got := dbInitQuery(t, owner, q[0]); got != q[1] {
			t.Fatalf("%s = %q, want %q", q[0], got, q[1])
		}
	}
}
func dbInitQuery(t *testing.T, dsn, sql string) string {
	t.Helper()
	d, err := db.Open(context.Background(), db.Config{DSN: dsn})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer d.Close()
	var out string
	if err := d.Pool().QueryRow(context.Background(), sql).Scan(&out); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return out
}
