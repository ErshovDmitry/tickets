package cli

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"ticket/internal/domain"
	"ticket/internal/paths"
	"ticket/internal/store"
)

// dispatch resolves the tickets dir once via paths.ResolveStore: -C flag,
// TICKETS_DIR env, upward scan, then registry (plan §3 tiers).
// lang is passed to handlers that print usage or i18n messages
// (new/show/set/list/archive).
func dispatch(cmd string, args []string, env map[string]string, lang domain.Lang, flagDir string, lg *slog.Logger, stdout, stderr io.Writer) int {
	// T-0249: a scoped list (--all-projects/--stores) and show --project pick
	// their stores from the registry, so they bypass the mandatory cwd
	// resolve (the projects/stores precedent in Run): the scope flags REPLACE
	// -C/TICKETS_DIR/scan, they never add the current store (plan §4).
	// Ordinary commands keep the single-store path below, unchanged.
	if cmd == "list" && listScopeRequested(args) {
		return runListMulti(args, lang, lg, stdout, stderr)
	}
	if cmd == "show" && showProjectRequested(args) {
		return runShowProject(args, lang, lg, stdout, stderr)
	}
	// Getwd/Executable failures are handled by paths.ResolveStore input checks.
	cwd, _ := os.Getwd()
	resolved, ok := resolveDispatchStore(env, cwd, flagDir, lang, lg, stderr)
	if !ok {
		return exitError
	}
	dir := resolved.Dir
	// The normalize command parses its own arguments here, before the store is opened:
	// --dry-run must not take the write probe (it also works on a read-only
	// tickets dir), so the parse result decides which Store to open. This is
	// the only parse site — cmdNormalize receives the flags, never the args.
	var nf normalizeFlags
	if cmd == "normalize" {
		var msg string
		if nf, msg = parseNormalizeFlags(args, lang); msg != "" {
			fmt.Fprintln(stderr, msg)
			return exitError
		}
	}
	// Only mutating commands open the Store writable (write probe); list/show
	// and normalize --dry-run use NewReadOnly.
	var st *store.Store
	var err error
	if isMutatingCommand(cmd) || cmd == "normalize" && !nf.dryRun {
		st, err = store.New(dir, store.WithLogger(lg), store.WithToolVersion(version))
	} else { // list, show, normalize --dry-run
		st, err = store.NewReadOnly(dir, store.WithLogger(lg))
	}
	if err != nil {
		lg.Error("store.open", "dir", dir)
		// store errors are user-facing and self-prefixed ("store: ...");
		// adding die()'s "ticket: " here would double-prefix (wave-1 #1).
		fmt.Fprintln(stderr, err)
		return exitError
	}
	who := whoFrom(env)
	// WHY: T-0065 defense-in-depth. A `who` that cannot live in a journal
	// entry — CR/LF, any other C0 control, DEL, a C1 control or malformed
	// UTF-8 (T-0010) — is refused here with a localized message before the
	// command runs and before any ticket file is touched. The store re-checks
	// the EFFECTIVE author on every journal write path, Create included, so a
	// value that bypasses this gate (`new -w` overrides the author after it)
	// is still refused; cmdSet additionally pre-checks the comment for CR/LF,
	// a subset the store rejects as well.
	if store.JournalUnsafe(who) {
		fmt.Fprintln(stderr, domain.ErrJournalNewline(lang))
		return exitError
	}
	// Uniform attribution for every tier: general / registry name / legacy
	// basename, computed by paths.ResolveStore (plan §3).
	project := resolved.Project
	var code int
	if cmd == "normalize" {
		code = cmdNormalize(st, nf, lang, stdout, stderr)
	} else {
		code = storeHandlerFor(cmd)(st, args, who, project, lang, stdout, stderr)
	}
	if cmd != "index" && shouldSyncAfter(cmd, args, code) {
		syncIndexForCommand(st, cmd != "normalize" || !nf.dryRun, lang, stderr)
	}
	lg.Info("command.done", "command", cmd, "code", code)
	warnLockRaced(st, code, lang, stderr)
	return code
}

type storeHandler func(st *store.Store, args []string, who, project string, lang domain.Lang, stdout, stderr io.Writer) int

var storeHandlers = map[string]storeHandler{
	"new":     cmdNew,
	"list":    cmdList,
	"search":  cmdSearch,
	"show":    cmdShow,
	"set":     cmdSet,
	"recover": cmdRecover,
	"delete":  cmdDelete,
	"edit":    cmdEdit,
	"comment": cmdComment,
	"section": cmdSection,
	"archive": cmdArchive,
}

func isStoreCommand(cmd string) bool {
	_, ok := storeHandlers[cmd]
	return cmd == "normalize" || ok
}

func storeHandlerFor(cmd string) storeHandler {
	if h, ok := storeHandlers[cmd]; ok {
		return h
	}
	return cmdArchive
}

func isMutatingCommand(cmd string) bool {
	switch cmd {
	case "new", "set", "archive", "recover", "delete", "edit", "comment", "section":
		return true
	}
	return false
}

// resolveDispatchStore resolves the tickets dir for an ordinary command via
// paths.ResolveStore (plan §3) and prints the stderr additions: the
// localized stale-project diagnostic after a byte-exact registry-tier
// failure, and the localized broken-registry warning whenever Resolved
// carries one. The byte-exact error stays the FIRST stderr line (plan §3).
// ok=false means the error and diagnostics are already printed.
func resolveDispatchStore(env map[string]string, cwd, flagDir string, lang domain.Lang, lg *slog.Logger, stderr io.Writer) (resolved paths.Resolved, ok bool) {
	resolved, err := paths.ResolveStore(env, cwd, flagDir)
	if err != nil {
		// The fail log keeps the pre-registry Source label.
		lg.Error("dir.resolve.fail", "source", paths.Source(env, flagDir))
		if errors.Is(err, paths.ErrRegistryAmbiguous) {
			// CR5: the internal wrap text ("paths: ambiguous registry: ...")
			// never reaches stderr; the localized message names the cwd the
			// user ran from. errors.Is still matches for tests (T-0249).
			fmt.Fprintln(stderr, domain.ErrRegistryAmbiguousMatch(lang, cwd))
		} else {
			fmt.Fprintln(stderr, err)
		}
		if stale, isStale := errors.AsType[*paths.StaleProjectError](err); isStale {
			fmt.Fprintln(stderr, domain.WarnProjectStale(lang, stale.Name, stale.Path))
		}
		printDispatchRegistryWarning(resolved, lang, stderr)
		return paths.Resolved{}, false
	}
	// Broken registry with an explicit/scan store: the store and the legacy
	// attribution stay, only a localized warning is added (plan §2).
	printDispatchRegistryWarning(resolved, lang, stderr)
	lg.Debug("dir.resolve", "source", resolved.Tier, "dir", resolved.Dir)
	return resolved, true
}

// printDispatchRegistryWarning renders Resolved.Warning as the localized
// broken-registry warning naming the config path (plan §2). When
// os.UserConfigDir itself fails there is no config path to name: nothing is
// printed, keeping the pre-registry byte-exact stderr of ordinary commands.
func printDispatchRegistryWarning(resolved paths.Resolved, lang domain.Lang, stderr io.Writer) {
	if resolved.Warning == "" {
		return
	}
	path, err := paths.RegistryPath()
	if err != nil {
		return
	}
	fmt.Fprintln(stderr, domain.WarnRegistryBroken(lang, path))
}
