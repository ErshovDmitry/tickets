package cli

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"ticket/internal/db"
	"ticket/internal/domain"
)

const (
	guardLockEnvMetaSQL = "BEGIN; LOCK TABLE ticket.env_meta IN ACCESS EXCLUSIVE MODE"
	guardLockVersionSQL = "BEGIN; LOCK TABLE ticket.schema_migrations IN ACCESS EXCLUSIVE MODE"
	guardNoConnsSQL     = "DO $$ BEGIN IF EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid()) THEN RAISE EXCEPTION 'connection remains'; END IF; END $$"
	guardRunLimit       = 5 * time.Second
	guardMaxElapsed     = 2 * time.Second
)

func TestDBStatusGuard(t *testing.T) {
	t.Run("read timeout bounds", guardReadTimeoutBounds)
	t.Run("status error prints only the error", guardStatusErrorOnly)
	t.Run("ping label error prints only the error", guardPingLabelErrorOnly)
	t.Run("ping reads the label", guardPingReadsLabel)
	t.Run("pools closed after success", guardPoolsClosed)
	t.Run("status version read times out", guardStatusVersionTimeout)
	t.Run("migrate banner read times out", guardMigrateBannerTimeout)
	t.Run("status leaves cwd untouched", guardStatusNoFiles)
}

func guardReadTimeoutBounds(t *testing.T) {
	for in, want := range map[time.Duration]time.Duration{
		-time.Second:                     5 * time.Second,
		0:                                5 * time.Second,
		300 * time.Millisecond:           300 * time.Millisecond,
		10 * time.Second:                 10 * time.Second,
		10*time.Second + time.Nanosecond: 10 * time.Second,
	} {
		if got := dbReadTimeout(db.Config{ConnectTimeout: in}); got != want {
			t.Fatalf("dbReadTimeout(%v) = %v, want %v", in, got, want)
		}
	}
}

func guardStatusErrorOnly(t *testing.T) {
	code, stdout, stderr := runDBCapture([]string{"db", "status", "--db", unreachableDSN}, enEnv())
	assertGuardOnlyError(t, code, stdout, stderr)
	assertNoLeak(t, stderr, unreachableDSN)

	owner, _, _ := testDB(t)
	migrateAndLabel(t, owner)
	guardHoldLock(t, owner, guardLockEnvMetaSQL)
	code, stdout, stderr = guardRunBounded(t, []string{"db", "status", "--config", guardTimeoutConfig(t, owner)}, guardRunLimit)
	assertGuardOnlyError(t, code, stdout, stderr)
	assertNoLeak(t, stderr, owner)
}

func guardPingLabelErrorOnly(t *testing.T) {
	owner, _, _ := testDB(t)
	migrateAndLabel(t, owner)
	guardHoldLock(t, owner, guardLockEnvMetaSQL)
	code, stdout, stderr := guardRunBounded(t, []string{"db", "ping", "--config", guardTimeoutConfig(t, owner)}, guardRunLimit)
	assertGuardOnlyError(t, code, stdout, stderr)
	assertNoLeak(t, stderr, owner)
}

func guardPingReadsLabel(t *testing.T) {
	owner, _, _ := testDB(t)
	migrateAndLabel(t, owner)
	code, stdout, stderr := runDBCapture([]string{"db", "ping", "--db", owner}, enEnv())
	wantErr := domain.DBBanner(domain.LangEN, domain.StateOK, "TEST", "TEST") + "\n"
	if code != exitOK || stdout != domain.DBPingOK(domain.LangEN)+"\n" || stderr != wantErr {
		t.Fatalf("code=%d stdout=%q stderr=%q, want stderr=%q", code, stdout, stderr, wantErr)
	}
}

func guardPoolsClosed(t *testing.T) {
	owner, _, _ := testDB(t)
	migrateAndLabel(t, owner)
	for _, sub := range []string{"status", "ping"} {
		if code, _, stderr := runDBCapture([]string{"db", sub, "--db", owner}, enEnv()); code != exitOK {
			t.Fatalf("%s: code=%d stderr=%q", sub, code, stderr)
		}
		cliTestDBExpectNoConns(t, owner)
	}
}

