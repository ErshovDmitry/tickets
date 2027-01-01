package cli

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"ticket/internal/db"
	"ticket/internal/domain"
)

const (
	initGuardBannerErr = "banner reconnect failed"
	initGuardLabelErr  = "label write denied"
)

func TestDBInitGuard(t *testing.T) {
	t.Run("invalid env opens no connection", initGuardNoConnect)
	t.Run("apply error fails fast without a database", initGuardApplyErrorFailsFast)
	t.Run("prod any source", initGuardProdAnySource)
	t.Run("label read error refuses", initGuardLabelReadErrorRefuses)
	t.Run("read-only commands work on PROD", initGuardReadOnlyOnProd)
	t.Run("schema exists without --reset", initGuardSchemaExistsNeedsReset)
	t.Run("reset recreates schema", initGuardResetRecreatesSchema)
	t.Run("reset on a fresh base", initGuardResetOnFreshBase)
	t.Run("env PROD on a non-PROD base is allowed", initGuardEnvProdOnNonProdBase)
	t.Run("reset flag parsing", initGuardResetFlagParsing)
	t.Run("set_by comes from the --as flag", initGuardSetBy)
	t.Run("pools closed after success and refusal", initGuardPoolsClosed)
	t.Run("banner failure prints no banner", initGuardBannerFailure)
	t.Run("timeout bounds hanging migrate", initGuardTimeout)
	t.Run("label write failure keeps migrations", initGuardLabelWriteFailure)
}

func initGuardNoConnect(t *testing.T) {
	ln, accepted, stop := initGuardListen(t)
	dsn := "postgres://ticket_owner@" + ln.Addr().String() + "/tickets?sslmode=disable"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--env", "BAD"}, domain.DBEnvInvalid(domain.LangEN, "BAD") + "\n"},
		{[]string{"--env="}, "ticket: flag --env requires a non-empty value\n"},
	} {
		initGuardExpectStderr(t, dsn, tc.args, tc.want)
	}
	stop()
	if got := accepted.Load(); got != 0 {
		t.Fatalf("accepted connections = %d, want 0", got)
	}
}

func initGuardListen(t *testing.T) (net.Listener, *atomic.Int64, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	accepted := new(atomic.Int64)
	done := make(chan struct{})
	go initGuardAccept(ln, accepted, done)
	return ln, accepted, func() { _ = ln.Close(); <-done }
}

func initGuardAccept(ln net.Listener, accepted *atomic.Int64, done chan struct{}) {
	defer close(done)
	for {
		if _, err := ln.Accept(); err != nil {
			return
		}
		accepted.Add(1)
	}
}

func initGuardApplyErrorFailsFast(t *testing.T) {
	if dbInitTimeout != 60*time.Second {
		t.Fatalf("dbInitTimeout = %v, want 60s", dbInitTimeout)
	}
	ln, _, stop := initGuardListen(t)
	orig := dbInitTimeout
	t.Cleanup(func() { dbInitTimeout = orig })
	dbInitTimeout = 200 * time.Millisecond
	start := time.Now()
	code, _, _ := runInit(t, "--db", "postgres://ticket_owner@"+ln.Addr().String()+"/tickets?sslmode=disable")
	elapsed := time.Since(start)
	stop()
	if code != exitError || elapsed > guardMaxElapsed {
		t.Fatalf("apply error: code=%d elapsed=%v", code, elapsed)
	}
}

func initGuardExpectStderr(t *testing.T, dsn string, args []string, want string) {
	t.Helper()
	code, stdout, stderr := runInit(t, append(args, "--db", dsn)...)
	if code != exitError || stdout != "" || stderr != want {
		t.Fatalf("%v: code=%d stdout=%q stderr=%q, want stderr=%q", args, code, stdout, stderr, want)
	}
}

func initGuardSetBy(t *testing.T) {
	owner, _, _ := testDB(t)
	initGuardRunOK(t, owner, []string{"--as", "alice"}, enEnv())
	initGuardAssertSetBy(t, owner, "alice")
	initGuardRunOK(t, owner, []string{"--reset"}, map[string]string{"TICKET_LANG": "en", "TICKETS_AS": "envlogin"})
	initGuardAssertSetBy(t, owner, "db init")
}

func initGuardPoolsClosed(t *testing.T) {
	owner, _, _ := testDB(t)
	initGuardRunOK(t, owner, nil, enEnv())
	cliTestDBExpectNoConns(t, owner)
	initGuardExec(t, owner, "UPDATE ticket.env_meta SET label = 'PROD'")
	initGuardExpectProdRefusal(t, owner)
	cliTestDBExpectNoConns(t, owner)
}

