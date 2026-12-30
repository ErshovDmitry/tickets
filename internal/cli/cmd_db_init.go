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
	dbInitDefaultSetBy = "db init"
	dbInitProdLabel    = "PROD"
	dbInitTestLabel    = "TEST"
)

var errInitProdRequiresEnv = errors.New("existing PROD label requires an explicit --env")

// WHY: package-level vars let tests shrink the apply timeout and fail the banner read without changing behaviour.
var (
	dbInitTimeout  = 60 * time.Second
	dbInitBannerFn = bannerStatus
)

func runDBInit(ctx context.Context, opts dbOpts) int {
	if dbInitHelp(opts.subargs) {
		fmt.Fprintln(opts.stdout, domain.DBUsage(opts.lang))
		return exitOK
	}
	env, explicit, ok := dbInitEnvArgs(opts.subargs)
	if !ok {
		fmt.Fprintln(opts.stderr, domain.DBEnvInvalid(opts.lang, env))
		return exitError
	}
	version, err := dbInitApply(ctx, opts, env, explicit)
	if err != nil {
		return dbInitFail(opts, err)
	}
	return dbInitReport(ctx, opts, env, version)
}

func dbInitHelp(subargs []string) bool {
	return slices.ContainsFunc(subargs, isHelpFlag)
}

func dbInitEnvArgs(subargs []string) (env string, explicit, ok bool) {
	env = dbInitTestLabel
	for i := 0; i < len(subargs); i++ {
		value, next, found := dbInitEnvAt(subargs, i)
		if !found {
			continue
		}
		env, explicit, i = value, true, next
	}
	return env, explicit, db.ValidLabel(env)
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

func dbInitApply(ctx context.Context, opts dbOpts, env string, explicit bool) (int, error) {
	mctx, cancel := context.WithTimeout(ctx, dbInitTimeout)
	defer cancel()
	d, err := db.Open(mctx, opts.cfg)
	if err != nil {
		return 0, err
	}
	defer d.Close()
	res, err := db.Migrate(mctx, d)
	if err != nil {
		return 0, err
	}
	return res.To, dbInitWriteLabel(mctx, d, env, explicit, opts.flags.as)
}

func dbInitWriteLabel(ctx context.Context, d *db.DB, env string, explicit bool, setBy string) error {
	if setBy == "" {
		setBy = dbInitDefaultSetBy
	}
	return d.Tx(ctx, db.Principal{}, func(tx pgx.Tx) error {
		return dbInitLabelTx(ctx, tx, env, explicit, setBy)
	})
}

func dbInitLabelTx(ctx context.Context, tx pgx.Tx, env string, explicit bool, setBy string) error {
	status, err := db.ReadEnvLabel(ctx, tx)
	if err != nil {
		return err
	}
	if !explicit && status.TableLabel == dbInitProdLabel {
		return errInitProdRequiresEnv
	}
	var name string
	if err := tx.QueryRow(ctx, "SELECT current_database()").Scan(&name); err != nil {
		return err
	}
	return db.WriteEnvLabel(ctx, tx, env, name, setBy)
}

func dbInitFail(opts dbOpts, err error) int {
	if errors.Is(err, errInitProdRequiresEnv) {
		fmt.Fprintln(opts.stderr, domain.DBInitProdRequiresEnv(opts.lang))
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
