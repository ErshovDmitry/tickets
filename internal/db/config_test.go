package db

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type errDataReader string

func (r errDataReader) Read(p []byte) (int, error) { return copy(p, string(r)), io.ErrUnexpectedEOF }

func writeCfgFile(t *testing.T, body string, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadFileFromPathAndStdin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission checks skipped on Windows")
	}
	check := func(path string, r io.Reader, wantErr error, want *FileConfig) {
		t.Helper()
		cfg, err := LoadFile(path, r)
		if !errors.Is(err, wantErr) || (cfg == nil) != (want == nil) || (want != nil && *cfg != *want) {
			t.Fatalf("LoadFile(%q) = %+v, %v; want %+v / %v", path, cfg, err, want, wantErr)
		}
	}
	want := &FileConfig{DB: "postgres://example/db", DBPassword: "pw123", As: "alice", MaxConns: 4, ConnectTimeout: 500 * time.Millisecond}
	check(writeCfgFile(t, `{"db":"postgres://example/db","db_password":"pw123","as":"alice","max_conns":4,"connect_timeout":"500ms"}`, 0o600), nil, nil, want)
	check("-", strings.NewReader(`{"connect_timeout":"5s","max_conns":64}`), nil, &FileConfig{ConnectTimeout: 5 * time.Second, MaxConns: 64})
	check("-", strings.NewReader(`{"max_conns":1}`), nil, &FileConfig{MaxConns: 1})
	check("", strings.NewReader("{bad"), nil, nil)
	check(filepath.Join(t.TempDir(), "missing.json"), nil, ErrConfigInvalid, nil)
	check("-", nil, ErrConfigInvalid, nil)
}

func TestLoadFileInvalidInputs(t *testing.T) {
	cases := map[string]string{
		"unknown key": `{"db":"x","extra":1}`, "broken json": `{"db":`, "empty": ``, "trailing": `{} {}`,
		"top null": `null`, "null db": `{"db":null}`, "null max_conns": `{"max_conns":null}`,
		"null timeout": `{"connect_timeout":null}`, "timeout number": `{"connect_timeout":5}`,
		"timeout bad": `{"connect_timeout":"bad"}`, "max zero": `{"max_conns":0}`,
		"max over limit": `{"max_conns":65}`, "max string": `{"max_conns":"4"}`,
		"wrong db type": `{"db":123}`, "oversize": `{"db":"` + strings.Repeat("a", maxConfigBytes) + `"}`,
		"size 65537": `{"db":"` + strings.Repeat("a", maxConfigBytes-8) + `"}`,
	}
	for name, body := range cases {
		if cfg, err := LoadFile("-", strings.NewReader(body)); cfg != nil || !errors.Is(err, ErrConfigInvalid) {
			t.Errorf("%s: cfg=%+v err=%v, want ErrConfigInvalid", name, cfg, err)
		}
	}
}

func TestParseConfigBoundariesAndReadError(t *testing.T) {
	for _, size := range []int{65535, maxConfigBytes} {
		body := `{"db":"` + strings.Repeat("a", size-9) + `"}`
		if cfg, err := parseConfig(strings.NewReader(body)); err != nil || cfg == nil || len(body) != size || len(cfg.DB) != size-9 {
			t.Fatalf("valid size %d: cfg=%+v err=%v", size, cfg, err)
		}
	}
	for _, r := range []io.Reader{errDataReader(`{"db":"x"}`), errDataReader(`{"db":"` + strings.Repeat("a", maxConfigBytes) + `"}`)} {
		if cfg, err := parseConfig(r); cfg != nil || !errors.Is(err, ErrConfigInvalid) {
			t.Fatalf("data+error reader: cfg=%+v err=%v, want ErrConfigInvalid", cfg, err)
		}
	}
}

func TestCheckConfigPermAndLoadFileModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits skipped on Windows")
	}
	for mode, wantErr := range map[os.FileMode]error{0o600: nil, 0o644: ErrConfigPerm, 0o666: ErrConfigPerm} {
		cfg, err := LoadFile(writeCfgFile(t, `{"db_password":"secret-content-marker"}`, mode), nil)
		if !errors.Is(err, wantErr) || (wantErr != nil && (cfg != nil || strings.Contains(err.Error(), "secret-content-marker"))) {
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
	for _, seed := range []string{`{"db":"postgres://u/db","db_password":"s3cr3t-fuzz-pw","max_conns":4,"connect_timeout":"5s"}`, `{"connect_timeout":""}`, `{"max_conns":64}`, `{"max_conns":0}`, `null`, ``} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		cfg, err := LoadFile("-", strings.NewReader(in))
		if err == nil && cfg != nil {
			return
		}
		// WHY: LoadFile from stdin returns only the static sentinel, which cannot embed input secrets.
		if err != ErrConfigInvalid || cfg != nil {
			t.Fatalf("unexpected error result: cfg=%+v err=%v", cfg, err)
		}
	})
}
