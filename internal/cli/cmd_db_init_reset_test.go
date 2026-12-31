package cli

import (
	"strings"
	"testing"

	"ticket/internal/domain"
)

func initGuardProdAnySource(t *testing.T) {
	want := domain.DBInitProdRefused(domain.LangEN) + "\n"
	owner, _, _ := testDB(t)
	initGuardRunOK(t, owner, nil, enEnv())
	for _, tc := range []struct{ row, param string }{{"PROD", "TEST"}, {"TEST", "PROD"}, {"PROD", "PROD"}, {"", "PROD"}} {
		initGuardSetParam(t, owner, tc.param)
		initGuardExec(t, owner, initGuardRowSQL(tc.row))
		before := initGuardSnapshot(t, owner)
		for _, args := range [][]string{nil, {"--env", "PROD"}, {"--env", "TEST"}, {"--reset"}, {"--env", "PROD", "--reset"}} {
			code, stdout, stderr := runInit(t, append([]string{"--db", owner}, args...)...)
			if code != exitError || stdout != "" || stderr != want {
				t.Fatalf("row=%q param=%q %v: code=%d stdout=%q stderr=%q, want stderr=%q", tc.row, tc.param, args, code, stdout, stderr, want)
			}
		}
		if after := initGuardSnapshot(t, owner); after != before {
			t.Fatalf("row=%q param=%q: state changed %q -> %q", tc.row, tc.param, before, after)
		}
	}
}

func initGuardRowSQL(row string) string {
	if row == "" {
		return "DELETE FROM ticket.env_meta"
	}
	return "UPDATE ticket.env_meta SET label = '" + row + "'"
}

func initGuardSnapshot(t *testing.T, dsn string) string {
	t.Helper()
	parts := make([]string, 0, 5)
	for _, sql := range []string{
		"SELECT coalesce(max(version)::text, '<none>') FROM ticket.schema_migrations",
		"SELECT count(*)::text FROM ticket.schema_migrations",
		"SELECT coalesce((SELECT coalesce(label, '<null>') || '|' || coalesce(set_by, '<null>') || '|' || coalesce(set_at::text, '<null>') FROM ticket.env_meta WHERE id), '<none>')",
		"SELECT coalesce(current_setting('ticket.env_label', true), '<none>')",
		"SELECT coalesce(shobj_description(oid, 'pg_database'), '<none>') FROM pg_database WHERE datname = current_database()",
	} {
		parts = append(parts, dbInitQuery(t, dsn, sql))
	}
	return strings.Join(parts, "|")
}

