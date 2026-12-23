package cli_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMigrateRefusesSymlinkedConfigDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation needs a privilege on windows")
	}
	for _, tc := range []struct {
		lang string
		want string
	}{
		{"en", "ticket: config directory %s is a symlink or a file; migration refused\n"},
		{"ru", "ticket: каталог конфига %s — симлинк или файл; перенос запрещён\n"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			root := regSandbox(t)
			victim := filepath.Join(root, "victim")
			migWriteFile(t, victim, "keep.txt", "victim content")
			leg := migLegacyDir(root)
			migSeedStore(t, leg)
			cfgDir := regTicketConfigDir(root)
			if err := os.MkdirAll(filepath.Dir(cfgDir), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(victim, cfgDir); err != nil {
				t.Fatal(err)
			}
			victimBefore := migSnapshot(t, victim)
			legBefore := migSnapshot(t, leg)

			code, stdout, stderr := runRegCLI(t, []string{"stores", "migrate", "--yes"}, map[string]string{"TICKET_LANG": tc.lang})
			if code != 1 {
				t.Errorf("stores migrate --yes = %d, want 1; stdout: %q", code, stdout)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if want := fmt.Sprintf(tc.want, cfgDir); stderr != want {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
			migSameSnapshot(t, victimBefore, migSnapshot(t, victim))
			migSameSnapshot(t, legBefore, migSnapshot(t, leg))
		})
	}
}

func TestMigrateRefusesFileConfigDir(t *testing.T) {
	for _, tc := range []struct {
		lang string
		want string
	}{
		{"en", "ticket: config directory %s is a symlink or a file; migration refused\n"},
		{"ru", "ticket: каталог конфига %s — симлинк или файл; перенос запрещён\n"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			root := regSandbox(t)
			leg := migLegacyDir(root)
			migSeedStore(t, leg)
			cfgDir := migWriteFile(t, regUserConfigDir(root), "ticket", "not a directory")
			legBefore := migSnapshot(t, leg)

			code, stdout, stderr := runRegCLI(t, []string{"stores", "migrate", "--yes"}, map[string]string{"TICKET_LANG": tc.lang})
			if code != 1 {
				t.Errorf("stores migrate --yes = %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if want := fmt.Sprintf(tc.want, cfgDir); stderr != want {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
			migSameSnapshot(t, legBefore, migSnapshot(t, leg))
		})
	}
}

func TestMigrateRefusesSymlinkedTargetStore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation needs a privilege on windows")
	}
	root := regSandbox(t)
	victim := filepath.Join(root, "victim")
	migWriteFile(t, victim, "keep.txt", "victim content")
	leg := migLegacyDir(root)
	migSeedStore(t, leg)
	cfgDir := regTicketConfigDir(root)
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	gen := regGeneralDir(root)
	if err := os.Symlink(victim, gen); err != nil {
		t.Fatal(err)
	}
	victimBefore := migSnapshot(t, victim)
	legBefore := migSnapshot(t, leg)

	code, stdout, stderr := runRegCLI(t, []string{"stores", "migrate", "--yes"}, map[string]string{"TICKET_LANG": "en"})
	if code != 1 {
		t.Errorf("stores migrate --yes = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	want := fmt.Sprintf("ticket: config directory %s is a symlink or a file; migration refused\n", gen)
	if stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	if _, err := os.Lstat(filepath.Join(cfgDir, "backups")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("backups directory must not be created on refusal: %v", err)
	}
	migSameSnapshot(t, victimBefore, migSnapshot(t, victim))
	migSameSnapshot(t, legBefore, migSnapshot(t, leg))
}

func TestMigrateRefusesSymlinkedBackupParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation needs a privilege on windows")
	}
	root := regSandbox(t)
	victim := filepath.Join(root, "victim")
	migWriteFile(t, victim, "keep.txt", "victim content")
	leg := migLegacyDir(root)
	migSeedStore(t, leg)
	cfgDir := regTicketConfigDir(root)
	bakParent := filepath.Join(cfgDir, "backups")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, bakParent); err != nil {
		t.Fatal(err)
	}
	victimBefore := migSnapshot(t, victim)
	legBefore := migSnapshot(t, leg)

	code, stdout, stderr := runRegCLI(t, []string{"stores", "migrate", "--yes"}, map[string]string{"TICKET_LANG": "en"})
	if code != 1 {
		t.Errorf("stores migrate --yes = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	want := fmt.Sprintf("ticket: config directory %s is a symlink or a file; migration refused\n", bakParent)
	if stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	if _, err := os.Lstat(regGeneralDir(root)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("target store must not be created or modified through bakParent refusal: %v", err)
	}
	migSameSnapshot(t, victimBefore, migSnapshot(t, victim))
	migSameSnapshot(t, legBefore, migSnapshot(t, leg))
}
