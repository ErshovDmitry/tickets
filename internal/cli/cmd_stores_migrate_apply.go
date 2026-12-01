package cli

// T-0256: the write half of `ticket stores migrate` — directories, locks,
// publication and the per-file durability rules. Nothing here decides WHAT to
// migrate (that is the plan in cmd_stores_migrate.go) and nothing here swaps
// the trees (cmd_stores_migrate_backup.go): this file only publishes the
// planned files, one at a time, so a crash or a failure leaves the legacy store
// untouched and the next run continues from the identical-byte check.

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
	"time"

	"ticket/internal/domain"
	"ticket/internal/lock"
)

// applyMigrate performs the second pass. The first pass compared the stores
// byte for byte and aborted on a conflict before any write, so this pass
// publishes, re-verifies the legacy inventory and commits the backup. The locks
// are taken before the first write, and the legacy lock stays held until after
// the commit rename.
func applyMigrate(lang domain.Lang, leg, gen string, plan migratePlan, stdout, stderr io.Writer) int {
	cfgDir := filepath.Dir(gen)
	bakParent := filepath.Join(cfgDir, "backups")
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
		return migrateFail(lang, stderr, stagePublish, strconv.Itoa(published)+": "+err.Error())
	}
	want := append(append([]migrateFile{}, plan.publish...), plan.present...)
	if err := verifyMigrateInventory(leg, want); err != nil {
		return migrateFail(lang, stderr, stageVerify, err.Error())
	}
	if runtime.GOOS == "windows" {
		// Windows refuses to rename a directory that still has an open handle
		// inside it, and the legacy lock file is one (LOCK L24 puts it inside
		// the store). The window this opens is closed by the inventory check
		// just above and by the run lock, which stays held.
		releaseLegacy()
	}
	bak, renamed, err := moveLegacyStore(cfgRoot, filepath.Base(leg), filepath.Join(filepath.Base(cfgDir), "backups"), want)
	cleaned = renamed
	if err != nil {
		return migrateFail(lang, stderr, stageBackup, err.Error())
	}
	fmt.Fprintln(stdout, domain.StoresMigrateApplied(lang, strconv.Itoa(published), bak))
	return exitOK
}

// publishMigratePlan writes every planned file and reports how many were
// published before a failure. Both roots are closed by the caller's deferred
// return, i.e. before the tree swap: Windows refuses to rename a directory
// that still has an open handle inside it.
func publishMigratePlan(leg, gen string, files []migrateFile) (int, error) {
	legRoot, err := os.OpenRoot(leg)
	if err != nil {
		return 0, err
	}
	defer func() { _ = legRoot.Close() }()
	genRoot, err := os.OpenRoot(gen)
	if err != nil {
		return 0, err
	}
	defer func() { _ = genRoot.Close() }()
	for i, f := range files {
		if err := publishMigrateFile(genRoot, legRoot, gen, f); err != nil {
			return i, err
		}
	}
	return len(files), nil
}

// publishMigrateFile writes one ticket into the target store. The sequence is
// fixed (LOCK L19): a uniquely named temp file in the target directory, Sync
// before Close, a no-replace Link onto the final name, then the temp name is
// dropped — target and temp share one inode, so a link that kept the temp name
// would leave two files behind. A failed link never touches an existing target;
// a failed temp removal rolls the link back.
func publishMigrateFile(genRoot, legRoot *os.Root, gen string, f migrateFile) error {
	data, err := legRoot.ReadFile(f.rel)
	if err != nil {
		return err
	}
	dirRel := filepath.Dir(f.rel)
	if dirRel != "." {
		if err := genRoot.MkdirAll(dirRel, migrateTreeDirMode); err != nil {
			return err
		}
	}
	tmpRel, err := writeMigrateTmp(genRoot, dirRel, filepath.Base(f.rel), data)
	if err != nil {
		return err
	}
	tmpPath := filepath.Join(gen, tmpRel)
	if err := migrateLinkFn(tmpPath, filepath.Join(gen, f.rel)); err != nil {
		return errors.Join(err, migrateRemoveTmpFn(tmpPath))
	}
	if err := migrateRemoveTmpFn(tmpPath); err != nil {
		rbErr := genRoot.Remove(f.rel)
		return errors.Join(fmt.Errorf("remove tmp %s: %w", tmpPath, err), rbErr)
	}
	return syncMigrateDir(genRoot, dirRel)
}

// writeMigrateTmp creates the temp file next to its target and returns its
// store-relative name. The name carries the pid and the nanosecond clock, and an
// EEXIST left by a concurrent run is retried with a fresh name (the store
// tmpfile.go precedent). A write, sync or close failure removes the temp file.
func writeMigrateTmp(root *os.Root, dirRel, base string, data []byte) (string, error) {
	var f *os.File
	rel := ""
	for range migrateTmpAttempts {
		rel = filepath.Join(dirRel, migrateTmpName(base))
		var err error
		if f, err = root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, migrateFileMode); err == nil {
			break
		} else if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	if f == nil {
		return "", fmt.Errorf("%s: %w", rel, fs.ErrExist)
	}
	if _, err := f.Write(data); err != nil {
		return "", scrubMigrateTmp(err, f, rel, root)
	}
	if err := f.Sync(); err != nil {
		return "", scrubMigrateTmp(err, f, rel, root)
	}
	if err := f.Close(); err != nil {
		return "", scrubMigrateTmp(err, nil, rel, root)
	}
	return rel, nil
}

// scrubMigrateTmp best-effort closes f (nil-safe) and removes the temp name,
// joining the cause with the cleanup errors (the registry scrubTmp precedent).
func scrubMigrateTmp(cause error, f *os.File, rel string, root *os.Root) error {
	errs := []error{cause}
	if f != nil {
		if cerr := f.Close(); cerr != nil {
			errs = append(errs, fmt.Errorf("close %s: %w", rel, cerr))
		}
	}
	if rerr := root.Remove(rel); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
		errs = append(errs, fmt.Errorf("remove %s: %w", rel, rerr))
	}
	return errors.Join(errs...)
}

// migrateTmpName renders a temp name that cannot collide with another process
// (pid) or with the previous file of the same run (nanoseconds).
func migrateTmpName(base string) string {
	return migrateTmpPrefix + base + "." + strconv.Itoa(os.Getpid()) + "-" +
		strconv.FormatInt(time.Now().UnixNano(), 10) + ".tmp"
}

// syncMigrateDir flushes one directory of the target store so a published name
// survives a crash; "." is the store root itself. Windows refuses to flush a
// directory handle (ERROR_ACCESS_DENIED), so the call is a no-op there and the
// per-file syncs stay the durability barrier.
func syncMigrateDir(root *os.Root, dirRel string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	f, err := root.Open(dirRel)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return f.Sync()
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
