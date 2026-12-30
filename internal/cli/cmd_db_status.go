package cli

import (
	"context"
	"fmt"

	"ticket/internal/db"
	"ticket/internal/domain"
)

var dbStateByLabel = map[db.LabelState]domain.DBState{
	db.LabelOK:           domain.StateOK,
	db.LabelMismatch:     domain.StateMismatch,
	db.LabelMissingParam: domain.StateMissingParam,
	db.LabelMissingRow:   domain.StateMissingRow,
	db.LabelAllMissing:   domain.StateLabelNotSet,
}

func runDBStatus(ctx context.Context, opts dbOpts) int {
	if dbHelpRequested(opts) {
		fmt.Fprintln(opts.stdout, domain.DBUsage(opts.lang))
		return exitOK
	}
	d, err := db.Open(ctx, opts.cfg)
	if err != nil {
		return dbFail(opts, err)
	}
	defer d.Close()
	qctx, cancel := context.WithTimeout(ctx, dbReadTimeout(opts.cfg))
	defer cancel()
	status, err := db.ReadEnvLabel(qctx, d.Pool())
	if err != nil {
		return dbFail(opts, err)
	}
	version, err := db.CurrentVersion(qctx, d)
	if err != nil {
		return dbFail(opts, err)
	}
	fmt.Fprintln(opts.stdout, domain.DBStatusLine(opts.lang, mapDBState(status.State()), status.TableLabel, status.ParamLabel))
	fmt.Fprintln(opts.stdout, domain.DBSchemaVersion(opts.lang, version))
	emitBanner(opts.lang, opts.stderr, status)
	return exitOK
}

func mapDBState(state db.LabelState) domain.DBState {
	if mapped, ok := dbStateByLabel[state]; ok {
		return mapped
	}
	return domain.StateLabelNotSet
}