func initGuardBannerFailure(t *testing.T) {
	owner, _, _ := testDB(t)
	initGuardRunOK(t, owner, nil, enEnv())
	t.Cleanup(func() { dbInitBannerFn = bannerStatus })
	dbInitBannerFn = func(context.Context, dbOpts) (db.EnvStatus, error) {
		return db.EnvStatus{}, errors.New(initGuardBannerErr)
	}
	code, stdout, stderr := runInit(t, "--db", owner, "--reset")
	if code != exitError || stdout != "" || stderr != initGuardBannerErr+"\n" {
		t.Fatalf("banner failure: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	assertNoLeak(t, stderr, owner)
	initGuardAssertLabels(t, owner, "TEST", "TEST")
}

func initGuardTimeout(t *testing.T) {
	owner, _, _ := testDB(t)
	conn := initGuardHoldMigrateLock(t, owner)
	orig := dbInitTimeout
	t.Cleanup(func() { dbInitTimeout = orig })
	dbInitTimeout = 300 * time.Millisecond
	start := time.Now()
	code, stdout, stderr := guardRunBounded(t, []string{"db", "init", "--db", owner}, guardRunLimit)
	elapsed := time.Since(start)
	initGuardReleaseLock(t, conn)
	if code != exitError || stdout != "" || stderr == "" || elapsed > guardMaxElapsed {
		t.Fatalf("timeout: code=%d elapsed=%v stdout=%q stderr=%q", code, elapsed, stdout, stderr)
	}
	initGuardAssertLockFree(t, owner)
}

func initGuardLabelWriteFailure(t *testing.T) {
	owner, _, _ := testDB(t)
	initGuardRunMigrate(t, owner)
	t.Cleanup(func() { dbInitWriteLabelFn = dbInitWriteLabel })
	dbInitWriteLabelFn = func(context.Context, *db.DB, string, string) error {
		return errors.New(initGuardLabelErr)
	}
	code, stdout, stderr := runInit(t, "--db", owner, "--reset")
	if code != exitError || stdout != "" || stderr == "" {
		t.Fatalf("label write failure: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got := dbInitQuery(t, owner, "SELECT max(version)::text FROM ticket.schema_migrations"); got != "3" {
		t.Fatalf("schema version = %s, want 3", got)
	}
	initGuardAssertLabels(t, owner, "<none>", "<none>")
	initGuardAssertNoComment(t, owner)
}

func initGuardRunOK(t *testing.T, dsn string, args []string, env map[string]string) {
	t.Helper()
	code, stdout, stderr := runDBCapture(append([]string{"db", "init", "--db", dsn}, args...), env)
	if code != exitOK || stdout == "" {
		t.Fatalf("init %v: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
	}
}

func initGuardRunMigrate(t *testing.T, dsn string) {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, db.Config{DSN: dsn, ConnectTimeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer d.Close()
	if _, err := db.Migrate(ctx, d); err != nil {
		t.Fatalf("migrate: %v", err)
	}
}

func initGuardExpectProdRefusal(t *testing.T, dsn string) {
	t.Helper()
	code, stdout, stderr := runInit(t, "--db", dsn)
	want := domain.DBInitProdRefused(domain.LangEN) + "\n"
	if code != exitError || stdout != "" || stderr != want {
		t.Fatalf("PROD guard: code=%d stdout=%q stderr=%q, want stderr=%q", code, stdout, stderr, want)
	}
}

func initGuardExpectNeedsReset(t *testing.T, dsn string) {
	t.Helper()
	code, stdout, stderr := runInit(t, "--db", dsn)
	want := domain.DBInitNeedsReset(domain.LangEN) + "\n"
	if code != exitError || stdout != "" || stderr != want {
		t.Fatalf("reset guard: code=%d stdout=%q stderr=%q, want stderr=%q", code, stdout, stderr, want)
	}
}

func initGuardAssertLabels(t *testing.T, dsn, row, param string) {
	t.Helper()
	gotRow := dbInitQuery(t, dsn, "SELECT coalesce((SELECT label FROM ticket.env_meta WHERE id), '<none>')")
	gotParam := dbInitQuery(t, dsn, "SELECT coalesce(current_setting('ticket.env_label', true), '<none>')")
	if gotRow != row || gotParam != param {
		t.Fatalf("labels = row %q param %q, want row %q param %q", gotRow, gotParam, row, param)
	}
}

func initGuardAssertSetBy(t *testing.T, dsn, want string) {
	t.Helper()
	if got := dbInitQuery(t, dsn, "SELECT set_by FROM ticket.env_meta"); got != want {
		t.Fatalf("set_by = %q, want %q", got, want)
	}
}

func initGuardAssertNoComment(t *testing.T, dsn string) {
	t.Helper()
	sql := "SELECT coalesce(shobj_description(oid, 'pg_database'), '<none>') FROM pg_database WHERE datname = current_database()"
	if got := dbInitQuery(t, dsn, sql); got != "<none>" {
		t.Fatalf("database comment = %q, want <none>", got)
	}
}

func initGuardSetParam(t *testing.T, dsn, label string) {
	t.Helper()
	name := pgx.Identifier{dbInitQuery(t, dsn, "SELECT current_database()")}.Sanitize()
	initGuardExec(t, dsn, "ALTER DATABASE "+name+" SET ticket.env_label = '"+label+"'")
}

func initGuardExec(t *testing.T, dsn, sql string) {
	t.Helper()
	if err := cliTestDBAdminExec(context.Background(), dsn, sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func initGuardHoldMigrateLock(t *testing.T, dsn string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatalf("lock connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	if _, err := conn.Exec(context.Background(), "SELECT pg_advisory_lock(hashtext('ticket:db:migrate'))"); err != nil {
		t.Fatalf("lock: %v", err)
	}
	return conn
}

func initGuardReleaseLock(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	if _, err := conn.Exec(context.Background(), "SELECT pg_advisory_unlock(hashtext('ticket:db:migrate'))"); err != nil {
		t.Fatalf("release lock: %v", err)
	}
}

func initGuardAssertLockFree(t *testing.T, dsn string) {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatalf("probe connect: %v", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	var free bool
	if err := conn.QueryRow(context.Background(), "SELECT pg_try_advisory_lock(hashtext('ticket:db:migrate'))").Scan(&free); err != nil {
		t.Fatalf("probe lock: %v", err)
	}
	if !free {
		t.Fatal("advisory lock still held after db init returned")
	}
}
