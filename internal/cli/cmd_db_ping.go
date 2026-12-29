package cli

import (
	"context"
	"fmt"
	"time"

	"ticket/internal/db"
	"ticket/internal/domain"
)

const defaultPingTimeout = 5 * time.Second

func runDBPing(ctx context.Context, opts dbOpts) int {
	if len(opts.subargs) > 0 && isHelpFlag(opts.subargs[0]) {
		fmt.Fprintln(opts.stdout, domain.DBUsage(opts.lang))
		return exitOK
	}
	if ctx == nil {
		ctx = context.Background()
	}
	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout(opts.cfg))
	defer cancel()
	if err := pingDB(pingCtx, opts.cfg); err != nil {
		fmt.Fprintln(opts.stderr, dbErrorText(opts.lang, err, dbSecrets(opts.cfg, opts.env, opts.file, opts.flags)...))
		return exitError
	}
	fmt.Fprintln(opts.stdout, domain.DBPingOK(opts.lang))
	return exitOK
}

func pingTimeout(cfg db.Config) time.Duration {
	if cfg.ConnectTimeout <= 0 {
		return defaultPingTimeout
	}
	return cfg.ConnectTimeout
}

func pingDB(ctx context.Context, cfg db.Config) error {
	d, err := db.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Ping(ctx)
}
