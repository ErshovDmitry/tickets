package cli

// T-0256: the publication half of `ticket stores migrate` — one planned file at
// a time, with the durability and no-replace rules of LOCK L19. Nothing here
// decides what to publish (cmd_stores_migrate.go) or swaps the trees
// (cmd_stores_migrate_backup.go).

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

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

// migrateConflictError reports a target name that appeared between the byte
// comparison of the first pass and the publication: the run must stop with the
// conflict report, not with an internal publish failure (LOCK L4).
type migrateConflictError struct {
	rel   string
	scrub error
}

// Error renders the conflict and, when the temp name could not be dropped, the
// cleanup failure — never a silence.
func (e *migrateConflictError) Error() string {
	if e.scrub == nil {
		return fmt.Sprintf("%s: %s", e.rel, fs.ErrExist)
	}
	return fmt.Sprintf("%s: %s (%s)", e.rel, fs.ErrExist, e.scrub)
}

// Unwrap keeps errors.Is(err, fs.ErrExist) true for the caller.
func (e *migrateConflictError) Unwrap() error { return fs.ErrExist }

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
		scrub := migrateRemoveTmpFn(tmpPath)
		if errors.Is(err, fs.ErrExist) {
			return &migrateConflictError{rel: f.rel, scrub: scrub}
		}
		return errors.Join(err, scrub)
	}
	return dropMigrateTmp(genRoot, tmpPath, f.rel)
}

// dropMigrateTmp removes the published temp name and rolls the link back when
// it cannot. A successful rollback retries the removal best-effort, so the
// published bytes never survive only under a temp name (the store_write.go
// precedent); both cleanup failures are joined with the cause.
func dropMigrateTmp(genRoot *os.Root, tmpPath, rel string) error {
	err := migrateRemoveTmpFn(tmpPath)
	if err == nil {
		return syncMigrateDir(genRoot, filepath.Dir(rel))
	}
	rbErr := genRoot.Remove(rel)
	if rbErr != nil {
		return errors.Join(fmt.Errorf("remove tmp %s: %w", tmpPath, err), rbErr)
	}
	return errors.Join(fmt.Errorf("remove tmp %s: %w", tmpPath, err), migrateRemoveTmpFn(tmpPath))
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