func guardStatusVersionTimeout(t *testing.T) {
	owner, _, _ := testDB(t)
	migrateAndLabel(t, owner)
	conn := guardHoldLock(t, owner, guardLockVersionSQL)
	start := time.Now()
	code, stdout, stderr := guardRunBounded(t, []string{"db", "status", "--config", guardTimeoutConfig(t, owner)}, guardRunLimit)
	elapsed := time.Since(start)
	releaseGuardLock(t, conn)
	assertGuardFailsFast(t, code, stdout, stderr, elapsed)
	assertNoLeak(t, stderr, owner)
	if code, _, stderr := runDBCapture([]string{"db", "status", "--db", owner}, enEnv()); code != exitOK {
		t.Fatalf("lock still held: code=%d stderr=%q", code, stderr)
	}
}

func guardMigrateBannerTimeout(t *testing.T) {
	owner, _, _ := testDB(t)
	migrateAndLabel(t, owner)
	conn := guardHoldLock(t, owner, guardLockEnvMetaSQL)
	start := time.Now()
	code, stdout, stderr := guardRunBounded(t, []string{"db", "migrate", "--config", guardTimeoutConfig(t, owner)}, guardRunLimit)
	elapsed := time.Since(start)
	releaseGuardLock(t, conn)
	assertGuardFailsFast(t, code, stdout, stderr, elapsed)
	assertGuardOnlyError(t, code, stdout, stderr)
	assertNoLeak(t, stderr, owner)
}

func guardStatusNoFiles(t *testing.T) {
	owner, _, _ := testDB(t)
	work := t.TempDir()
	t.Chdir(work)
	if code, _, stderr := runDBCapture([]string{"db", "status", "--db", owner}, enEnv()); code != exitOK {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	if entries, err := os.ReadDir(work); err != nil || len(entries) != 0 {
		t.Fatalf("files created in cwd: %v err=%v", entries, err)
	}
}

func guardTimeoutConfig(t *testing.T, dsn string) string {
	t.Helper()
	return writeConfig(t, `{"db":"`+dsn+`","connect_timeout":"300ms"}`, 0o600)
}

func guardHoldLock(t *testing.T, dsn, sql string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatalf("lock connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	if _, err := conn.Exec(context.Background(), sql); err != nil {
		t.Fatalf("lock: %v", err)
	}
	return conn
}

func releaseGuardLock(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	if _, err := conn.Exec(context.Background(), "ROLLBACK"); err != nil {
		t.Fatalf("release lock: %v", err)
	}
}

func guardRunBounded(t *testing.T, args []string, limit time.Duration) (int, string, string) {
	t.Helper()
	type result struct {
		code           int
		stdout, stderr string
	}
	done := make(chan result, 1)
	go func() {
		code, stdout, stderr := runDBCapture(args, enEnv())
		done <- result{code: code, stdout: stdout, stderr: stderr}
	}()
	select {
	case r := <-done:
		return r.code, r.stdout, r.stderr
	case <-time.After(limit):
		t.Fatalf("command did not finish within %v: %v", limit, args)
		return 0, "", ""
	}
}

func assertGuardOnlyError(t *testing.T, code int, stdout, stderr string) {
	t.Helper()
	banner := domain.DBBanner(domain.LangEN, domain.StateLabelNotSet, "", "") + "\n"
	if code != exitError || stdout != "" || strings.Count(stderr, "\n") != 1 || strings.Contains(stderr, banner) {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func assertGuardFailsFast(t *testing.T, code int, stdout, stderr string, elapsed time.Duration) {
	t.Helper()
	if code != exitError || stdout != "" || stderr == "" || elapsed > guardMaxElapsed {
		t.Fatalf("code=%d elapsed=%v stdout=%q stderr=%q", code, elapsed, stdout, stderr)
	}
}

func cliTestDBExpectNoConns(t *testing.T, dsn string) {
	t.Helper()
	if err := cliTestDBAdminExec(context.Background(), dsn, guardNoConnsSQL); err != nil {
		t.Fatalf("connections remain after run: %v", err)
	}
}
