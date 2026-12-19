// registry_write.go implements the only registry mutation path (plan C2/D2):
// one locked read-modify-write cycle that ends in a temp-file + rename
// replacement. A broken registry is never overwritten, a failed write leaves
// the previous bytes untouched and no temp file behind.
package paths

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"ticket/internal/lock"
)

const (
	// registryWriteVersion is the schema every mutation produces: reads
	// accept 1 and 2, writes always emit 2 (plan C2/L2).
	registryWriteVersion = 2
	// registryLockFileName serialises read-modify-write cycles on the
	// registry. It lives next to the registry and is never removed: unlinking
	// a held lock lets a second writer create a new file and enter the
	// critical section with the first one (plan C2/Q7).
	registryLockFileName = registryFileName + ".lock"
	// registryTmpPattern names the temp file: os.CreateTemp replaces the last
	// '*' with a random string, so concurrent writers never collide.
	registryTmpPattern = registryFileName + ".*.tmp"
	// registryDirMode is the config directory mode (Unix only; on Windows the
	// %APPDATA% tree inherits the user's ACL and the bits do not apply).
	registryDirMode = 0o700
)

// renameFile is the atomic-replace seam. os.Rename is an atomic replace on
// Unix only; the Windows build installs renameWithRetry, which retries the
// transient sharing errors an AV scanner or indexer provokes
// (registry_write_windows.go).
var renameFile = os.Rename

// SaveRegistry runs one serially locked read-modify-write cycle on the
// registry and returns the resulting document. The order is fixed (plan C2):
// make sure the config directory exists (ensureRegistryDir refuses a symlink
// before anything is touched), take the exclusive lock on ticket.json.lock,
// load and strictly validate the current file, let mutate change the loaded
// registry, re-validate the entries and replace the file atomically.
//
// A load failure aborts before anything is written, so a broken registry
// stays byte-identical. A mutate error aborts the same way. The lock is
// released through defer; the lock file itself is left in place.
func SaveRegistry(mutate func(*Registry) error) (*Registry, error) {
	path, err := RegistryPath()
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	if err := ensureRegistryDir(dir); err != nil {
		return nil, registryDirError(dir, err)
	}
	release, err := lock.Acquire(filepath.Join(dir, registryLockFileName))
	if err != nil {
		return nil, writeError(dir, err)
	}
	defer func() { _ = release() }()
	registry, err := LoadRegistry()
	if err != nil {
		return nil, err
	}
	if err := mutate(registry); err != nil {
		return nil, err
	}
	normalizeProjectNames(registry)
	if err := ValidateProjects(registry.Projects); err != nil {
		return nil, err
	}
	if err := writeRegistry(path, registry); err != nil {
		return nil, err
	}
	return registry, nil
}

// normalizeProjectNames trims the whitespace decodeProjects strips on read.
// Validating or storing the raw value would let " alpha " through and the
// next load would see "alpha": one project, two names, a phantom duplicate.
func normalizeProjectNames(registry *Registry) {
	for i := range registry.Projects {
		registry.Projects[i].Name = strings.TrimSpace(registry.Projects[i].Name)
	}
}

// ensureRegistryDir creates the config directory when it is missing and
// narrows an existing one to registryDirMode. WHY: os.MkdirAll and os.Chmod
// follow a symlink, so a link planted at os.UserConfigDir()/ticket would put
// ticket.json and its lock file into the link target and narrow that
// directory's mode — the path is therefore Lstat-checked (IsRealDir, the
// validArchiveDir precedent) and a symlink or a regular file is refused
// before any mutation (T-0011). Residual TOCTOU window between the Lstat and
// the mutations below is accepted, like every other path check in the
// package: whoever can plant that link already owns the config parent.
func ensureRegistryDir(dir string) error {
	real, err := IsRealDir(dir)
	if err != nil {
		return err
	}
	if !real {
		// WHY: MkdirAll applies registryDirMode exactly when it creates the
		// directory, so a fresh directory is already 0700 and needs no
		// tightening; only a pre-existing one can carry group/other bits.
		return os.MkdirAll(dir, registryDirMode)
	}
	return tightenDirMode(dir)
}

