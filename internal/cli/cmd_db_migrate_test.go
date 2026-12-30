package cli

import (
	"context"
	"net"
	"runtime"
	"strings"
	"testing"
	"time"

	"ticket/internal/domain"
)

func TestDBMigrate(t *testing.T) {
	if dbMigrateTimeout != 60*time.Second {
		t.Fatalf("dbMigrateTimeout = %v", dbMigrateTimeout)
	}
	dbMigrateFailureCases(t)
	dbMigrateDBCases(t)
	t.Cleanup(func() { dbMigrateTimeout = 60 * time.Second })
	dbMigrateTimeout = 300 * time.Millisecond
	t.Run("timeout bounds hanging connect", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		assertMigrateTimesOut(t, "postgres://ticket_owner@"+ln.Addr().String()+"/tickets?sslmode=disable")
	})
	t.Run("timeout bounds hanging migrate", func(t *testing.T) {
		ownerDSN, _, _ := testDB(t)
		cliTestDBHoldMigrateLock(t, ownerDSN)
		assertMigrateTimesOut(t, ownerDSN)
	})
}

func assertMigrateTimesOut(t *testing.T, dsn string) {
	t.Helper()
	start := time.Now()
	code, _, stderr := runDBCapture([]string{"db", "migrate", "--db", dsn}, enEnv())
	if elapsed := time.Since(start); code != 1 || stderr == "" || elapsed > 2*time.Second {
		t.Fatalf("code=%d elapsed=%v stderr=%q", code, elapsed, stderr)
	}
}

func enEnv() map[string]string { return map[string]string{"TICKET_LANG": "en"} }

func assertNoLeak(t *testing.T, out string, secrets ...string) {
	t.Helper()
	for _, s := range secrets {
		if s != "" && strings.Contains(out, s) {
			t.Fatalf("secret leaked: %q in %q", s, out)
		}
	}
}

func runMigrate(t *testing.T, args []string, env map[string]string, code int, stdout, stderr string) string {
	t.Helper()
	gotCode, gotStdout, gotErr := runDBCapture(args, env)
	if gotCode != code || gotStdout != stdout || gotErr != stderr {
		t.Fatalf("%v: code=%d stdout=%q stderr=%q, want code=%d stdout=%q stderr=%q", args, gotCode, gotStdout, gotErr, code, stdout, stderr)
	}
	return gotErr
}

func dbMigrateFailureCases(t *testing.T) {
	en, cfgErr := domain.LangEN, domain.DBConfigError(domain.LangEN)+"\n"
	t.Run("help after subcommand", func(t *testing.T) {
		runMigrate(t, []string{"db", "migrate", "-h"}, enEnv(), 0, domain.DBUsage(en)+"\n", "")
	})
	t.Run("unreachable explicit address hides secrets", func(t *testing.T) {
		dsn := "postgres://ticket_app@127.0.0.1:1/tickets?sslmode=disable"
		env := map[string]string{"TICKET_LANG": "en", "TICKETS_DB_PASSWORD": "envpw"}
		code, stdout, stderr := runDBCapture([]string{"db", "migrate", "--db", dsn}, env)
		if code != 1 || stdout != "" || stderr == "" || stderr == cfgErr {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		assertNoLeak(t, stderr, "envpw", dsn)
	})
	t.Run("broken config", func(t *testing.T) {
		broken := writeConfig(t, `{"db_password":"filepw","bad":1}`, 0o600)
		assertNoLeak(t, runMigrate(t, []string{"db", "migrate", "--config", broken}, enEnv(), 1, "", cfgErr), "filepw")
	})
	t.Run("password in db flag rejected", func(t *testing.T) {
		pw := "flagpw"
		dsn := "postgres://u:" + pw + "@127.0.0.1:55432/tickets?sslmode=disable"
		assertNoLeak(t, runMigrate(t, []string{"db", "migrate", "--db", dsn}, enEnv(), 1, "", cfgErr), pw)
	})
	t.Run("open config 0644 rejected", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("POSIX mode bits are not checked on Windows")
		}
		open := writeConfig(t, `{"db":"postgres://ticket_app@127.0.0.1:55432/tickets?sslmode=disable"}`, 0o644)
		runMigrate(t, []string{"db", "migrate", "--config", open}, enEnv(), 1, "", cfgErr)
	})
}

func dbMigrateDBCases(t *testing.T) {
	en := domain.LangEN
	want := domain.DBSchemaVersion(en, 3) + "\n"
	banner := domain.DBBanner(en, domain.StateLabelNotSet, "", "") + "\n"
	noConns := "DO $$ BEGIN IF EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid()) THEN RAISE EXCEPTION 'connection remains'; END IF; END $$"
	t.Run("success owner dsn and idempotent repeat", func(t *testing.T) {
		ownerDSN, _, _ := testDB(t)
		for i := 0; i < 2; i++ {
			assertNoLeak(t, runMigrate(t, []string{"db", "migrate", "--db", ownerDSN}, enEnv(), 0, want, banner), ownerDSN)
		}
		if err := cliTestDBAdminExec(context.Background(), ownerDSN, noConns); err != nil {
			t.Fatalf("connections remain after run: %v", err)
		}
	})
	t.Run("leading db flag and config after subcommand work", func(t *testing.T) {
		ownerDSN, _, _ := testDB(t)
		runMigrate(t, []string{"--db", ownerDSN, "db", "migrate"}, enEnv(), 0, want, banner)
		cfg := writeConfig(t, `{"db":"`+ownerDSN+`"}`, 0o600)
		assertNoLeak(t, runMigrate(t, []string{"db", "migrate", "--config", cfg}, enEnv(), 0, want, banner), ownerDSN)
	})
	t.Run("ticket_app refused after owner migrate", func(t *testing.T) {
		ownerDSN, appDSN, _ := testDB(t)
		runMigrate(t, []string{"db", "migrate", "--db", ownerDSN}, enEnv(), 0, want, banner)
		env := map[string]string{"TICKET_LANG": "en", "TICKETS_DB_PASSWORD": "apppw"}
		stderr := runMigrate(t, []string{"db", "migrate", "--db", appDSN}, env, 1, "", domain.DBMigrateNeedsOwner(en)+"\n")
		assertNoLeak(t, stderr, appDSN, ownerDSN, "apppw")
	})
}
