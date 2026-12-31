// Package cli implements the ticket command-line interface: argument
// routing, tickets-dir resolution, and shared wiring for the commands.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"ticket/internal/db"
	"ticket/internal/domain"
)

// Run extracts a leading global tickets-dir flag, then dispatches args[0] to the command handler and returns the process
// exit code. args must not include the program name (main strips argv[0]);
// unit callers pass the command name and its arguments directly. No command
// given means help; an unknown command prints usage to stdout and exits 1.
// The leading global flags (-C/--tickets-dir and --verbose) are consumed here.
// "version", "--version" and "-v"
// print the version line to stdout and exit 0 without dispatch: like help,
// they skip tickets-dir resolution and work outside a project; by the same
// token, the subcommand -h/--help interception (T-0041) below returns
// before dispatch and thus also skips tickets-dir resolution.
//
// Command handlers (cmd_new.go, cmd_list.go, cmd_show.go, cmd_set.go,
// cmd_archive.go, cmd_recover.go, cmd_delete.go, cmd_edit.go) share the common shape
//
//	func cmdX(st *store.Store, args []string, who, project string, stdout, stderr io.Writer) int
//
// where cmdNew/cmdShow/cmdSet/cmdList take lang (the resolved ticket
// language: langFrom, TICKET_LANG → LC_ALL → LANG; new in T-0026, with no
// predecessor in the pre-Go era; since T-0036 a domain.Lang that also selects the file format
// of `new`; T-0040 added lang to cmdList for i18n noTickets/warnings),
// and so does cmdArchive since T-0080. st is built
// here from the tickets dir resolved ONCE, who is the resolved user
// (TICKET_WHO → USER → USERNAME → agent) and project is the uniform
// store attribution computed by paths.ResolveStore (general store name,
// registry entry name, or the legacy parent-dir basename).

// extractGlobalFlags scans args for the LEADING global flags and returns the
// tickets dir, the --verbose switch and the remaining (post-flag) args. The
// scan stops at the first non-flag token, so a --verbose AFTER the command
// stays a subcommand argument. A trailing flag with no value (`-C` /
// `--tickets-dir` at the end) or with an empty value (`--tickets-dir=` /
// `-C ""` / `--tickets-dir ""`) is reported as err so Run can fail fast
// before command routing — silent fallthrough degraded `ticket -C` into help
// (exit 0, 47 lines of usage). Glued `-C=` is intentionally left to
// paths.Resolve (dir "=" → later error), and glued `-Cpath` keeps working as
// before. A -C value is taken blindly, so `-C --verbose` swallows the switch
// as a dir value.
type globalFlags struct {
	dir     string
	verbose bool
	db      string
	config  string
	as      string
	env     string
	envSet  bool
}

func extractGlobalFlags(args []string) (globalFlags, []string, error) {
	var f globalFlags
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--verbose":
			f.verbose = true
			continue
		case a == "--tickets-dir" || a == "-C":
			val, next, err := flagValue(args, i, a)
			if err != nil {
				return globalFlags{}, nil, err
			}
			f.dir = val
			i = next
			continue
		case strings.HasPrefix(a, "--tickets-dir="):
			val := strings.SplitN(a, "=", 2)[1]
			if val == "" {
				return globalFlags{}, nil, fmt.Errorf("ticket: flag %s requires a non-empty value", a)
			}
			f.dir = val
			continue
		case strings.HasPrefix(a, "-C") && len(a) > 2:
			f.dir = a[2:]
			continue
		case a == "--db" || a == "--config" || a == "--as" || a == "--env":
			val, next, err := flagValue(args, i, a)
			if err != nil {
				return globalFlags{}, nil, err
			}
			if err := f.setDBFlag(a, val); err != nil {
				return globalFlags{}, nil, err
			}
			i = next
			continue
		case strings.HasPrefix(a, "--db=") || strings.HasPrefix(a, "--config=") || strings.HasPrefix(a, "--as=") || strings.HasPrefix(a, "--env="):
			name, val := splitFlagValue(a)
			if val == "" {
				return globalFlags{}, nil, fmt.Errorf("ticket: flag %s requires a non-empty value", name)
			}
			if err := f.setDBFlag(name, val); err != nil {
				return globalFlags{}, nil, err
			}
			continue
		default:
			return f, args[i:], nil
		}
	}
	return f, args[len(args):], nil
}

func flagValue(args []string, i int, name string) (string, int, error) {
	if i+1 >= len(args) {
		return "", i, fmt.Errorf("ticket: flag %s requires a value", name)
	}
	if args[i+1] == "" {
		return "", i, fmt.Errorf("ticket: flag %s requires a non-empty value", name)
	}
	return args[i+1], i + 1, nil
}

func splitFlagValue(a string) (string, string) {
	parts := strings.SplitN(a, "=", 2)
	return parts[0], parts[1]
}

