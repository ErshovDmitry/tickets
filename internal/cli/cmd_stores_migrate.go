package cli

// T-0256: `ticket stores migrate` — moving the pre-T-0249 global store
// (os.UserConfigDir()/tickets) into the built-in general store
// (os.UserConfigDir()/ticket/tickets, the T-0249 layout). The command is a
// dry run unless --yes is given, publishes with a no-replace link only, and
// archives the legacy directory into <config>/ticket/backups/legacy-tickets-<ts>
// as a single rename (a copy plus delete only when the rename reports a
// cross-device move). Numbers and names are never rewritten: the numbering is
// per store, so T-0001 keeps its number, its status and its bytes.
//
// Exit codes stay inside the 0/1 contract: 0 — plan, successful migration,
// nothing to migrate; 1 — every refusal (usage, unsafe legacy path, held lock,
// conflict, failed publication or backup). -C/$TICKETS_DIR are ignored on
// purpose: the source and the target are the global locations, not the
// current project's store.
//
// Seams (package level, tests restore them with t.Cleanup): migrateLinkFn
// publishes one file, migrateRenameFn moves the legacy tree to its backup,
// migrateRemoveTmpFn drops a published temp name.

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"ticket/internal/domain"
	"ticket/internal/paths"
)

const (
	// storesMigrateSub is the single subcommand `ticket stores` accepts.
	storesMigrateSub = "migrate"
	// migrateYesFlag is the only flag of the command; a bare switch, never
	// a value (a glued --yes=true is a usage error).
	migrateYesFlag = "--yes"

	// Legacy store subdirectories; the main directory is the store root.
	legacyArchiveDir = "archive"
	legacyDeletedDir = "deleted"

	// migrateTmpPrefix marks a publication in progress. The target directory
	// is not otherwise written to, so a leftover temp name is unambiguous.
	migrateTmpPrefix = ".ticket-migrate."
	// migrateBackupPrefix names the backup directory under <config>/ticket/backups.
	migrateBackupPrefix = "legacy-tickets-"
	// migratePartialSuffix marks an incomplete cross-device backup.
	migratePartialSuffix = ".partial"
	// migrateBackupStamp is the UTC timestamp suffix of a backup directory.
	migrateBackupStamp = "20060102T150405"
	// migrateLockName guards the legacy store while it is migrated; a lock
	// file found there means an older binary is writing the store.
	migrateLockName = ".lock"
	// migrateRunLockName serialises whole migration runs.
	migrateRunLockName = "migrate.lock"

	// Modes (LOCK L9): the config tree is private, the store tree is not.
	migrateDirMode     = 0o700
	migrateTreeDirMode = 0o755
	migrateFileMode    = 0o644

	// migrateTmpAttempts bounds the O_EXCL retry of a temp name (two runs of
	// the command may pick the same nanosecond).
	migrateTmpAttempts = 3
	// migrateRenameAttempts bounds the transient-error retry of the commit
	// rename (the store rename_windows.go precedent).
	migrateRenameAttempts = 10
	// migrateRenameBaseDelay and its cap shape the retry backoff.
	migrateRenameBaseDelay = 10 * time.Millisecond
	migrateRenameMaxDelay  = 500 * time.Millisecond

	// Windows errno values that matter here. The unix numbers differ, so the
	// classification below is per-OS; ERROR_NOT_SAME_DEVICE is the Windows
	// spelling of EXDEV.
	errnoAccessDenied     = 5
	errnoNotSameDevice    = 17
	errnoSharingViolation = 32
)

// Package-level seams (LOCK L30): tests replace them to force a partial
// failure and restore the originals with t.Cleanup. migrateCopyFn is the fourth
// one, so a test can change the legacy store after the copy has read it — the
// window LOCK L25 exists for.
var (
	migrateLinkFn      = os.Link
	migrateRenameFn    = migrateRename
	migrateRemoveTmpFn = os.Remove
	migrateCopyFn      = copyMigrateTree
)

// migrateFile is one transferable ticket: its path relative to the store root
// ("T-0001-open.md", "archive/T-0003-done.md") and the digest of its bytes.
type migrateFile struct {
	rel  string
	hash [sha256.Size]byte
}

// migratePlan is the dry run: what would be published, what already sits in
// the target store with identical bytes, and what blocks the run.
type migratePlan struct {
	publish  []migrateFile
	present  []migrateFile
	conflict []string
}

