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
	if dbHelpRequested(opts) {
		fmt.Fprintln(opts.stdout, domain.DBUsage(opts.lang))
		return exitOK
	}
	if ctx == nil {
		ctx = context.Background()
	}
	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout(opts.cfg))
	defer cancel()
	d, err := db.Open(pingCtx, opts.cfg)
	if err != nil {
		return dbFail(opts, err)
	}
	defer d.Close()
	bctx, cancelRead := context.WithTimeout(ctx, dbReadTimeout(opts.cfg))
	defer cancelRead()
	status, err := db.ReadEnvLabel(bctx, d.Pool())
	if err != nil {
		return dbFail(opts, err)
	}
	emitBanner(opts.lang, opts.stderr, status)
	fmt.Fprintln(opts.stdout, domain.DBPingOK(opts.lang))
	return exitOK
}

func pingTimeout(cfg db.Config) time.Duration {
	if cfg.ConnectTimeout <= 0 {
		return defaultPingTimeout
	}
	return cfg.ConnectTimeout
}
