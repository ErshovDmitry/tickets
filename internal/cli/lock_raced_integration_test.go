package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"ticket/internal/domain"
	"ticket/internal/lock"
)

const (
	lockSwapWait     = 5 * time.Second
	lockSwapFilePerm = 0o600
)

func replaceHeldLock(lockPath string) error {
	deadline := time.Now().Add(lockSwapWait)
	for time.Now().Before(deadline) {
		release, err := lock.TryAcquire(lockPath)
		if err == nil {
			_ = release()
			continue
		}
		if !errors.Is(err, lock.ErrLocked) {
			continue
		}
		tmpPath := lockPath + ".swap"
		if werr := os.WriteFile(tmpPath, nil, lockSwapFilePerm); werr != nil {
			return werr
		}
		if rerr := os.Rename(tmpPath, lockPath); rerr != nil {
			return rerr
		}
		return nil
	}
	return errors.New("timed out waiting for held .lock to swap")
}

func runTicketForLockTest(dir string, lang domain.Lang, args ...string) (int, string, string) {
	env := map[string]string{
		"TICKETS_DIR": dir,
		"TICKET_LANG": string(lang),
		"TICKET_WHO":  "tester",
	}
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"-C", dir}, args...), env, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func seedTicketForLockTest(t *testing.T, dir string, lang domain.Lang) {
	t.Helper()
	if code, _, errOut := runTicketForLockTest(dir, lang, "new", "lock race seed"); code != exitOK {
		t.Fatalf("seed new: rc=%d stderr=%q, want exit 0", code, errOut)
	}
}

// WHY: production resolves store dirs through filepath.EvalSymlinks
// (resolveExplicit in internal/paths), so tests must resolve dirs too for
// normalized path comparisons to hold when TempDir contains symlinks.
func resolveStoreDir(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("EvalSymlinks(%q): %v", path, err)
	}
	return resolved
}

func TestLockRacedWarningOnSet(t *testing.T) {
	cfgRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(cfgRoot, "xdg"))
	t.Setenv("HOME", filepath.Join(cfgRoot, "home"))
	t.Setenv("AppData", filepath.Join(cfgRoot, "AppData"))
	cleanDir := resolveStoreDir(t, t.TempDir())
	seedTicketForLockTest(t, cleanDir, domain.LangEN)
	cleanCode, cleanOut, cleanErr := runTicketForLockTest(cleanDir, domain.LangEN, "set", "1", "wip", "clean")
	if cleanCode != exitOK || cleanErr != "" {
		t.Fatalf("baseline clean set: rc=%d stderr=%q, want 0 and empty stderr", cleanCode, cleanErr)
	}
	wantCleanOut := strings.ReplaceAll(cleanOut, cleanDir, "<DIR>")
	for _, lang := range []domain.Lang{domain.LangEN, domain.LangRU} {
		t.Run("swapped lock "+string(lang), func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("Windows cannot unlink an open lock file")
			}
			dir := resolveStoreDir(t, t.TempDir())
			seedTicketForLockTest(t, dir, lang)
			swapped := make(chan error, 1)
			go func() { swapped <- replaceHeldLock(filepath.Join(dir, ".lock")) }()
			code, out, errOut := runTicketForLockTest(dir, lang, "set", "1", "wip", "swap")
			if serr := <-swapped; serr != nil {
				t.Fatalf("lock swap observer: %v", serr)
			}
			wantWarn := domain.WarnLockRaced(lang) + "\n"
			if code != exitOK {
				t.Fatalf("swapped set: rc=%d, want 0; stderr=%q", code, errOut)
			}
			if errOut != wantWarn || strings.Count(errOut, "\n") != 1 {
				t.Fatalf("swapped set: stderr=%q, want exact single line %q", errOut, wantWarn)
			}
			if gotOut := strings.ReplaceAll(out, dir, "<DIR>"); gotOut != wantCleanOut {
				t.Fatalf("swapped set stdout=%q, want unchanged clean stdout %q", gotOut, wantCleanOut)
			}
			t.Logf("swapped set (%s): rc=%d stderr=%q stdout=%q", lang, code, errOut, out)
		})
	}
	t.Run("intact lock prints no warning", func(t *testing.T) {
		dir := resolveStoreDir(t, t.TempDir())
		seedTicketForLockTest(t, dir, domain.LangEN)
		code, out, errOut := runTicketForLockTest(dir, domain.LangEN, "set", "1", "wip", "clean")
		if code != exitOK || errOut != "" {
			t.Fatalf("intact set: rc=%d stderr=%q, want 0 and empty stderr", code, errOut)
		}
		if gotOut := strings.ReplaceAll(out, dir, "<DIR>"); gotOut != wantCleanOut {
			t.Fatalf("intact set stdout=%q, want %q", gotOut, wantCleanOut)
		}
	})
}

func TestLockRacedWarningOnSetSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires privileges on Windows")
	}
	cfgRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(cfgRoot, "xdg"))
	t.Setenv("HOME", filepath.Join(cfgRoot, "home"))
	t.Setenv("AppData", filepath.Join(cfgRoot, "AppData"))
	cleanDir := resolveStoreDir(t, t.TempDir())
	seedTicketForLockTest(t, cleanDir, domain.LangEN)
	cleanCode, cleanOut, cleanErr := runTicketForLockTest(cleanDir, domain.LangEN, "set", "1", "wip", "clean")
	if cleanCode != exitOK || cleanErr != "" {
		t.Fatalf("baseline clean set: rc=%d stderr=%q, want 0 and empty stderr", cleanCode, cleanErr)
	}
	wantCleanOut := strings.ReplaceAll(cleanOut, cleanDir, "<DIR>")
	realDir := resolveStoreDir(t, t.TempDir())
	linkDir := filepath.Join(t.TempDir(), "store-link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatalf("symlink %q -> %q: %v", linkDir, realDir, err)
	}
	resolvedLink := resolveStoreDir(t, linkDir)
	if resolvedLink == linkDir {
		t.Fatalf("symlink %q resolved to itself, want target dir", linkDir)
	}
	seedTicketForLockTest(t, linkDir, domain.LangEN)
	code, out, errOut := runTicketForLockTest(linkDir, domain.LangEN, "set", "1", "wip", "clean")
	if code != exitOK || errOut != "" {
		t.Fatalf("symlink intact set: rc=%d stderr=%q, want 0 and empty stderr", code, errOut)
	}
	if gotOut := strings.ReplaceAll(out, resolvedLink, "<DIR>"); gotOut != wantCleanOut {
		t.Fatalf("symlink intact set stdout=%q, want %q (raw link=%q)", gotOut, wantCleanOut, linkDir)
	}
}
