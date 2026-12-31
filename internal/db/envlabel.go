package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

type LabelState string

const (
	LabelOK           LabelState = "OK"
	LabelMissingRow   LabelState = "MISSING_ROW"
	LabelMissingParam LabelState = "MISSING_PARAM"
	LabelMismatch     LabelState = "MISMATCH"
	LabelAllMissing   LabelState = "ALL_MISSING"

	labelProd, labelTest = "PROD", "TEST"
	envMetaUpsertSQL     = "INSERT INTO ticket.env_meta(id,label,set_at,set_by) VALUES (true,$1,now(),$2) " +
		"ON CONFLICT (id) DO UPDATE SET label=EXCLUDED.label, set_at=now(), set_by=EXCLUDED.set_by"
)

var ErrLabelInvalid = errors.New("invalid environment label")

type EnvStatus struct {
	TableLabel, ParamLabel string
	HasRow, HasParam       bool
}

func (s EnvStatus) State() LabelState {
	if !s.HasRow || !s.HasParam {
		return absentLabelState(s)
	}
	if s.TableLabel != s.ParamLabel {
		return LabelMismatch
	}
	return LabelOK
}

// WHY: the owner decision of 2026-12-31 makes either source sufficient for PROD,
// so a missing row or a missing parameter can never downgrade a PROD base.
func (s EnvStatus) IsProd() bool { return s.TableLabel == labelProd || s.ParamLabel == labelProd }

func absentLabelState(s EnvStatus) LabelState {
	if s.HasRow {
		return LabelMissingParam
	}
	if s.HasParam {
		return LabelMissingRow
	}
	return LabelAllMissing
}

func ValidLabel(s string) bool { return s == labelProd || s == labelTest }

type Queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// WHY: seam lets unit tests drive CheckWritable fail-closed without a database.
var readEnvLabelFn = ReadEnvLabel

func ReadEnvLabel(ctx context.Context, q Queryer) (EnvStatus, error) {
	var hasTable bool
	if err := q.QueryRow(ctx, "SELECT to_regclass('ticket.env_meta') IS NOT NULL").Scan(&hasTable); err != nil {
		return EnvStatus{}, labelQueryError("probe env_meta", err)
	}
	status, err := readParamLabel(ctx, q)
	if err != nil || !hasTable {
		return status, err
	}
	return withTableLabel(ctx, q, status)
}

func readParamLabel(ctx context.Context, q Queryer) (EnvStatus, error) {
	var param *string
	if err := q.QueryRow(ctx, "SELECT current_setting('ticket.env_label', true)").Scan(&param); err != nil {
		return EnvStatus{}, labelQueryError("read ticket.env_label", err)
	}
	if param == nil || *param == "" {
		return EnvStatus{}, nil
	}
	return EnvStatus{ParamLabel: *param, HasParam: true}, nil
}

func withTableLabel(ctx context.Context, q Queryer, status EnvStatus) (EnvStatus, error) {
	var label string
	err := q.QueryRow(ctx, "SELECT label FROM ticket.env_meta WHERE id").Scan(&label)
	if errors.Is(err, pgx.ErrNoRows) {
		return status, nil
	}
	if err != nil {
		return EnvStatus{}, labelQueryError("read env_meta label", err)
	}
	status.TableLabel, status.HasRow = label, true
	return status, nil
}

func labelQueryError(op string, err error) error {
	return errors.New(op + ": " + MaskError(err))
}

func CheckWritable(ctx context.Context, tx pgx.Tx) error {
	status, err := readEnvLabelFn(ctx, tx)
	if err != nil {
		return err
	}
	if state := status.State(); state != LabelOK {
		return &LabelError{State: string(state)}
	}
	return nil
}

func WriteEnvLabel(ctx context.Context, tx pgx.Tx, label, dbName, setBy string) error {
	if !ValidLabel(label) {
		return ErrLabelInvalid
	}
	if _, err := tx.Exec(ctx, envMetaUpsertSQL, label, setBy); err != nil {
		return labelQueryError("write env_meta", err)
	}
	quoted := pgx.Identifier{dbName}.Sanitize()
	// WHY: ALTER DATABASE ... SET reaches only sessions opened after the commit, so the caller must recreate the pool or open a new connection before reading the parameter again.
	if _, err := tx.Exec(ctx, "ALTER DATABASE "+quoted+" SET ticket.env_label = '"+label+"'"); err != nil {
		return labelQueryError("set ticket.env_label", err)
	}
	if _, err := tx.Exec(ctx, "COMMENT ON DATABASE "+quoted+" IS 'ticket env: "+label+"'"); err != nil {
		return labelQueryError("comment database", err)
	}
	return nil
}
