package db

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

const leakDSN = "postgres://ticket_owner:hunter2@127.0.0.1:55432/db"

type stubRow struct {
	err  error
	fill func(dest []any)
}

func (r stubRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	r.fill(dest)
	return nil
}

type stubQueryer struct{ rows []stubRow }

func (q *stubQueryer) QueryRow(context.Context, string, ...any) pgx.Row {
	row := q.rows[0]
	q.rows = q.rows[1:]
	return row
}

func labelRows(failAt int, err error) []stubRow {
	param := labelTest
	rows := []stubRow{
		{fill: func(dest []any) { *(dest[0].(*bool)) = true }},
		{fill: func(dest []any) { *(dest[0].(**string)) = &param }},
		{fill: func(dest []any) { *(dest[0].(*string)) = labelTest }},
	}
	if failAt >= 0 {
		rows[failAt] = stubRow{err: err}
	}
	return rows
}

func requireMaskedReadError(t *testing.T, name string, q Queryer) {
	t.Helper()
	st, err := ReadEnvLabel(context.Background(), q)
	if err == nil || st != (EnvStatus{}) {
		t.Fatalf("%s: status=%+v err=%v, want zero status and error", name, st, err)
	}
	if strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), leakDSN) {
		t.Fatalf("%s: error leaks credentials: %s", name, err)
	}
}

func TestReadEnvLabelErrors(t *testing.T) {
	leak := errors.New("query failed: " + leakDSN)
	for i, name := range []string{"probe", "param", "label"} {
		requireMaskedReadError(t, name, &stubQueryer{rows: labelRows(i, leak)})
	}
	t.Cleanup(func() { readEnvLabelFn = ReadEnvLabel })
	readEnvLabelFn = func(context.Context, Queryer) (EnvStatus, error) { return EnvStatus{}, leak }
	if err := CheckWritable(context.Background(), nil); err == nil {
		t.Fatal("CheckWritable must fail closed on read error")
	}
}

func TestWriteEnvLabelQuotesIdentifier(t *testing.T) {
	d, _ := migratedTestDB(t)
	ctx := testContext(t)
	dbList := "SELECT string_agg(datname, ',' ORDER BY datname) FROM pg_database"
	before := scanString(t, ctx, d.Pool(), dbList)
	tx := beginTx(t, ctx, d.Pool(), "quote identifier")
	defer rollbackQuietly(ctx, tx)
	err := WriteEnvLabel(ctx, tx, labelTest, `bad"name`, "test")
	rollbackQuietly(ctx, tx)
	if err == nil || !strings.Contains(err.Error(), "SQLSTATE 3D000") || strings.Contains(err.Error(), "42601") {
		t.Fatalf("WriteEnvLabel with untrusted identifier: %v, want SQLSTATE 3D000", err)
	}
	requireEq(t, queryInt(t, ctx, d.Pool(), "SELECT count(*) FROM ticket.env_meta"), int64(0), "env_meta rows")
	requireSettingValue(t, ctx, d.Pool(), "current_setting('ticket.env_label', true)", "")
	requireEq(t, scanString(t, ctx, d.Pool(), dbList), before, "database list")
}
