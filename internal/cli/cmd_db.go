package cli

import (
	"context"
	"fmt"
	"io"
	"time"

	"ticket/internal/db"
	"ticket/internal/domain"
)

const dbReadDefaultTimeout, dbReadMaxTimeout = 5 * time.Second, 10 * time.Second

type dbOpts struct {
	cfg     db.Config
	env     map[string]string
	file    *db.FileConfig
	flags   dbCLIFlags
	lang    domain.Lang
	subargs []string
	stdout  io.Writer
	stderr  io.Writer
}

type dbHandler func(ctx context.Context, opts dbOpts) int

type dbCommand struct {
	name string
	run  dbHandler
}

var dbCommands = map[string]dbCommand{
	"ping": {name: "ping", run: runDBPing}, "status": {name: "status", run: runDBStatus},
	"init": {name: "init", run: runDBInit},
}

func dbReadTimeout(cfg db.Config) time.Duration {
	if d := cfg.ConnectTimeout; d > 0 {
		return min(d, dbReadMaxTimeout)
	}
	return dbReadDefaultTimeout
}

func dbHelpRequested(opts dbOpts) bool { return len(opts.subargs) > 0 && isHelpFlag(opts.subargs[0]) }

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

func emitBanner(lang domain.Lang, stderr io.Writer, status db.EnvStatus) {
	fmt.Fprintln(stderr, domain.DBBanner(lang, mapDBState(status.State()), status.TableLabel, status.ParamLabel))
}

func dbFail(opts dbOpts, err error) int {
	fmt.Fprintln(opts.stderr, dbErrorText(opts.lang, err, dbSecrets(opts.cfg, opts.env, opts.file, opts.flags)...))
	return exitError
}

func runDBMode(cmd, subcmd string, subargs []string, f dbCLIFlags, file *db.FileConfig, env map[string]string, lang domain.Lang, stdout, stderr io.Writer) int {
	if cmd != "db" {
		fmt.Fprintln(stderr, domain.DBModeNotImplemented(lang))
		return exitError
	}
	// WHY: owner 2026-12-31: --env labels a database only through db init, so any other subcommand must refuse it before a pool is opened.
	if f.envSet && subcmd != "init" {
		fmt.Fprintln(stderr, "ticket: flag --env is only valid for db init")
		return exitError
	}
	if subcmd == "" {
		fmt.Fprintln(stderr, domain.DBNoSubcommand(lang))
		return exitError
	}
	if isHelpFlag(subcmd) {
		fmt.Fprintln(stdout, domain.DBUsage(lang))
		return exitOK
	}
	entry, ok := dbCommands[subcmd]
	if !ok {
		fmt.Fprintln(stderr, domain.DBUnknownSubcommand(lang, subcmd))
		return exitError
	}
	cfg, err := db.Resolve(dbSources(f, file, env), file, env)
	if err != nil {
		fmt.Fprintln(stderr, dbErrorText(lang, err, dbSecrets(db.Config{}, env, file, f)...))
		return exitError
	}
	// WHY: Run has no context; connect and transaction timeouts are bounded inside Open/Tx.
	ctx := context.Background()
	opts := dbOpts{cfg: cfg, env: env, file: file, flags: f, lang: lang, subargs: subargs, stdout: stdout, stderr: stderr}
	return entry.run(ctx, opts)
}
