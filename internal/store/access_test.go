package store

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// WHY: same swap idiom as swapLink/swapRemove — the seam is restored in t.Cleanup so every other test keeps the production probe.
func swapAccessCheck(t *testing.T, fn func(string) (bool, error)) {
	t.Helper()
	orig := accessCheck
	accessCheck = fn
	t.Cleanup(func() { accessCheck = orig })
}

func TestSourceReadable_InjectedOutcomes(t *testing.T) {
	cases := []struct {
		name string
		ok   bool
		err  error
		want bool
	}{
		{"probe ok", true, nil, true},
		{"probe denies without error", false, nil, false},
		{"permission denied", false, syscall.EACCES, false},
		{"arbitrary failure", false, errors.New("injected"), false},
		{"failure overrides readable", true, errors.New("injected"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			swapAccessCheck(t, func(string) (bool, error) { return tc.ok, tc.err })
			if got := SourceReadable("T-0001-open.md"); got != tc.want {
				t.Fatalf("SourceReadable = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSourceReadable_RealFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "T-0001-open.md")
	if err := os.WriteFile(path, []byte("body"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !SourceReadable(path) {
		t.Fatal("SourceReadable = false for a readable file, want true")
	}
}

func TestSourceReadable_Chmod000(t *testing.T) {
	// WHY: Windows stores no POSIX mode bits, so chmod 000 leaves the file readable; the denial case on Windows is covered by access_windows_test.go.
	skipWindowsPOSIXMode(t)
	if os.Geteuid() == 0 {
		t.Skip("root bypasses mode bits, so chmod 000 cannot deny read")
	}
	path := filepath.Join(t.TempDir(), "T-0001-open.md")
	if err := os.WriteFile(path, []byte("body"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	if SourceReadable(path) {
		t.Fatal("SourceReadable = true for a chmod 000 file, want false")
	}
}
