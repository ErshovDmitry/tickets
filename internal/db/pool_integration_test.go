package db

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const poolTestTimeout = 5 * time.Second

type rowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

type execer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func poolTestContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), poolTestTimeout)
	t.Cleanup(cancel)
	return ctx
}

func openPoolDB(t *testing.T, ownerDSN string, maxConns int32) *DB {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testDBTimeout)
	defer cancel()
	d, err := Open(ctx, Config{DSN: ownerDSN, MaxConns: maxConns, ConnectTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("open pool: %s", MaskError(err, DSNPassword(ownerDSN)))
	}
	t.Cleanup(d.Close)
	return d
}

func requireSetting(t *testing.T, ctx context.Context, q rowQuerier, expr string) string {
	t.Helper()
	var val *string
	if err := q.QueryRow(ctx, "SELECT "+expr).Scan(&val); err != nil {
		t.Fatalf("query %s: %v", expr, err)
	}
	if val == nil {
		return ""
	}
	return *val
}

func requireSettingValue(t *testing.T, ctx context.Context, q rowQuerier, expr, want string) {
	t.Helper()
	if got := requireSetting(t, ctx, q, expr); got != want {
		t.Fatalf("%s=%q, want %q", expr, got, want)
	}
}

func requireGUCsReset(t *testing.T, ctx context.Context, q rowQuerier) {
	t.Helper()
	requireSettingValue(t, ctx, q, "current_setting('app.user_id', true)", "")
	requireSettingValue(t, ctx, q, "current_setting('app.user_role', true)", "")
	requireSettingValue(t, ctx, q, "current_setting('statement_timeout')", "0")
	requireSettingValue(t, ctx, q, "current_setting('lock_timeout')", "0")
}

func acquireConn(t *testing.T, ctx context.Context, pool *pgxpool.Pool, label string) *pgxpool.Conn {
	t.Helper()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("%s: %v", label, err)
	}
	return conn
}

func execOK(t *testing.T, ctx context.Context, q execer, sql string) {
	t.Helper()
	if _, err := q.Exec(ctx, sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func requireResetAfterAcquire(t *testing.T, ctx context.Context, pool *pgxpool.Pool, label string) {
	t.Helper()
	conn := acquireConn(t, ctx, pool, label)
	defer conn.Release()
	requireGUCsReset(t, ctx, conn)
}

func TestPoolTx(t *testing.T) {
	ownerDSN, _ := testDB(t)
	d := openPoolDB(t, ownerDSN, 2)
	ctx := poolTestContext(t)
	p := Principal{ID: 42, Role: "observer"}
	if err := d.Tx(ctx, p, func(tx pgx.Tx) error {
		requireTxSettings(t, ctx, tx, p)
		return nil
	}); err != nil {
		t.Fatalf("commit tx: %v", err)
	}
	requireResetAfterAcquire(t, ctx, d.Pool(), "acquire after commit")

	boom := errors.New("rollback probe")
	if err := d.Tx(ctx, p, func(pgx.Tx) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("rollback tx err=%v, want boom", err)
	}
	requireResetAfterAcquire(t, ctx, d.Pool(), "acquire after rollback")
}

func requireTxSettings(t *testing.T, ctx context.Context, tx pgx.Tx, p Principal) {
	t.Helper()
	requireSettingValue(t, ctx, tx, "current_setting('app.user_id', true)", strconv.FormatInt(p.ID, 10))
	requireSettingValue(t, ctx, tx, "current_setting('app.user_role', true)", p.Role)
	requireSettingValue(t, ctx, tx, "current_setting('statement_timeout')", "30s")
	requireSettingValue(t, ctx, tx, "current_setting('lock_timeout')", "5s")
	requireSettingValue(t, ctx, tx, "current_setting('idle_in_transaction_session_timeout')", "15s")
	requireSettingValue(t, ctx, tx, "1::text", "1")
}

func TestPoolAfterRelease(t *testing.T) {
	ownerDSN, _ := testDB(t)
	d := openPoolDB(t, ownerDSN, 1)
	ctx := poolTestContext(t)
	conn := acquireConn(t, ctx, d.Pool(), "acquire")
	pid := requireSetting(t, ctx, conn, "pg_backend_pid()::text")
	execOK(t, ctx, conn, "SELECT pg_advisory_lock(4242)")
	execOK(t, ctx, conn, "SELECT set_config('app.user_id', 'x', false)")
	requireSettingValue(t, ctx, conn, "current_setting('app.user_id', true)", "x")
	conn.Release()

	conn2 := acquireConn(t, ctx, d.Pool(), "acquire after release")
	defer conn2.Release()
	requireSettingValue(t, ctx, conn2, "pg_backend_pid()::text", pid)
	requireSettingValue(t, ctx, conn2, "current_setting('app.user_id', true)", "")
	requireSettingValue(t, ctx, conn2, "current_setting('statement_timeout')", "0")
	requireAdvisoryFree(t, ctx, ownerDSN)
}

func requireAdvisoryFree(t *testing.T, ctx context.Context, ownerDSN string) {
	t.Helper()
	d2 := openPoolDB(t, ownerDSN, 1)
	conn := acquireConn(t, ctx, d2.Pool(), "acquire d2")
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(4242)").Scan(&locked); err != nil {
		t.Fatalf("try advisory lock: %v", err)
	}
	if !locked {
		t.Fatal("advisory lock 4242 still held after AfterRelease")
	}
	var unlocked bool
	if err := conn.QueryRow(ctx, "SELECT pg_advisory_unlock(4242)").Scan(&unlocked); err != nil {
		t.Fatalf("advisory unlock: %v", err)
	}
	if !unlocked {
		t.Fatal("advisory unlock 4242 returned false")
	}
}

func TestPoolIsolation(t *testing.T) {
	ownerDSN, _ := testDB(t)
	d := openPoolDB(t, ownerDSN, 3)
	ctx := poolTestContext(t)
	tx1 := beginTx(t, ctx, d.Pool(), "begin tx1")
	defer rollbackQuietly(ctx, tx1)
	tx2 := beginTx(t, ctx, d.Pool(), "begin tx2")
	defer rollbackQuietly(ctx, tx2)
	requireIsolation(t, ctx, tx1, tx2)
	requireNoProbeTable(t, ctx, tx1, tx2)
	rollbackStrict(t, ctx, tx1)
	rollbackStrict(t, ctx, tx2)
	requireSettingValue(t, ctx, d.Pool(), "(to_regclass('public.iso_probe') IS NULL)::text", "true")
}

func beginTx(t *testing.T, ctx context.Context, pool *pgxpool.Pool, label string) pgx.Tx {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("%s: %v", label, err)
	}
	return tx
}

