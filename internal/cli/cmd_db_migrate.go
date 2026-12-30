package cli

import (
	"context"
	"fmt"
	"time"

	"ticket/internal/db"
	"ticket/internal/domain"
)

// WHY: a package-level var lets tests shrink the timeout and observe that migrateDB really applies it.
var dbMigrateTimeout = 60 * time.Second

func runDBMigrate(ctx context.Context, opts dbOpts) int {
	if dbHelpRequested(opts) {
		fmt.Fprintln(opts.stdout, domain.DBUsage(opts.lang))
		return exitOK
	}
	version, err := migrateDB(ctx, opts)
	if err != nil {
		return dbFail(opts, err)
	}
	status, err := bannerStatus(ctx, opts)
	if err != nil {
		return dbFail(opts, err)
	}
	fmt.Fprintln(opts.stdout, domain.DBSchemaVersion(opts.lang, version))
	emitBanner(opts.lang, opts.stderr, status)
	return exitOK
}

func migrateDB(ctx context.Context, opts dbOpts) (int, error) {
	mctx, cancel := context.WithTimeout(ctx, dbMigrateTimeout)
	defer cancel()
	d, err := db.Open(mctx, opts.cfg)
	if err != nil {
		return 0, err
	}
	defer d.Close()
	if _, err := db.Migrate(mctx, d); err != nil {
		return 0, err
	}
	return db.CurrentVersion(mctx, d)
}

// WHY: ALTER DATABASE ... SET reaches only sessions opened after the commit, so the label parameter is read on a fresh pool.
func bannerStatus(ctx context.Context, opts dbOpts) (db.EnvStatus, error) {
	d, err := db.Open(ctx, opts.cfg)
	if err != nil {
		return db.EnvStatus{}, err
	}
	defer d.Close()
	bctx, cancel := context.WithTimeout(ctx, dbReadTimeout(opts.cfg))
	defer cancel()
	return db.ReadEnvLabel(bctx, d.Pool())
}
