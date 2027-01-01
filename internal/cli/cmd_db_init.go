package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"ticket/internal/db"
	"ticket/internal/domain"
)

const (
	dbInitEnvFlag      = "--env"
	dbInitResetFlag    = "--reset"
	dbInitDefaultSetBy = "db init"
	dbInitTestLabel    = "TEST"
)

var (
	errInitProdRefused = errors.New("base is labelled PROD")
	errInitNeedsReset  = errors.New("schema ticket already exists")
	errInitResetUsage  = errors.New("--reset takes no value")
)

// WHY: package-level vars let tests shrink the apply timeout and fail the banner read without changing behaviour.
var (
	dbInitTimeout        = 60 * time.Second
	dbInitBannerFn       = bannerStatus
	dbInitWriteLabelFn   = dbInitWriteLabel
	initVerifyMigrations = db.VerifyMigrations
)

func runDBInit(ctx context.Context, opts dbOpts) int {
	if dbInitHelp(opts.subargs) {
		fmt.Fprintln(opts.stdout, domain.DBUsage(opts.lang))
		return exitOK
	}
	env, ok, err := dbInitEnvArgs(opts.subargs, opts.flags)
	if err != nil {
		fmt.Fprintln(opts.stderr, err)
		return exitError
	}
	if !ok {
		fmt.Fprintln(opts.stderr, domain.DBEnvInvalid(opts.lang, env))
		return exitError
	}
	reset, err := dbInitResetArgs(opts.subargs)
	if err != nil {
		if errors.Is(err, errInitResetUsage) {
			fmt.Fprintln(opts.stderr, domain.DBUsage(opts.lang))
			return exitError
		}
		return dbFail(opts, err)
	}
	version, err := dbInitApply(ctx, opts, env, reset)
	if err != nil {
		return dbInitFail(opts, err)
	}
	return dbInitReport(ctx, opts, env, version)
}

func dbInitHelp(subargs []string) bool {
	return slices.ContainsFunc(subargs, isHelpFlag)
}

// WHY: owner 2026-12-31: a duplicate of any of --db/--config/--as/--env is an error everywhere.
func dbInitEnvArgs(subargs []string, f dbCLIFlags) (env string, ok bool, err error) {
	env, seen := f.env, f.envSet
	for i := 0; i < len(subargs); i++ {
		value, next, found := dbInitEnvAt(subargs, i)
		if !found {
			continue
		}
		if seen {
			return "", false, fmt.Errorf("ticket: duplicate flag %s", dbInitEnvFlag)
		}
		env, i, seen = value, next, true
	}
	if !seen {
		env = dbInitTestLabel
	}
	return env, db.ValidLabel(env), nil
}

func dbInitEnvAt(subargs []string, i int) (value string, next int, found bool) {
	if subargs[i] == dbInitEnvFlag {
		if i+1 < len(subargs) {
			return subargs[i+1], i + 1, true
		}
		return "", i, true
	}
	if value, ok := strings.CutPrefix(subargs[i], dbInitEnvFlag+"="); ok {
		return value, i, true
	}
	return "", i, false
}

func dbInitResetArgs(subargs []string) (bool, error) {
	reset := false
	for _, a := range subargs {
		if a == dbInitResetFlag {
			if reset {
				return false, fmt.Errorf("ticket: duplicate flag %s", dbInitResetFlag)
			}
			reset = true
			continue
		}
		if strings.HasPrefix(a, dbInitResetFlag+"=") {
			return false, errInitResetUsage
		}
	}
	return reset, nil
}

func dbInitApply(ctx context.Context, opts dbOpts, env string, reset bool) (int, error) {
	mctx, cancel := context.WithTimeout(ctx, dbInitTimeout)
	defer cancel()
	d, err := db.Open(mctx, opts.cfg)
	if err != nil {
		return 0, err
	}
	defer d.Close()
	if err := dbInitGuard(mctx, d, reset); err != nil {
		return 0, err
	}
	res, err := db.Migrate(mctx, d)
	if err != nil {
		return 0, err
	}
	if err := dbInitWriteLabelFn(mctx, d, env, opts.flags.as); err != nil {
		return 0, err
	}
	return res.To, nil
}

func dbInitGuard(ctx context.Context, d *db.DB, reset bool) error {
	// WHY: the label is read before every change, so neither --env nor --reset can touch a base that is PROD by any source.
	status, err := db.ReadEnvLabel(ctx, d.Pool())
	if err != nil {
		return err
	}
	// WHY: a MISMATCH state without PROD in either source counts as non-PROD (plan decision П-44), so only IsProd refuses.
	if status.IsProd() {
		return errInitProdRefused
	}
	exists, err := db.SchemaExists(ctx, d.Pool())
	if err != nil {
		return err
	}
	return dbInitResetSchema(ctx, d, exists, reset)
}

func dbInitResetSchema(ctx context.Context, d *db.DB, exists, reset bool) error {
	if exists && !reset {
		return errInitNeedsReset
	}
	if exists && reset {
		return dbInitDropSchema(ctx, d)
	}
	return nil
}

func dbInitDropSchema(ctx context.Context, d *db.DB) error {
	// WHY: --reset destroys data, so an unsigned or foreign migration must refuse before the drop, not after it.
	if err := initVerifyMigrations(); err != nil {
		return err
	}
	// WHY: a non-owner is refused before the drop, because DROP SCHEMA is not undone by the migrations that would fail right after it.
	if err := db.RequireOwner(ctx, d.Pool()); err != nil {
		return err
	}
	return db.DropTicketSchema(ctx, d.Pool())
}

func dbInitWriteLabel(ctx context.Context, d *db.DB, env, setBy string) error {
	if setBy == "" {
		setBy = dbInitDefaultSetBy
	}
	return d.Tx(ctx, db.Principal{}, func(tx pgx.Tx) error {
		var name string
		if err := tx.QueryRow(ctx, "SELECT current_database()").Scan(&name); err != nil {
			return err
		}
		return db.WriteEnvLabel(ctx, tx, env, name, setBy)
	})
}

func dbInitFail(opts dbOpts, err error) int {
	switch {
	case errors.Is(err, errInitProdRefused):
		fmt.Fprintln(opts.stderr, domain.DBInitProdRefused(opts.lang))
		return exitError
	case errors.Is(err, errInitNeedsReset):
		fmt.Fprintln(opts.stderr, domain.DBInitNeedsReset(opts.lang))
		return exitError
	}
	return dbFail(opts, err)
}

// WHY: ALTER DATABASE ... SET reaches only sessions opened after the commit, so the banner reads the label on the pool opened by bannerStatus.
func dbInitReport(ctx context.Context, opts dbOpts, env string, version int) int {
	status, err := dbInitBannerFn(ctx, opts)
	if err != nil {
		return dbFail(opts, err)
	}
	fmt.Fprintln(opts.stdout, domain.DBInitialized(opts.lang, env, version))
	emitBanner(opts.lang, opts.stderr, status)
	return exitOK
}
