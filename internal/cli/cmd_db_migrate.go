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
	if len(opts.subargs) > 0 && isHelpFlag(opts.subargs[0]) {
		fmt.Fprintln(opts.stdout, domain.DBUsage(opts.lang))
		return exitOK
	}
	version, err := migrateDB(ctx, opts)
	if err != nil {
		fmt.Fprintln(opts.stderr, dbErrorText(opts.lang, err, dbSecrets(opts.cfg, opts.env, opts.file, opts.flags)...))
		return exitError
	}
	fmt.Fprintln(opts.stdout, domain.DBSchemaVersion(opts.lang, version))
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