func rollbackQuietly(ctx context.Context, tx pgx.Tx) {
	_ = tx.Rollback(ctx)
}

func rollbackStrict(t *testing.T, ctx context.Context, tx pgx.Tx) {
	t.Helper()
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		t.Fatalf("rollback: %v", err)
	}
}

func requireIsolation(t *testing.T, ctx context.Context, tx1, tx2 pgx.Tx) {
	t.Helper()
	execOK(t, ctx, tx1, "SELECT set_config('app.user_id', 'iso', true)")
	pid1 := requireSetting(t, ctx, tx1, "pg_backend_pid()::text")
	pid2 := requireSetting(t, ctx, tx2, "pg_backend_pid()::text")
	if pid1 == pid2 {
		t.Fatalf("transactions share backend pid %s", pid1)
	}
	requireSettingValue(t, ctx, tx1, "current_setting('app.user_id', true)", "iso")
	if got := requireSetting(t, ctx, tx2, "current_setting('app.user_id', true)"); got == "iso" {
		t.Fatalf("tx2 sees tx1 app.user_id=%q", got)
	}
}

func requireNoProbeTable(t *testing.T, ctx context.Context, tx1, tx2 pgx.Tx) {
	t.Helper()
	execOK(t, ctx, tx1, "CREATE TABLE public.iso_probe (x int)")
	requireSettingValue(t, ctx, tx2, "(to_regclass('public.iso_probe') IS NULL)::text", "true")
}

func TestPoolMaxConns(t *testing.T) {
	ownerDSN, _ := testDB(t)
	d := openPoolDB(t, ownerDSN, 2)
	ctx := poolTestContext(t)
	conn1 := acquireConn(t, ctx, d.Pool(), "acquire conn1")
	defer conn1.Release()
	conn2 := acquireConn(t, ctx, d.Pool(), "acquire conn2")
	defer conn2.Release()

	requireThirdAcquireBlocked(t, ctx, d.Pool())
	if stat := d.Pool().Stat(); stat.TotalConns() > 2 {
		t.Fatalf("TotalConns=%d exceeds MaxConns=2", stat.TotalConns())
	}
	conn1.Release()
	acquireConn(t, ctx, d.Pool(), "acquire after release").Release()
}

func requireThirdAcquireBlocked(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	shortCtx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
	defer cancel()
	third, err := pool.Acquire(shortCtx)
	if err == nil {
		third.Release()
		t.Fatal("third acquire succeeded beyond MaxConns=2")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("third acquire err=%v, want context deadline exceeded", err)
	}
}
