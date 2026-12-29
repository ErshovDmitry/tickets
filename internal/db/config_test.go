package db

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeCfgFile(t *testing.T, body string, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadFileFromPathAndStdin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission checks skipped on Windows")
	}
	valid := `{"db":"postgres://example/db","db_password":"pw123","as":"alice","max_conns":4,"connect_timeout":"500ms"}`
	cfg, err := LoadFile(writeCfgFile(t, valid, 0o600), nil)
	want := FileConfig{DB: "postgres://example/db", DBPassword: "pw123", As: "alice", MaxConns: 4, ConnectTimeout: 500 * time.Millisecond}
	if err != nil || cfg == nil || *cfg != want {
		t.Fatalf("LoadFile file = %+v, %v; want %+v", cfg, err, want)
	}
	stdinCfg, err := LoadFile("-", strings.NewReader(`{"connect_timeout":"5s","max_conns":64}`))
	if err != nil || stdinCfg == nil || stdinCfg.ConnectTimeout != 5*time.Second || stdinCfg.MaxConns != 64 {
		t.Fatalf("LoadFile stdin = %+v, %v", stdinCfg, err)
	}
	if c, err := LoadFile("", strings.NewReader("{bad")); c != nil || err != nil {
		t.Fatalf("empty path: %+v, %v", c, err)
	}
	if _, err := LoadFile(filepath.Join(t.TempDir(), "missing.json"), nil); !errors.Is(err, ErrConfigInvalid) {
		t.Fatalf("missing file = %v", err)
	}
}

func TestLoadFileInvalidInputs(t *testing.T) {
	cases := map[string]string{
		"unknown key": `{"db":"x","extra":1}`, "broken json": `{"db":`, "empty": ``, "trailing": `{} {}`,
		"top null": `null`, "null db": `{"db":null}`, "null max_conns": `{"max_conns":null}`,
		"null timeout": `{"connect_timeout":null}`, "timeout number": `{"connect_timeout":5}`,
		"timeout bad": `{"connect_timeout":"bad"}`, "max zero": `{"max_conns":0}`,
		"max over limit": `{"max_conns":65}`, "max string": `{"max_conns":"4"}`,
		"wrong db type": `{"db":123}`, "oversize": `{"db":"` + strings.Repeat("a", maxConfigBytes) + `"}`,
	}
	for name, body := range cases {
		if cfg, err := LoadFile("-", strings.NewReader(body)); cfg != nil || !errors.Is(err, ErrConfigInvalid) {
			t.Errorf("%s: cfg=%+v err=%v, want ErrConfigInvalid", name, cfg, err)
		}
	}
	if _, err := LoadFile("-", nil); !errors.Is(err, ErrConfigInvalid) {
		t.Fatalf("nil stdin = %v", err)
	}
}

func TestCheckConfigPermAndLoadFileModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits skipped on Windows")
	}
	if err := CheckConfigPerm(writeCfgFile(t, `{}`, 0o600)); err != nil {
		t.Fatalf("0600 perm: %v", err)
	}
	for _, mode := range []os.FileMode{0o644, 0o666} {
		p := writeCfgFile(t, `{"db_password":"secret-content-marker"}`, mode)
		cfg, err := LoadFile(p, nil)
		if cfg != nil || !errors.Is(err, ErrConfigPerm) || strings.Contains(err.Error(), "secret-content-marker") {
			t.Fatalf("mode %o: cfg=%+v err=%v", mode, cfg, err)
		}
	}
}

func TestLabelErrorAndSentinels(t *testing.T) {
	err := fmt.Errorf("wrap: %w", &LabelError{State: "PROD"})
	var le *LabelError
	if !errors.As(err, &le) || le.State != "PROD" || le.Error() != "environment label not writable" {
		t.Fatalf("LabelError: le=%+v", le)
	}
	for _, s := range []error{ErrNeedsOwner, ErrPrincipalMissing, ErrPasswordInDSN, ErrConfigInvalid, ErrConfigPerm, ErrDSNInvalid} {
		if !errors.Is(fmt.Errorf("outer: %w", s), s) || s.Error() == "" {
			t.Fatalf("sentinel: %v", s)
		}
	}
}

func FuzzLoadFileConfig(f *testing.F) {
	for _, seed := range []string{
		`{"db":"postgres://u/db","db_password":"s3cr3t-fuzz-pw","max_conns":4,"connect_timeout":"5s"}`,
		`{"connect_timeout":""}`, `{"max_conns":64}`, `{"max_conns":0}`, `null`, ``,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		cfg, err := LoadFile("-", strings.NewReader(in))
		if err == nil {
			if cfg == nil {
				t.Fatal("nil config without error")
			}
			return
		}
		// WHY: LoadFile from stdin must return only the static sentinel so input secrets cannot leak.
		if err != ErrConfigInvalid || cfg != nil || strings.Contains(err.Error(), "s3cr3t-fuzz-pw") {
			t.Fatalf("unexpected error result: cfg=%+v err=%v", cfg, err)
		}
	})
}
