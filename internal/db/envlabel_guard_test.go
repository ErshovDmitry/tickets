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

type stubQueryer struct {
	rows  []stubRow
	calls int
}

func (q *stubQueryer) QueryRow(context.Context, string, ...any) pgx.Row {
	q.calls++
	row := q.rows[0]
	q.rows = q.rows[1:]
	return row
}

func probeRow(hasTable bool) stubRow {
	return stubRow{fill: func(dest []any) { *(dest[0].(*bool)) = hasTable }}
}

func paramRow(param *string) stubRow {
	return stubRow{fill: func(dest []any) { *(dest[0].(**string)) = param }}
}

func textRow(value string) stubRow {
	return stubRow{fill: func(dest []any) { *(dest[0].(*string)) = value }}
}

func labelRows(failAt int, err error) []stubRow {
	param := labelTest
	rows := []stubRow{probeRow(true), paramRow(&param), textRow(labelTest)}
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

func requireLabelRead(t *testing.T, name string, q *stubQueryer, want EnvStatus, state LabelState, calls int) {
	t.Helper()
	got, err := ReadEnvLabel(context.Background(), q)
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", name, err)
	}
	if got != want {
		t.Fatalf("%s: status=%+v, want %+v", name, got, want)
	}
	if got.State() != state {
		t.Fatalf("%s: state=%s, want %s", name, got.State(), state)
	}
	if q.calls != calls {
		t.Fatalf("%s: queries=%d, want %d", name, q.calls, calls)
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

func TestReadEnvLabelParamVariants(t *testing.T) {
	prod, empty := labelProd, ""
	noRow := stubRow{err: pgx.ErrNoRows}
	rowOnly := EnvStatus{TableLabel: labelProd, HasRow: true}
	paramOnly := EnvStatus{ParamLabel: labelProd, HasParam: true}
	cases := []struct {
		name  string
		rows  []stubRow
		want  EnvStatus
		state LabelState
		calls int
	}{
		{"param unset without table", []stubRow{probeRow(false), paramRow(nil)},
			EnvStatus{}, LabelAllMissing, 2},
		{"param unset without row", []stubRow{probeRow(true), paramRow(nil), noRow},
			EnvStatus{}, LabelAllMissing, 3},
		{"param unset with row", []stubRow{probeRow(true), paramRow(nil), textRow(labelProd)},
			rowOnly, LabelMissingParam, 3},
		{"param empty without table", []stubRow{probeRow(false), paramRow(&empty)},
			EnvStatus{}, LabelAllMissing, 2},
		{"param empty without row", []stubRow{probeRow(true), paramRow(&empty), noRow},
			EnvStatus{}, LabelAllMissing, 3},
		{"param empty with row", []stubRow{probeRow(true), paramRow(&empty), textRow(labelProd)},
			rowOnly, LabelMissingParam, 3},
		{"param set without table", []stubRow{probeRow(false), paramRow(&prod)},
			paramOnly, LabelMissingRow, 2},
		{"param set without row", []stubRow{probeRow(true), paramRow(&prod), noRow},
			paramOnly, LabelMissingRow, 3},
		{"param set with matching row", []stubRow{probeRow(true), paramRow(&prod), textRow(labelProd)},
			EnvStatus{TableLabel: labelProd, ParamLabel: labelProd, HasRow: true, HasParam: true}, LabelOK, 3},
		{"param set with mismatching row", []stubRow{probeRow(true), paramRow(&prod), textRow(labelTest)},
			EnvStatus{TableLabel: labelTest, ParamLabel: labelProd, HasRow: true, HasParam: true}, LabelMismatch, 3},
	}
	for _, tc := range cases {
		requireLabelRead(t, tc.name, &stubQueryer{rows: tc.rows}, tc.want, tc.state, tc.calls)
	}
}

func TestIsProd(t *testing.T) {
	// WHY: literals, not labelProd/labelTest, so a change of the production constant
	// cannot drag the expectation along and keep this test green.
	labels := []string{"PROD", "TEST", "", "prod", "PROD "}
	for _, table := range labels {
		for _, param := range labels {
			for _, hasRow := range []bool{true, false} {
				for _, hasParam := range []bool{true, false} {
					status := EnvStatus{TableLabel: table, ParamLabel: param, HasRow: hasRow, HasParam: hasParam}
					want := table == "PROD" || param == "PROD"
					if got := status.IsProd(); got != want {
						t.Fatalf("IsProd(%+v)=%v, want %v", status, got, want)
					}
				}
			}
		}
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
