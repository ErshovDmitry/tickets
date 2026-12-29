package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"ticket/internal/db"
	"ticket/internal/domain"
)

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
	"ping": {name: "ping", run: runDBUnimplemented}, "status": {name: "status", run: runDBUnimplemented},
	"migrate": {name: "migrate", run: runDBUnimplemented}, "init": {name: "init", run: runDBUnimplemented},
}

func runDBMode(cmd, subcmd string, subargs []string, f dbCLIFlags, file *db.FileConfig, env map[string]string, lang domain.Lang, stdout, stderr io.Writer) int {
	if cmd != "db" {
		fmt.Fprintln(stderr, domain.DBModeNotImplemented(lang))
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

func runDBUnimplemented(_ context.Context, opts dbOpts) int {
	fmt.Fprintln(opts.stderr, domain.DBModeNotImplemented(opts.lang))
	return exitError
}

func dbSources(f dbCLIFlags, _ *db.FileConfig, _ map[string]string) db.Sources {
	return db.Sources{FlagDB: f.db, FlagConfig: f.config, FlagAs: f.as}
}

func dbSecrets(cfg db.Config, env map[string]string, file *db.FileConfig, f dbCLIFlags) []string {
	secrets := []string{cfg.Password, env["TICKETS_DB_PASSWORD"], env["PGPASSWORD"], db.DSNPassword(f.db)}
	if file != nil {
		secrets = append(secrets, file.DBPassword)
	}
	out := make([]string, 0, len(secrets))
	for _, s := range secrets {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func dbErrorText(lang domain.Lang, err error, secrets ...string) string {
	switch {
	case errors.Is(err, db.ErrPasswordInDSN), errors.Is(err, db.ErrConfigInvalid),
		errors.Is(err, db.ErrConfigPerm), errors.Is(err, db.ErrDSNInvalid):
		return domain.DBConfigError(lang)
	case errors.Is(err, db.ErrNeedsOwner):
		return domain.DBMigrateNeedsOwner(lang)
	case errors.Is(err, db.ErrPrincipalMissing):
		return domain.DBPrincipalMissing(lang)
	}
	var le *db.LabelError
	if errors.As(err, &le) {
		return domain.DBLabelNotWritable(lang)
	}
	return db.MaskError(err, secrets...)
}
