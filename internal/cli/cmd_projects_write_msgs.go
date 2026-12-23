package cli

// T-0255: localization of the registry write path — the failure mapping of
// a paths.SaveRegistry error and the Q4 success line. Kept apart from
// cmd_projects_write.go so both files stay readable and inside the
// 300-line budget.

import (
	"errors"
	"fmt"
	"io"
	"os"

	"ticket/internal/domain"
	"ticket/internal/paths"
)

// projectsWriteFailure prints the localized report of a failed write and
// returns exitError. An unknown project and a no-op edit carry their own
// refusals; everything else goes through projectsWriteError.
func projectsWriteFailure(lang domain.Lang, name string, stderr io.Writer, err error) int {
	switch {
	case errors.Is(err, errProjectsNotFound):
		fmt.Fprintln(stderr, domain.ErrRegistryProjectNotFound(lang, name))
	case errors.Is(err, paths.ErrRegistryNoChange):
		fmt.Fprintln(stderr, domain.ErrRegistryNoChange(lang, name))
	default:
		fmt.Fprintln(stderr, projectsWriteError(lang, err))
	}
	return exitError
}

// projectsWriteError localizes a registry write failure. An unsafe config
// directory — a symlink or a regular file where the directory belongs, refused
// before any mutation (T-0011) — renders the localized unsafe-config-directory
// refusal naming that path (T-0022). A typed paths.RegistryError of the write
// kind names the config path once and the bare errno (an *os.PathError is
// stripped, the registryLoadError precedent); validation and read failures
// reuse the read-path mapping, so a refused write reports exactly what a
// broken read would.
func projectsWriteError(lang domain.Lang, err error) string {
	if re, ok := errors.AsType[*paths.RegistryError](err); ok && errors.Is(err, paths.ErrNotRealDir) {
		return domain.ErrRegistryConfigDirUnsafe(lang, re.Path)
	}
	if errors.Is(err, paths.ErrRegistryWrite) {
		if re, ok := errors.AsType[*paths.RegistryError](err); ok {
			cause := re.Cause
			if pe, ok := errors.AsType[*os.PathError](cause); ok {
				cause = pe.Err
			}
			if cause == nil {
				cause = err
			}
			return domain.ErrRegistryWriteFailed(lang, re.Path, cause)
		}
	}
	return registryLoadError(lang, err)
}

// projectsSuccess renders the Q4 success line for one write. The timestamps
// go through domain.RegistryTimestamp, so an entry loaded from a v1
// registry (no created_at) renders the localized "unknown" instead of an
// empty gap.
func projectsSuccess(lang domain.Lang, sub string, entry paths.Project) string {
	created := domain.RegistryTimestamp(lang, entry.CreatedAt)
	updated := domain.RegistryTimestamp(lang, entry.UpdatedAt)
	switch sub {
	case projectsAdd:
		return domain.MsgRegistryAdded(lang, entry.Name, created, updated)
	case projectsEdit:
		return domain.MsgRegistryUpdated(lang, entry.Name, created, updated)
	}
	return domain.MsgRegistryRemoved(lang, entry.Name)
}