// WHY: owner 2026-12-31: a duplicate of any of --db/--config/--as/--env is an error everywhere.
func (f *globalFlags) setDBFlag(name, val string) error {
	var dst *string
	switch name {
	case "--db":
		dst = &f.db
	case "--config":
		dst = &f.config
	case "--as":
		dst = &f.as
	case "--env":
		dst = &f.env
	default:
		// WHY: a future caller with a new flag name must fail, not panic on a nil destination.
		return fmt.Errorf("ticket: unknown flag %s", name)
	}
	if *dst != "" {
		return fmt.Errorf("ticket: duplicate flag %s", name)
	}
	*dst = val
	if name == "--env" {
		f.envSet = true
	}
	return nil
}

// domainInitFn and langFromFn are seams for white-box tests: they let the
// Run ordering contract (version bypass → domain.Init → langFrom) be
// asserted without re-initialising the domain package or the locale.
var (
	domainInitFn = domain.Init
	langFromFn   = langFrom
)

// isKnownLangFn is a seam for white-box tests: it reports whether a language
// dictionary was actually registered by domain.Init, letting the default
// language selection be asserted against a degraded (RU-missing) registry
// that the cli package cannot construct directly.
var isKnownLangFn = domain.IsKnownLang

// stdinReader is the source of the details text for `-d -` (read the
// details from stdin). It is a seam for white-box tests: they replace it
// with a fixture reader and restore the previous value afterwards.
var stdinReader io.Reader = os.Stdin

func Run(args []string, env map[string]string, stdout, stderr io.Writer) int {
	stdout = newSanitizeWriter(stdout)
	stderr = newSanitizeWriter(stderr)
	flags, args, err := extractGlobalFlags(args)
	if err != nil {
		// Missing/empty -C/--tickets-dir is a one-line user error: print and
		// exit 1 BEFORE any command routing (incl. help/version/unknown) —
		// matches the dispatch/paths error style.
		fmt.Fprintln(stderr, err)
		return exitError
	}
	cmd := "help"
	if len(args) > 0 {
		cmd = args[0]
	}
	// WHY: owner 2026-12-31: --env is a db init label, so a non-db command must refuse it before dispatch.
	if flags.envSet && cmd != "db" {
		fmt.Fprintln(stderr, "ticket: flag --env is only valid for db init")
		return exitError
	}
	// Version bypass runs before i18n initialisation and language
	// resolution: `ticket version` must keep working even if the embedded
	// dictionaries are broken, and it must not consult the locale at all.
	if isVersionAlias(cmd) {
		_, _ = io.WriteString(stdout, versionLine())
		return exitOK
	}

	// i18n initialisation precedes langFrom and every usage path. A fatal
	// failure prints exactly one plain line and exits 1 before the locale is
	// resolved or any template is touched; a degraded failure warns once and
	// continues (help still exits 0, unknown languages fall back to EN).
	if err := domainInitFn(); err != nil {
		fmt.Fprintln(stderr, err)
		if !errors.Is(err, domain.ErrInitDegraded) {
			return exitError
		}
	}

	lang := langFromFn(env)
	// T-0240: comment --schema is a standalone mode — it prints the JSON
	// Schema with no tickets dir, store or lookup, so it is routed here before
	// dispatch (the update-check precedent). A payload source alongside
	// --schema is a conflict (exit 1).
	if cmd == "comment" {
		if schema, hasSource := detectCommentSchema(args[1:]); schema {
			if hasSource {
				fmt.Fprintln(stderr, domain.ErrWriteSchemaConflict(lang))
				return exitError
			}
			printWriteSchema(stdout)
			return exitOK
		}
	}
	return routeCommand(cmd, args, flags, env, lang, stdout, stderr)
}

