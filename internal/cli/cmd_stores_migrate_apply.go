package cli

// T-0256: the write half of `ticket stores migrate` — directories, locks and
// the orchestration of the second pass. Nothing here decides WHAT to migrate
// (that is the plan in cmd_stores_migrate.go), nothing here publishes a byte
// (cmd_stores_migrate_publish.go) and nothing here swaps the trees
// (cmd_stores_migrate_backup.go): this file takes the locks, publishes the
// planned files in order, re-verifies the legacy inventory and commits the
// backup, so a crash or a failure leaves the legacy store untouched and the
// next run continues from the identical-byte check.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"

	"ticket/internal/domain"
	"ticket/internal/lock"
	"ticket/internal/paths"
)

// applyMigrate performs the second pass. The first pass compared the stores
// byte for byte and aborted on a conflict before any write, so this pass
// publishes, re-verifies the legacy inventory and commits the backup. The locks
// are taken before the first write, and the legacy lock stays held until after
// the commit rename.
func applyMigrate(lang domain.Lang, leg, gen string, plan migratePlan, stdout, stderr io.Writer) int {
	cfgDir := filepath.Dir(gen)
	bakParent := filepath.Join(cfgDir, "backups")
	if code, ok := checkMigrateDirsSafe(lang, stderr, cfgDir, gen, bakParent); !ok {
		return code
	}
	if err := ensureMigrateDirs(cfgDir, gen, bakParent); err != nil {
		return migrateFail(lang, stderr, stagePrepare, err.Error())
	}
	cfgRoot, err := os.OpenRoot(filepath.Dir(cfgDir))
	if err != nil {
		return migrateFail(lang, stderr, stagePrepare, err.Error())
	}
	defer func() { _ = cfgRoot.Close() }()
	release, releaseLegacy, err := acquireMigrateLocks(leg, cfgDir, gen)
	if err != nil {
		return migrateFail(lang, stderr, stageLock, err.Error())
	}
	cleaned := false
	defer func() {
		release()
		if !cleaned {
			// The legacy store still holds the lock file this run created.
			// On a failure that file would refuse every retry (an existing
			// lock means an older binary writes), and after a cross-device
			// move it would be all that is left of the store — either way it
			// goes now that the lock is released.
			removeLegacyLockFile(leg)
		}
	}()
	published, err := publishMigratePlan(leg, gen, plan.publish)
	if err != nil {
		return failMigratePublish(lang, plan, published, err, stderr)
	}
	want := append(append([]migrateFile{}, plan.publish...), plan.present...)
	if err := verifyMigrateInventory(leg, want); err != nil {
		return migrateFail(lang, stderr, stageVerify, err.Error())
	}
	var relockLegacy func() (func(), error)
	if runtime.GOOS == "windows" {
		// Windows refuses to rename a directory that still has an open handle
		// inside it, and the legacy lock file is one (LOCK L24 puts it inside
		// the store). The window this opens is closed by the inventory check
		// just above and by the run lock, which stays held; the copy fallback
		// takes the legacy lock again before it deletes anything (LOCK L25).
		releaseLegacy()
		relockLegacy = func() (func(), error) {
			release, err := lock.TryAcquire(filepath.Join(leg, migrateLockName))
			if err != nil {
				return nil, err
			}
			return func() { _ = release() }, nil
		}
	}
	bak, renamed, err := moveLegacyStore(cfgRoot, filepath.Base(leg), filepath.Join(filepath.Base(cfgDir), "backups"), want, relockLegacy)
	cleaned = renamed
	if err != nil {
		return failMigrateBackup(lang, err, stderr)
	}
	fmt.Fprintln(stdout, domain.StoresMigrateApplied(lang, strconv.Itoa(published), bak))
	return exitOK
}

// failMigratePublish reports a failed publication. A name that appeared in the
// target store after the byte comparison is a conflict, not an internal failure
// (LOCK L4), so it is reported the same way the first pass reports one; every
// other failure names how much was published and how much is left, so a retry
// knows what it is completing.
func failMigratePublish(lang domain.Lang, plan migratePlan, published int, err error, stderr io.Writer) int {
	var conflict *migrateConflictError
	if errors.As(err, &conflict) {
		printMigrateConflicts(lang, []string{conflict.rel}, stderr)
		return exitError
	}
	detail := fmt.Sprintf("published %d, remaining %d: %s", published, len(plan.publish)-published, err)
	return migrateFail(lang, stderr, stagePublish, detail)
}