// registryDirError classifies a failure of ensureRegistryDir: an unsafe path
// (IsRealDir's ErrNotRealDir — a symlink or a regular file) keeps that kind,
// so the CLI renders the localized refusal; an I/O failure stays a plain
// write error (T-0011).
func registryDirError(dir string, cause error) error {
	if errors.Is(cause, ErrNotRealDir) {
		return kindedWriteError(ErrNotRealDir, dir, cause)
	}
	return writeError(dir, cause)
}

// tightenDirMode narrows an existing config directory. MkdirAll applies the
// mode only when it creates the directory, so a directory an earlier version
// (or the general store) created as 0755 would keep its group and other bits
// under a 0600 registry file; the write path closes that gap.
func tightenDirMode(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0o077 == 0 {
		return nil
	}
	return os.Chmod(dir, registryDirMode) // #nosec G302 -- a directory mode, not a file mode: 0700 is the tightest mode a directory can carry (execute bit required to enter it)
}

// writeRegistry renders the v2 document and replaces path atomically.
func writeRegistry(path string, registry *Registry) error {
	data, err := marshalRegistry(registry)
	if err != nil {
		return writeError(path, err)
	}
	return replaceFile(path, data)
}

// marshalRegistry renders the v2 document. It is built from the tagged DTOs
// on purpose: Project and Registry carry no JSON tags and no version, so
// marshalling them directly would drop "version" and "history" (plan C2a).
func marshalRegistry(registry *Registry) ([]byte, error) {
	projects := make([]projectJSON, 0, len(registry.Projects))
	for _, p := range registry.Projects {
		projects = append(projects, projectJSON(p))
	}
	history := registry.History
	if history == nil {
		history = []HistoryEntry{}
	}
	projectsRaw, err := json.Marshal(projects)
	if err != nil {
		return nil, fmt.Errorf("marshal projects: %w", err)
	}
	historyRaw, err := json.Marshal(history)
	if err != nil {
		return nil, fmt.Errorf("marshal history: %w", err)
	}
	return json.MarshalIndent(registryFile{
		Version:  registryWriteVersion,
		Projects: projectsRaw,
		History:  historyRaw,
	}, "", "  ")
}

// replaceFile writes data to a temp file in the target's directory and
// renames it over the target, so a reader never observes a partial registry.
// The temp file is 0600 (os.CreateTemp) and is removed on every failure path.
// The document gets a trailing newline so the file stays a valid text file.
func replaceFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), registryTmpPattern)
	if err != nil {
		return writeError(path, err)
	}
	if err := writeTempFile(tmp, append(data, '\n')); err != nil {
		return writeError(path, err)
	}
	if err := renameFile(tmp.Name(), path); err != nil {
		return writeError(path, scrubTmp(err, nil, tmp.Name()))
	}
	return nil
}

// writeTempFile writes, syncs and closes f. On failure it closes f and
// removes the temp file so no partial registry survives.
func writeTempFile(f *os.File, data []byte) error {
	name := f.Name()
	if _, err := f.Write(data); err != nil {
		return scrubTmp(err, f, name)
	}
	if err := f.Sync(); err != nil {
		return scrubTmp(err, f, name)
	}
	if err := f.Close(); err != nil {
		return scrubTmp(err, nil, name)
	}
	return nil
}

// scrubTmp best-effort closes f (nil-safe) and removes the temp file,
// joining the cause with the cleanup errors. Removing an absent file is not
// an error.
func scrubTmp(cause error, f *os.File, name string) error {
	errs := []error{cause}
	if f != nil {
		if cerr := f.Close(); cerr != nil {
			errs = append(errs, fmt.Errorf("close %s: %w", name, cerr))
		}
	}
	if rerr := os.Remove(name); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
		errs = append(errs, fmt.Errorf("remove %s: %w", name, rerr))
	}
	return errors.Join(errs...)
}

// writeError wraps a write-path failure with ErrRegistryWrite and the typed
// registry error carrying the offending path and the underlying cause.
func writeError(path string, cause error) error {
	return kindedWriteError(ErrRegistryWrite, path, cause)
}

// kindedWriteError is writeError with the granular kind spelled out: an
// unsafe config directory keeps IsRealDir's ErrNotRealDir kind, so callers
// can render a localized refusal instead of a generic write failure (T-0011).
func kindedWriteError(kind error, path string, cause error) error {
	return fmt.Errorf("%w: %w", ErrRegistryWrite, &RegistryError{
		Kind: kind, Path: path, Cause: cause,
		reason: fmt.Sprintf("write %s: %v", path, cause),
	})
}