func routeCommand(cmd string, args []string, flags globalFlags, env map[string]string, lang domain.Lang, stdout, stderr io.Writer) int {
	flagDir := flags.dir
	verbose := flags.verbose
	var err error
	flagsDB := newDBCLIFlags(flags)
	var file *db.FileConfig
	if cmd == "db" {
		var rest []string
		flagsDB, rest, err = dbFlags(args[1:], flagsDB)
		if err != nil {
			fmt.Fprintln(stderr, dbErrorText(lang, err, dbSecrets(db.Config{}, env, nil, flagsDB)...))
			return exitError
		}
		subcmd := ""
		var subargs []string
		if len(rest) > 0 {
			subcmd, subargs = rest[0], rest[1:]
		}
		if flagsDB.config != "" {
			if file, err = db.LoadFile(flagsDB.config, stdinReader); err != nil {
				fmt.Fprintln(stderr, dbErrorText(lang, err, dbSecrets(db.Config{}, env, nil, flagsDB)...))
				return exitError
			}
		}
		return runDBMode(cmd, subcmd, subargs, flagsDB, file, env, lang, stdout, stderr)
	}
	if isStoreCommand(cmd) {
		if flags.config != "" {
			if file, err = db.LoadFile(flags.config, stdinReader); err != nil {
				fmt.Fprintln(stderr, dbErrorText(lang, err, dbSecrets(db.Config{}, env, nil, flagsDB)...))
				return exitError
			}
		}
		if db.IsDBMode(flags.db, file, env) {
			return runDBMode(cmd, "", args[1:], flagsDB, file, env, lang, stdout, stderr)
		}
	}
	switch cmd {
	case "init":
		if code, done := extraArgsUsage(args, lang, stdout, stderr); done {
			return code
		}
		return cmdInit(env, flagDir, lang, stdout, stderr)
	case "update-check":
		// T-0173: explicit release check. Routed here, NOT via runLogged/
		// dispatch: those resolve a tickets dir and open a store, while
		// update-check must work in any directory, offline, with no tickets
		// structure at all. Output is localized, so the case sits after i18n
		// init and lang resolution, beside init (same help/extra-args shape).
		if code, done := extraArgsUsage(args, lang, stdout, stderr); done {
			return code
		}
		return cmdUpdateCheck(lang, version, stdout, stderr)
	case "projects", "stores":
		return runInventoryCommand(cmd, args, env, flagDir, lang, stdout, stderr)
	case "help", "-h", "--help":
		return printUsage(stdout, stderr, lang)
	}
	if isStoreCommand(cmd) {
		return runStoreCommand(cmd, args[1:], env, lang, flagDir, verbose, stdout, stderr)
	}
	printUsage(stdout, stderr, lang)
	return exitError
}

func runStoreCommand(cmd string, args []string, env map[string]string, lang domain.Lang, flagDir string, verbose bool, stdout, stderr io.Writer) int {
	// WHY: search (T-0001) shares runLogged and the -h/--help first-arg interception with list/show.
	// Subcommand help interception (T-0041): -h/--help as the FIRST
	// argument is never a valid positional (new: title; show/set/archive/
	// recover/delete: ticket ref; list: filter), so print usage and exit 0. Only
	// args[1] is checked: flag values (-d text, -P project) and the
	// subsequent positionals (incl. the set comment) all land in args[2+],
	// so a --help there must NOT trigger help ("new Тикет -d \"see
	// --help\"" stays a real ticket creation).
	if len(args) > 0 && isHelpFlag(args[0]) {
		return printUsage(stdout, stderr, lang)
	}
	return runLogged(cmd, args, env, lang, flagDir, verbose, stdout, stderr)
}

func isVersionAlias(cmd string) bool {
	return cmd == "version" || cmd == "--version" || cmd == "-v"
}

func isHelpFlag(s string) bool {
	return s == "-h" || s == "--help"
}

func extraArgsUsage(args []string, lang domain.Lang, stdout, stderr io.Writer) (int, bool) {
	if len(args) <= 1 {
		return 0, false
	}
	if !isHelpFlag(args[1]) {
		printUsage(stdout, stderr, lang)
		return exitError, true
	}
	return printUsage(stdout, stderr, lang), true
}

func runInventoryCommand(cmd string, args []string, env map[string]string, flagDir string, lang domain.Lang, stdout, stderr io.Writer) int {
	// T-0249: registry inventory and store diagnostics. Routed here, NOT
	// via runLogged/dispatch (the update-check precedent): those resolve
	// a tickets dir first, while projects/stores must work from an
	// unresolvable cwd. Output is localized, so the case sits after i18n
	// init and lang resolution, beside update-check.
	// T-0255: `projects` gains the write subcommands add|edit|remove
	// (LOCK L1); they are routed HERE for the same reason — the write
	// path locates the registry itself and never needs a store. Bare
	// `projects` stays the read-only inventory, any other token stays a
	// usage error, `stores` keeps its extra-args refusal.
	if len(args) > 1 && isHelpFlag(args[1]) {
		return printUsage(stdout, stderr, lang)
	}
	if cmd == "projects" {
		if len(args) > 1 && isProjectsSubcommand(args[1]) {
			return cmdProjectsWrite(lang, args[1], args[2:], stdout, stderr)
		}
		if len(args) > 1 {
			printUsage(stdout, stderr, lang)
			return exitError
		}
		return cmdProjects(lang, stdout, stderr)
	}
	// T-0256: `stores migrate` is routed before the extra-args refusal.
	// It takes no env map and no -C value on purpose: the source and the
	// target are the global locations, not the current project's store.
	if len(args) > 1 && args[1] == storesMigrateSub {
		return cmdStoresMigrate(lang, args[2:], stdout, stderr)
	}
	if len(args) > 1 {
		printUsage(stdout, stderr, lang)
		return exitError
	}
	return cmdStores(env, flagDir, lang, stdout, stderr)
}