func initGuardLabelReadErrorRefuses(t *testing.T) {
	owner, _, _ := testDB(t)
	initGuardRunOK(t, owner, nil, enEnv())
	version := dbInitQuery(t, owner, "SELECT max(version)::text FROM ticket.schema_migrations")
	param := dbInitQuery(t, owner, "SELECT coalesce(current_setting('ticket.env_label', true), '<none>')")
	initGuardExec(t, owner, "DROP TABLE ticket.env_meta")
	initGuardExec(t, owner, "CREATE TABLE ticket.env_meta(id bool, label_ int)")
	for _, args := range [][]string{nil, {"--reset"}} {
		code, stdout, stderr := runInit(t, append([]string{"--db", owner}, args...)...)
		if code != exitError || stdout != "" || stderr == "" {
			t.Fatalf("%v: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
	if got := dbInitQuery(t, owner, "SELECT max(version)::text FROM ticket.schema_migrations"); got != version {
		t.Fatalf("schema version = %s, want %s", got, version)
	}
	if got := dbInitQuery(t, owner, "SELECT coalesce(current_setting('ticket.env_label', true), '<none>')"); got != param {
		t.Fatalf("parameter = %s, want %s", got, param)
	}
}

func initGuardReadOnlyOnProd(t *testing.T) {
	owner, _, _ := testDB(t)
	initGuardRunOK(t, owner, nil, enEnv())
	for _, tc := range []struct{ row, param string }{{"PROD", "TEST"}, {"TEST", "PROD"}} {
		initGuardSetParam(t, owner, tc.param)
		initGuardExec(t, owner, initGuardRowSQL(tc.row))
		banner := domain.DBBanner(domain.LangEN, domain.StateMismatch, tc.row, tc.param) + "\n"
		initGuardExpectRun(t, "status on PROD", []string{"db", "status", "--db", owner}, acceptanceStatusWant(domain.LangEN, domain.StateMismatch, tc.row, tc.param))
		initGuardExpectRun(t, "ping on PROD", []string{"db", "ping", "--db", owner}, acceptanceRun{code: exitOK, stdout: domain.DBPingOK(domain.LangEN) + "\n", stderr: banner})
	}
}

func initGuardExpectRun(t *testing.T, what string, args []string, want acceptanceRun) {
	t.Helper()
	code, stdout, stderr := runDBCapture(args, enEnv())
	if got := (acceptanceRun{code: code, stdout: stdout, stderr: stderr}); got != want {
		t.Fatalf("%s: got %+v, want %+v", what, got, want)
	}
}

func initGuardSchemaExistsNeedsReset(t *testing.T) {
	owner, _, _ := testDB(t)
	initGuardRunOK(t, owner, nil, enEnv())
	before := initGuardSnapshot(t, owner)
	initGuardExpectNeedsReset(t, owner)
	if after := initGuardSnapshot(t, owner); after != before {
		t.Fatalf("state changed %q -> %q", before, after)
	}
}

func initGuardResetRecreatesSchema(t *testing.T) {
	owner, _, _ := testDB(t)
	initGuardRunOK(t, owner, nil, enEnv())
	initGuardExec(t, owner, "DELETE FROM ticket.env_meta")
	initGuardExec(t, owner, "CREATE TABLE public.init_guard_sentinel(id int)")
	initGuardRunOK(t, owner, []string{"--reset"}, enEnv())
	for _, q := range [][2]string{
		{"SELECT string_agg(version::text, ',' ORDER BY version) FROM ticket.schema_migrations", "1,2,3"},
		{"SELECT count(*)::text FROM ticket.schema_migrations", "3"},
		{"SELECT label FROM ticket.env_meta", "TEST"},
		{"SELECT set_by FROM ticket.env_meta", "db init"},
		{"SELECT count(*)::text FROM pg_roles WHERE rolname = 'ticket_app'", "1"},
		{"SELECT count(*)::text FROM pg_extension WHERE extname = 'pg_trgm'", "1"},
		{"SELECT count(*)::text FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relname = 'init_guard_sentinel'", "1"},
		{"SELECT shobj_description(oid, 'pg_database') FROM pg_database WHERE datname = current_database()", "ticket env: TEST"},
	} {
		if got := dbInitQuery(t, owner, q[0]); got != q[1] {
			t.Fatalf("%s = %q, want %q", q[0], got, q[1])
		}
	}
}

func initGuardResetOnFreshBase(t *testing.T) {
	owner, _, _ := testDB(t)
	initGuardRunOK(t, owner, []string{"--reset"}, enEnv())
	if got := dbInitQuery(t, owner, "SELECT max(version)::text FROM ticket.schema_migrations"); got != "3" {
		t.Fatalf("schema version = %s, want 3", got)
	}
}

func initGuardEnvProdOnNonProdBase(t *testing.T) {
	owner, _, _ := testDB(t)
	initGuardRunOK(t, owner, []string{"--env", "PROD"}, enEnv())
	initGuardAssertLabels(t, owner, "PROD", "PROD")

	initGuardSetParam(t, owner, "TEST")
	initGuardExec(t, owner, initGuardRowSQL("TEST"))
	initGuardExpectNeedsReset(t, owner)
	initGuardRunOK(t, owner, []string{"--env", "PROD", "--reset"}, enEnv())
	initGuardAssertLabels(t, owner, "PROD", "PROD")
}

func initGuardResetFlagParsing(t *testing.T) {
	ln, accepted, stop := initGuardListen(t)
	defer stop()
	dsn := "postgres://ticket_owner@" + ln.Addr().String() + "/tickets?sslmode=disable"
	code, stdout, stderr := runInit(t, "--db", dsn, "--reset=true")
	if code != exitError || stdout != "" || stderr != domain.DBUsage(domain.LangEN)+"\n" {
		t.Fatalf("--reset=true: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = runInit(t, "--db", dsn, "--reset", "--reset")
	if want := "ticket: duplicate flag " + dbInitResetFlag + "\n"; code != exitError || stdout != "" || stderr != want {
		t.Fatalf("duplicate --reset: code=%d stdout=%q stderr=%q, want stderr=%q", code, stdout, stderr, want)
	}
	if got := accepted.Load(); got != 0 {
		t.Fatalf("accepted connections = %d, want 0", got)
	}
}