// failMigrateBackup reports a failed changeover. A post-commit failure is not
// the same story as a refused rename: the migration is applied and the backup
// exists, so the stage says the run stopped after the commit and the detail
// names the backup and what is left to fix.
func failMigrateBackup(lang domain.Lang, err error, stderr io.Writer) int {
	var post *postCommitMigrateError
	if errors.As(err, &post) {
		return migrateFail(lang, stderr, stagePostCommit, post.Error())
	}
	return migrateFail(lang, stderr, stageBackup, err.Error())
}

// checkMigrateDirsSafe refuses a symlink or a regular file at any of the three
// migration directories before ensureMigrateDirs creates or chmods anything:
// IsRealDir answers (false, nil) for an absent path, which MkdirAll may create.
func checkMigrateDirsSafe(lang domain.Lang, stderr io.Writer, dirs ...string) (int, bool) {
	for _, dir := range dirs {
		_, err := paths.IsRealDir(dir)
		switch {
		case errors.Is(err, paths.ErrNotRealDir):
			fmt.Fprintln(stderr, domain.ErrMigrateConfigDirUnsafe(lang, dir))
			return exitError, false
		case err != nil:
			return migrateFail(lang, stderr, stagePrepare, err.Error()), false
		}
	}
	return exitOK, true
}

// ensureMigrateDirs creates the config directory, the target store and the
// backup parent, then narrows their modes: MkdirAll applies a mode only when it
// creates the directory, so a tree an earlier version left at 0755 would keep
// its group and other bits (the registry_write.go tightenDirMode precedent).
func ensureMigrateDirs(cfgDir, gen, bakParent string) error {
	for _, dir := range []string{cfgDir, gen, bakParent} {
		if err := os.MkdirAll(dir, migrateDirMode); err != nil {
			return err
		}
		if err := tightenMigrateDir(dir); err != nil {
			return err
		}
	}
	return nil
}

// tightenMigrateDir narrows an existing directory to the private config mode.
// The stat and the chmod go through os.Root, so the target stays inside the
// named tree and the mode check cannot race a symlink swap; the chmod carries
// no suppression because os.Root is the sanitizer the linter asks for.
func tightenMigrateDir(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	info, err := root.Stat(".")
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0o077 == 0 {
		return nil
	}
	return root.Chmod(".", migrateDirMode)
}

// acquireMigrateLocks takes the three migration locks in a fixed order: the run
// lock in the config directory, the target store lock and the legacy store lock.
// The legacy lock file must not exist beforehand — an existing one means an
// older binary may be writing that store — and TryAcquire creates it. Both
// returned releases are idempotent; releaseLegacy may be called early (Windows
// cannot rename a directory with an open handle inside it) and releaseAll drops
// whatever is left.
func acquireMigrateLocks(leg, cfgDir, gen string) (releaseAll, releaseLegacy func(), err error) {
	legLock := filepath.Join(leg, migrateLockName)
	if _, err := os.Lstat(legLock); err == nil {
		return nil, nil, fmt.Errorf("%s: %w", legLock, lock.ErrLocked)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	paths := []string{
		filepath.Join(cfgDir, migrateRunLockName),
		filepath.Join(gen, migrateLockName),
		legLock,
	}
	releases := make([]func() error, 0, len(paths))
	for _, path := range paths {
		release, err := lock.TryAcquire(path)
		if err != nil {
			releaseLocks(releases)
			return nil, nil, err
		}
		releases = append(releases, release)
	}
	last := len(releases) - 1
	var allOnce, legacyOnce sync.Once
	releaseLegacy = func() { legacyOnce.Do(func() { _ = releases[last]() }) }
	releaseAll = func() {
		allOnce.Do(func() {
			releaseLegacy()
			releaseLocks(releases[:last])
		})
	}
	return releaseAll, releaseLegacy, nil
}

// releaseLocks drops the given locks in reverse order and ignores the per-lock
// errors: a lock that cannot be released is already closed by the process exit,
// and the migration result must not be decided by it.
func releaseLocks(releases []func() error) {
	for _, release := range slices.Backward(releases) {
		_ = release()
	}
}

// removeLegacyLockFile restores the pre-run state of a failed migration: the
// lock file this run created is dropped and the now-empty directory removed.
// Only the cleanup path calls it — a committed run keeps the file, which travels
// to the backup with the rest of the tree.
func removeLegacyLockFile(leg string) {
	if err := os.Remove(filepath.Join(leg, migrateLockName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return
	}
	_ = os.Remove(leg)
}
