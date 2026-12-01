package paths

// T-0256: tests for the pre-T-0249 store naming and detection. Every fixture
// lives in t.TempDir() behind the userConfigDir seam, so no test reads or
// writes the real ~/.config/tickets or ~/.config/ticket.

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// legacyDir returns the sandboxed legacy store path under configDir, which has
// the same shape os.UserConfigDir() gives it.
func legacyDir(configDir string) string {
	return filepath.Join(configDir, "tickets")
}

// TestLegacyStoreDir covers the path shape and the unavailable config home.
func TestLegacyStoreDir(t *testing.T) {
	configDir := withConfigDir(t)
	got, err := LegacyStoreDir()
	if err != nil {
		t.Fatalf("LegacyStoreDir: unexpected error: %v", err)
	}
	if want := legacyDir(configDir); got != want {
		t.Errorf("LegacyStoreDir = %q, want %q", got, want)
	}

	breakConfigDir(t)
	if _, err := LegacyStoreDir(); err == nil {
		t.Fatal("LegacyStoreDir without a config home: expected an error, got nil")
	}
}

// TestLegacyStoreFound covers the detection matrix: an absent store, a real
// directory, a symlink to one and a regular file all resolve to found/not
// found without reading a single entry.
func TestLegacyStoreFound(t *testing.T) {
	t.Run("absent", func(t *testing.T) {
		withConfigDir(t)
		if path, found := LegacyStoreFound(); found || path != "" {
			t.Errorf("LegacyStoreFound = (%q, %v), want (\"\", false)", path, found)
		}
	})

	t.Run("real directory", func(t *testing.T) {
		configDir := withConfigDir(t)
		dir := legacyDir(configDir)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		path, found := LegacyStoreFound()
		if !found || path != dir {
			t.Errorf("LegacyStoreFound = (%q, %v), want (%q, true)", path, found, dir)
		}
	})

	t.Run("empty directory is still found", func(t *testing.T) {
		configDir := withConfigDir(t)
		dir := legacyDir(configDir)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if _, found := LegacyStoreFound(); !found {
			t.Error("LegacyStoreFound: an empty store must still be reported")
		}
	})

	t.Run("regular file", func(t *testing.T) {
		configDir := withConfigDir(t)
		if err := os.MkdirAll(configDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(legacyDir(configDir), []byte("not a store"), 0o600); err != nil {
			t.Fatal(err)
		}
		if path, found := LegacyStoreFound(); found || path != "" {
			t.Errorf("LegacyStoreFound = (%q, %v), want (\"\", false)", path, found)
		}
	})

	t.Run("symlink", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symlink creation needs a privilege on windows")
		}
		configDir := withConfigDir(t)
		target := filepath.Join(t.TempDir(), "elsewhere")
		if err := os.MkdirAll(target, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, legacyDir(configDir)); err != nil {
			t.Fatal(err)
		}
		if path, found := LegacyStoreFound(); found || path != "" {
			t.Errorf("LegacyStoreFound = (%q, %v), want (\"\", false)", path, found)
		}
	})
}

// TestLegacyStoreFoundUnavailableConfig pins the "no config home" behaviour:
// the hint stays silent instead of guessing a path.
func TestLegacyStoreFoundUnavailableConfig(t *testing.T) {
	breakConfigDir(t)
	if path, found := LegacyStoreFound(); found || path != "" {
		t.Errorf("LegacyStoreFound = (%q, %v), want (\"\", false)", path, found)
	}
}
