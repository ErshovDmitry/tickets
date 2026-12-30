package db

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
)

var labelStates = map[EnvStatus]LabelState{
	{"PROD", "PROD", true, true}: LabelOK,
	{"PROD", "", true, false}:    LabelMissingParam,
	{"", "PROD", false, true}:    LabelMissingRow,
	{"PROD", "TEST", true, true}: LabelMismatch,
	{}:                           LabelAllMissing,
}

func TestLabelValid(t *testing.T) {
	for in, want := range map[string]bool{"PROD": true, "TEST": true, "prod": false, " prod ": false, "PRODUCTION": false, "": false} {
		if ValidLabel(in) != want {
			t.Fatalf("ValidLabel(%q)=%v, want %v", in, !want, want)
		}
	}
}

func TestLabelState(t *testing.T) {
	for status, want := range labelStates {
		if got := status.State(); got != want {
			t.Fatalf("State(%+v)=%s, want %s", status, got, want)
		}
	}
}

func TestReadEnvLabel(t *testing.T) {
	ownerDSN, _ := testDB(t)
	d := openTestDB(t, ownerDSN)
	ctx := testContext(t)
	tx := beginTx(t, ctx, d.Pool(), "clean db")
	defer rollbackQuietly(ctx, tx)
	st, err := ReadEnvLabel(ctx, tx)
	if err != nil || st != (EnvStatus{}) {
		t.Fatalf("clean db status=%+v err=%v, want empty", st, err)
	}
	requireUsableTx(t, ctx, tx)
	requireWritable(t, ctx, tx, LabelAllMissing)
	if v, err := CurrentVersion(ctx, d); err != nil || v != 0 {
		t.Fatalf("CurrentVersion=%d err=%v, want 0", v, err)
	}
	mustMigrate(t, ctx, d, ownerDSN)
	requireState(t, ctx, d.Pool(), LabelAllMissing)
}

func TestWriteEnvLabel(t *testing.T) {
	d, ownerDSN := migratedTestDB(t)
	ctx := testContext(t)
	conn := acquireConn(t, ctx, d.Pool(), "write label")
	defer conn.Release()
	writeLabelTx(t, ctx, conn, labelTest, nil)
	requireState(t, ctx, conn, LabelMissingParam)
	requireLabel(t, ctx, openTestDB(t, ownerDSN), labelTest)
	writeLabelTx(t, ctx, d.Pool(), labelProd, nil)
	fresh := openTestDB(t, ownerDSN)
	requireLabel(t, ctx, fresh, labelProd)
	requireEq(t, queryInt(t, ctx, fresh.Pool(), "SELECT count(*) FROM ticket.env_meta"), int64(1), "env_meta rows")
	writeLabelTx(t, ctx, d.Pool(), "prod", ErrLabelInvalid)
}

func TestCheckWritable(t *testing.T) {
	t.Cleanup(func() { readEnvLabelFn = ReadEnvLabel })
	for status, want := range labelStates {
		readEnvLabelFn = func(context.Context, Queryer) (EnvStatus, error) { return status, nil }
		requireWritable(t, context.Background(), nil, want)
	}
	readEnvLabelFn = ReadEnvLabel
	for _, want := range []LabelState{LabelAllMissing, LabelMissingParam, LabelMissingRow, LabelMismatch, LabelOK} {
		d, ctx := stateDB(t, want)
		tx := beginTx(t, ctx, d.Pool(), "check writable")
		requireState(t, ctx, tx, want)
		requireWritable(t, ctx, tx, want)
		rollbackQuietly(ctx, tx)
	}
}

func stateDB(t *testing.T, want LabelState) (*DB, context.Context) {
	t.Helper()
	ownerDSN, _ := testDB(t)
	ctx := testContext(t)
	d := openTestDB(t, ownerDSN)
	if want == LabelAllMissing {
		return d, ctx
	}
	mustMigrate(t, ctx, d, ownerDSN)
	writeLabelTx(t, ctx, d.Pool(), labelTest, nil)
	switch want {
	case LabelMissingParam:
		execOK(t, ctx, d.Pool(), "DO $$ BEGIN EXECUTE format('ALTER DATABASE %I RESET ticket.env_label', current_database()); END $$")
	case LabelMissingRow:
		execOK(t, ctx, d.Pool(), "DELETE FROM ticket.env_meta")
	case LabelMismatch:
		execOK(t, ctx, d.Pool(), "UPDATE ticket.env_meta SET label = 'PROD'")
	}
	d.Close()
	return openTestDB(t, ownerDSN), ctx
}

func requireState(t *testing.T, ctx context.Context, q Queryer, want LabelState) {
	t.Helper()
	st, err := ReadEnvLabel(ctx, q)
	if err != nil || st.State() != want {
		t.Fatalf("ReadEnvLabel state=%+v err=%v, want %s", st, err, want)
	}
}

func requireUsableTx(t *testing.T, ctx context.Context, tx pgx.Tx) {
	t.Helper()
	var one int
	if err := tx.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil || one != 1 {
		t.Fatalf("transaction unusable after read: %v", err)
	}
}

func scanString(t *testing.T, ctx context.Context, q Queryer, sql string) string {
	t.Helper()
	var s string
	if err := q.QueryRow(ctx, sql).Scan(&s); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return s
}

func writeLabelTx(t *testing.T, ctx context.Context, c dbConn, label string, want error) {
	t.Helper()
	tx, err := c.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer rollbackQuietly(ctx, tx)
	name := scanString(t, ctx, tx, "SELECT current_database()")
	if err := WriteEnvLabel(ctx, tx, label, name, "test"); !errors.Is(err, want) {
		t.Fatalf("WriteEnvLabel(%q)=%v, want %v", label, err, want)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit label: %v", err)
	}
}

func requireLabel(t *testing.T, ctx context.Context, d *DB, want string) {
	t.Helper()
	q := d.Pool()
	param := scanString(t, ctx, q, "SHOW ticket.env_label")
	row := scanString(t, ctx, q, "SELECT label FROM ticket.env_meta WHERE id")
	comment := scanString(t, ctx, q, "SELECT shobj_description(oid,'pg_database') FROM pg_database WHERE datname = current_database()")
	if param != want || row != want || comment != "ticket env: "+want {
		t.Fatalf("param=%q row=%q comment=%q, want %q", param, row, comment, want)
	}
}

func requireWritable(t *testing.T, ctx context.Context, tx pgx.Tx, want LabelState) {
	t.Helper()
	err := CheckWritable(ctx, tx)
	if want == LabelOK {
		if err != nil {
			t.Fatalf("CheckWritable=%v, want nil", err)
		}
		return
	}
	var le *LabelError
	if !errors.As(err, &le) || le.State != string(want) {
		t.Fatalf("CheckWritable=%v, want *LabelError{%s}", err, want)
	}
}