// cmdStoresMigrate runs the legacy-store migration: plan by default, apply
// with --yes. Usage refusals print the usage text and exit 1.
func cmdStoresMigrate(lang domain.Lang, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		return printUsage(stdout, stderr, lang)
	}
	yes, ok := parseMigrateFlags(args, lang, stdout, stderr)
	if !ok {
		return exitError
	}
	gen, err := paths.GeneralStoreDir()
	if err != nil {
		fmt.Fprintln(stderr, domain.ErrMigrateApply(lang, stageConfig, err.Error()))
		return exitError
	}
	leg, code := migrateSource(lang, stdout, stderr)
	if leg == "" {
		return code
	}
	files, err := scanLegacyStore(leg)
	if err != nil {
		fmt.Fprintln(stderr, domain.ErrMigrateLegacy(lang, leg))
		return exitError
	}
	if len(files) == 0 {
		fmt.Fprintln(stdout, domain.StoresMigrateNothing(lang))
		return exitOK
	}
	if yes {
		// WHY: a file or dangling symlink at cfgDir/gen fails buildMigratePlan's OpenRoot before applyMigrate runs; refuse on --yes before scanning the target.
		cfgDir := filepath.Dir(gen)
		if code, ok := checkMigrateDirsSafe(lang, stderr, cfgDir, gen, filepath.Join(cfgDir, "backups")); !ok {
			return code
		}
	}
	plan, err := buildMigratePlan(gen, files)
	if err != nil {
		fmt.Fprintln(stderr, domain.ErrMigrateApply(lang, stageScan, err.Error()))
		return exitError
	}
	if !yes {
		printMigratePlanLines(lang, plan, stdout)
	}
	if len(plan.conflict) > 0 {
		printMigrateConflicts(lang, plan.conflict, stderr)
		return exitError
	}
	if !yes {
		fmt.Fprintln(stdout, domain.StoresMigratePlanSummary(lang, strconv.Itoa(len(plan.publish)), gen))
		return exitOK
	}
	return applyMigrate(lang, leg, gen, plan, stdout, stderr)
}

// parseMigrateFlags accepts the bare --yes switch at most once. Any other
// token — a glued --yes=true, -y, --force, a positional — is a usage error,
// and a repeated --yes is refused instead of being read as last-wins.
func parseMigrateFlags(args []string, lang domain.Lang, stdout, stderr io.Writer) (bool, bool) {
	yes := false
	for _, a := range args {
		if a != migrateYesFlag || yes {
			printUsage(stdout, stderr, lang)
			return false, false
		}
		yes = true
	}
	return yes, true
}

// migrateSource locates the legacy store. An absent directory is "nothing to
// migrate" (exit 0); a path that exists but is not a real directory — a
// symlink or a regular file — is a refusal, because migrating through it would
// move something else than the store.
func migrateSource(lang domain.Lang, stdout, stderr io.Writer) (string, int) {
	leg, err := paths.LegacyStoreDir()
	if err != nil {
		fmt.Fprintln(stderr, domain.ErrMigrateApply(lang, stageConfig, err.Error()))
		return "", exitError
	}
	real, err := paths.IsRealDir(leg)
	if err != nil {
		fmt.Fprintln(stderr, domain.ErrMigrateLegacy(lang, leg))
		return "", exitError
	}
	if !real {
		fmt.Fprintln(stdout, domain.StoresMigrateNothing(lang))
		return "", exitOK
	}
	return leg, exitOK
}

// buildMigratePlan classifies every inventory entry against the target store:
// a missing target file is published, an identical copy is already migrated,
// and any other content is a conflict. Bytes decide, never the mere presence
// of the name — that is what makes a retry pick up the remainder.
func buildMigratePlan(gen string, files []migrateFile) (migratePlan, error) {
	root, err := os.OpenRoot(gen)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return migratePlan{publish: files}, nil
		}
		return migratePlan{}, err
	}
	defer func() { _ = root.Close() }()
	plan := migratePlan{publish: make([]migrateFile, 0, len(files))}
	for _, f := range files {
		data, err := root.ReadFile(f.rel)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			plan.publish = append(plan.publish, f)
		case err != nil:
			return migratePlan{}, err
		case sha256.Sum256(data) == f.hash:
			plan.present = append(plan.present, f)
		default:
			plan.conflict = append(plan.conflict, f.rel)
		}
	}
	return plan, nil
}
