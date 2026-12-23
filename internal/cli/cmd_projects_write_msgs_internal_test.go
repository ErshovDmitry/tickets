package cli

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"testing"

	"ticket/internal/domain"
	"ticket/internal/paths"
)

func TestProjectsWriteErrorMapping(t *testing.T) {
	const cfgPath = "/cfg/ticket"
	errNoPerm := &os.PathError{Op: "open", Path: cfgPath, Err: syscall.EACCES}
	boom := errors.New("boom")
	notRealDirErr := fmt.Errorf("%w: %w", paths.ErrRegistryWrite, &paths.RegistryError{
		Kind: paths.ErrNotRealDir, Path: cfgPath,
	})
	writeWrap := func(cause error) error {
		return fmt.Errorf("%w: %w", paths.ErrRegistryWrite, &paths.RegistryError{
			Kind: paths.ErrRegistryWrite, Path: cfgPath, Cause: cause,
		})
	}
	untypedWriteErr := fmt.Errorf("%w: plain", paths.ErrRegistryWrite)
	causeFallbackErr := writeWrap(nil)
	unknownErr := errors.New("unrelated")

	tests := []struct {
		name string
		err  error
		want string
	}{
		{"unsafe config dir", notRealDirErr, domain.ErrRegistryConfigDirUnsafe(domain.LangEN, cfgPath)},
		{"write failed with path error", writeWrap(errNoPerm), domain.ErrRegistryWriteFailed(domain.LangEN, cfgPath, syscall.EACCES)},
		{"write failed with plain cause", writeWrap(boom), domain.ErrRegistryWriteFailed(domain.LangEN, cfgPath, boom)},
		{"write failed with nil cause falls back to err", causeFallbackErr, domain.ErrRegistryWriteFailed(domain.LangEN, cfgPath, causeFallbackErr)},
		{"untyped write error falls back to load mapping", untypedWriteErr, registryLoadError(domain.LangEN, untypedWriteErr)},
		{"unrelated error falls back to load mapping", unknownErr, registryLoadError(domain.LangEN, unknownErr)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := projectsWriteError(domain.LangEN, tt.err); got != tt.want {
				t.Errorf("projectsWriteError() = %q, want %q", got, tt.want)
			}
		})
	}
}
