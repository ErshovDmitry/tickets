package db

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
)

const acceptanceSecret = "hunter2"

var acceptanceLogins atomic.Uint64

func requireAcceptanceEnv(t *testing.T) {
	t.Helper()
	if os.Getenv(testDBAllowEnv) != "1" || os.Getenv(testDBDSNEnv) == "" {
		t.Skip("acceptance tests need " + testDBAllowEnv + "=1 and an owner DSN in " + testDBDSNEnv)
	}
}

func acceptanceLogin(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, os.Getpid(), acceptanceLogins.Add(1))
}

func acceptanceExec(t *testing.T, ctx context.Context, d *DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Pool().Exec(ctx, sql, args...); err != nil {
		t.Fatalf("exec: %s", MaskError(err))
	}
}

func acceptanceWriteLabel(t *testing.T, d *DB, label string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testDBTimeout)
	defer cancel()
	tx := beginTx(t, ctx, d.Pool(), "acceptance label")
	defer rollbackQuietly(ctx, tx)
	name := scanString(t, ctx, tx, "SELECT current_database()")
	if err := WriteEnvLabel(ctx, tx, label, name, "acceptance"); err != nil {
		t.Fatalf("WriteEnvLabel(%s): %s", label, MaskError(err))
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit label %s: %s", label, MaskError(err))
	}
}

func acceptanceRequireState(t *testing.T, ctx context.Context, dsn string, want LabelState) {
	t.Helper()
	d := openTestDB(t, dsn)
	requireState(t, ctx, d.Pool(), want)
	tx := beginTx(t, ctx, d.Pool(), "acceptance label state")
	defer rollbackQuietly(ctx, tx)
	requireWritable(t, ctx, tx, want)
}

func acceptanceCleanup(t *testing.T, d *DB, logins ...string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), testDBTimeout)
		defer cancel()
		acceptanceExec(t, ctx, d, "DELETE FROM ticket.tickets WHERE owner_user_id IN (SELECT id FROM ticket.users WHERE login = ANY($1))", logins)
		acceptanceExec(t, ctx, d, "DELETE FROM ticket.users WHERE login = ANY($1)", logins)
	})
}
