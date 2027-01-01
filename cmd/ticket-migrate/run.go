package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"ticket/internal/db"
)

const (
	migrateTimeout = 60 * time.Second
	prodRefusal    = "ticket-migrate: base is labelled PROD; pass --prod to apply migrations"
	usage          = `usage: ticket-migrate [--db <dsn>] [--config <file>] [--prod] [--dry-run] [--help|-h] [--version]
  --prod     apply migrations on a base labelled PROD
  --dry-run  print label, schema version, pending migrations and their SQL; change nothing
`
)

// WHY: package-level var lets the tests of wave 08b fail verification without changing behaviour.
var verifyMigrations = db.VerifyMigrations

// WHY: package-level var lets the tests of wave 08b observe which secrets reach masking.
var maskError = db.MaskError

type options struct {
	dsn, config                     string
	prod, dryRun, help, showVersion bool
}

func run(args []string, env map[string]string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		fmt.Fprint(stderr, usage)
		return 1
	}
	if opts.help {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if opts.showVersion {
		fmt.Fprintln(stdout, version)
		return 0
	}
	return applyMigrations(opts, env, stdout, stderr)
}

func parseArgs(args []string) (options, error) {
	var opts options
	values := map[string]*string{"--db": &opts.dsn, "--config": &opts.config}
	switches := map[string]*bool{"--help": &opts.help, "--prod": &opts.prod, "--dry-run": &opts.dryRun, "--version": &opts.showVersion}
	seen := make(map[string]bool, len(args))
	for i := 0; i < len(args); i++ {
		name, glued, hasGlued := strings.Cut(args[i], "=")
		if name == "-h" {
			name = "--help"
		}
		if seen[name] {
			return options{}, fmt.Errorf("ticket-migrate: duplicate flag %s", name)
		}
		seen[name] = true
		next, err := applyFlag(values, switches, args, i, name, glued, hasGlued)
		if err != nil {
			return options{}, err
		}
		i = next
	}
	return opts, nil
}

func applyFlag(values map[string]*string, switches map[string]*bool, args []string, i int, name, glued string, hasGlued bool) (int, error) {
	if dst, ok := values[name]; ok {
		return setValue(dst, name, args, i, glued, hasGlued)
	}
	dst, ok := switches[name]
	if !ok {
		return i, fmt.Errorf("ticket-migrate: unknown flag %s", name)
	}
	if hasGlued {
		return i, fmt.Errorf("ticket-migrate: flag %s takes no value", name)
	}
	*dst = true
	return i, nil
}

func setValue(dst *string, name string, args []string, i int, glued string, hasGlued bool) (int, error) {
	if !hasGlued && i+1 < len(args) {
		glued, i = args[i+1], i+1
	}
	if glued == "" {
		return i, fmt.Errorf("ticket-migrate: flag %s requires a value", name)
	}
	*dst = glued
	return i, nil
}

func applyMigrations(opts options, env map[string]string, stdout, stderr io.Writer) int {
	if err := verifyMigrations(); err != nil {
		return fail(stderr, err)
	}
	file, err := db.LoadFile(opts.config, os.Stdin)
	secrets := []string{env["TICKETS_DB_PASSWORD"], env["PGPASSWORD"], db.DSNPassword(opts.dsn)}
	if err != nil {
		return fail(stderr, err, secrets...)
	}
	cfg, err := db.Resolve(db.Sources{FlagDB: opts.dsn, FlagConfig: opts.config}, file, env)
	secrets = append(secrets, cfg.Password)
	if err != nil {
		return fail(stderr, err, secrets...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), migrateTimeout)
	defer cancel()
	d, err := db.Open(ctx, cfg)
	if err != nil {
		return fail(stderr, err, secrets...)
	}
	defer d.Close()
	return runOnBase(ctx, d, opts, secrets, stdout, stderr)
}

func runOnBase(ctx context.Context, d *db.DB, opts options, secrets []string, stdout, stderr io.Writer) int {
	status, err := db.ReadEnvLabel(ctx, d.Pool())
	if err != nil {
		return fail(stderr, err, secrets...)
	}
	if status.IsProd() && !opts.prod {
		fmt.Fprintln(stderr, prodRefusal)
		return 1
	}
	return execute(ctx, d, status, opts, secrets, stdout, stderr)
}

func execute(ctx context.Context, d *db.DB, status db.EnvStatus, opts options, secrets []string, stdout, stderr io.Writer) int {
	if !opts.dryRun {
		res, err := db.Migrate(ctx, d)
		if err != nil {
			return fail(stderr, err, secrets...)
		}
		fmt.Fprintf(stdout, "ticket-migrate: applied %d migration(s); schema version %d\n", len(res.Applied), res.To)
		return 0
	}
	if err := dryRun(ctx, d, status, stdout); err != nil {
		return fail(stderr, err, secrets...)
	}
	return 0
}

func dryRun(ctx context.Context, d *db.DB, status db.EnvStatus, stdout io.Writer) error {
	exists, err := db.SchemaExists(ctx, d.Pool())
	if err != nil {
		return err
	}
	current, err := db.CurrentVersion(ctx, d)
	if err != nil {
		return err
	}
	signed, err := db.LoadSignedMigrations()
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, labelLine(status))
	if exists {
		fmt.Fprintf(stdout, "schema version %d\n", current)
	} else {
		fmt.Fprintln(stdout, "no schema")
	}
	printPending(stdout, signed, current)
	return nil
}

func printPending(stdout io.Writer, signed []db.SignedMigration, current int) {
	printed := false
	for _, m := range signed {
		if m.Version <= current {
			continue
		}
		printed = true
		fmt.Fprintf(stdout, "pending %d %s\nsigner %s\n%s\n", m.Version, m.Name, m.SignerFingerprint, m.SQL)
	}
	if !printed {
		fmt.Fprintln(stdout, "no pending migrations")
	}
}

func labelLine(s db.EnvStatus) string {
	switch s.State() {
	case db.LabelOK:
		return "env: " + s.TableLabel
	case db.LabelMismatch:
		return fmt.Sprintf("env: %s (mismatch: parameter %s)", s.TableLabel, s.ParamLabel)
	case db.LabelMissingParam:
		return fmt.Sprintf("env: %s (parameter not set, mismatch)", s.TableLabel)
	case db.LabelMissingRow:
		return fmt.Sprintf("env: %s (no table row, mismatch)", s.ParamLabel)
	default:
		return "env: label not set"
	}
}

func fail(stderr io.Writer, err error, secrets ...string) int {
	fmt.Fprintln(stderr, "ticket-migrate: "+maskError(err, secrets...))
	return 1
}
