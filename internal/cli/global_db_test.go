package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"ticket/internal/db"
	"ticket/internal/domain"
)

const testDSN, dsnSecret = "postgres://ticket_app@127.0.0.1:55432/tickets?sslmode=disable", "dsnpw"

func writeConfig(t *testing.T, content string, perm os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if err := os.Chmod(path, perm); err != nil {
		t.Fatalf("chmod config: %v", err)
	}
	return path
}
func expectRun(t *testing.T, args []string, env map[string]string, code int, stream string, want string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if got := Run(args, env, &stdout, &stderr); got != code {
		t.Fatalf("%v: code=%d stdout=%q stderr=%q, want code=%d", args, got, stdout.String(), stderr.String(), code)
	}
	out := stderr.String()
	if stream == "stdout" {
		out = stdout.String()
	}
	if out != want {
		t.Fatalf("%v: output=%q want %q", args, out, want)
	}
}
func runDBCapture(args []string, env map[string]string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := Run(args, env, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}
func TestDBCLI_ConfigErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX mode bits are not checked on Windows")
	}
	open := writeConfig(t, `{"db":"`+testDSN+`"}`, 0o644)
	for _, lang := range []domain.Lang{domain.LangEN, domain.LangRU} {
		expectRun(t, []string{"db", "ping", "--config", open}, map[string]string{"TICKET_LANG": string(lang)}, 1, "stderr", domain.DBConfigError(lang)+"\n")
	}
	broken := writeConfig(t, `{"db_password":"supersecret","bad":1}`, 0o600)
	expectRun(t, []string{"db", "ping", "--config", broken}, map[string]string{"TICKET_LANG": "en"}, 1, "stderr", domain.DBConfigError(domain.LangEN)+"\n")
	expectRun(t, []string{"--config", open, "list"}, map[string]string{"TICKET_LANG": "en"}, 1, "stderr", domain.DBConfigError(domain.LangEN)+"\n")
}
func TestDBCLI_DBModeSkipsStore(t *testing.T) {
	env := map[string]string{"TICKET_LANG": "en", "TICKETS_DB_URL": testDSN}
	for _, args := range [][]string{{"list"}, {"search"}} {
		work := t.TempDir()
		t.Chdir(work)
		expectRun(t, args, env, 1, "stderr", domain.DBModeNotImplemented(domain.LangEN)+"\n")
		if entries, err := os.ReadDir(work); err != nil || len(entries) != 0 {
			t.Fatalf("%v: files created in cwd: %v err=%v", args, entries, err)
		}
	}
}
func TestDBCLI_CommentSchemaRoutes(t *testing.T) {
	dsnEnv := map[string]string{"TICKET_LANG": "en", "TICKETS_DB_URL": testDSN}
	fileEnv := map[string]string{"TICKET_LANG": "en", "TICKETS_DIR": t.TempDir()}
	conflict := domain.ErrWriteSchemaConflict(domain.LangEN)
	expectRun(t, []string{"comment", "--schema", "--file", "5"}, dsnEnv, 1, "stderr", conflict+"\n")
	expectRun(t, []string{"comment", "5", "--file", "--schema"}, dsnEnv, 1, "stderr", domain.DBModeNotImplemented(domain.LangEN)+"\n")
	if code, stdout, stderr := runDBCapture([]string{"comment", "--schema"}, dsnEnv); code != 0 || stderr != "" || !strings.Contains(stdout, "$schema") {
		t.Fatalf("schema with DSN: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if code, _, stderr := runDBCapture([]string{"comment", "5", "--file", "--schema"}, fileEnv); code != 1 || stderr == "" || strings.Contains(stderr, conflict) {
		t.Fatalf("file --schema without DSN: code=%d stderr=%q", code, stderr)
	}
}
func TestDBCLI_NonDBCommandsStayFileMode(t *testing.T) {
	broken := writeConfig(t, "{not json", 0o600)
	dirEnv := map[string]string{"TICKET_LANG": "en", "TICKETS_DIR": t.TempDir()}
	if code, stdout, stderr := runDBCapture([]string{"--config", broken, "help"}, dirEnv); code != 0 || stdout == "" || stderr != "" {
		t.Fatalf("help: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if code, stdout, stderr := runDBCapture([]string{"watch"}, dirEnv); code != 1 || stderr != "" || !strings.Contains(stdout, "usage") {
		t.Fatalf("watch: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if _, _, stderr := runDBCapture([]string{"list", "--config", broken}, dirEnv); strings.Contains(stderr, domain.DBConfigError(domain.LangEN)) {
		t.Fatalf("trailing --config was read: stderr=%q", stderr)
	}
	okCfg := writeConfig(t, `{"as":"alice"}`, 0o600)
	for _, args := range [][]string{{"--config", okCfg, "list"}, {"--as", "alice", "list"}} {
		if code, stdout, stderr := runDBCapture(args, dirEnv); code != 0 || stderr != "" || !strings.Contains(stdout, "No tickets") {
			t.Fatalf("%v: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
}
func TestDBCLI_SubcommandSelection(t *testing.T) {
	en, ru := domain.LangEN, domain.LangRU
	cases := []struct {
		args []string
		lang domain.Lang
		code int
		want string
	}{
		{[]string{"db"}, en, 1, domain.DBNoSubcommand(en)}, {[]string{"db"}, ru, 1, domain.DBNoSubcommand(ru)},
		{[]string{"db", "bogus"}, en, 1, domain.DBUnknownSubcommand(en, "bogus")}, {[]string{"db", "bogus"}, ru, 1, domain.DBUnknownSubcommand(ru, "bogus")},
		{[]string{"db", "--help"}, en, 0, domain.DBUsage(en)}, {[]string{"db", "-h"}, ru, 0, domain.DBUsage(ru)},
	}
	for _, tc := range cases {
		stream := "stderr"
		if tc.code == 0 {
			stream = "stdout"
		}
		expectRun(t, tc.args, map[string]string{"TICKET_LANG": string(tc.lang)}, tc.code, stream, tc.want+"\n")
	}
}
func TestDBEnvFlagValueErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--env"}, "ticket: flag --env requires a value\n"},
		{[]string{"db", "init", "--env"}, "ticket: flag --env requires a value\n"},
		{[]string{"--env="}, "ticket: flag --env requires a non-empty value\n"},
		{[]string{"db", "init", "--env="}, "ticket: flag --env requires a non-empty value\n"},
	} {
		code, stdout, stderr := runDBCapture(tc.args, enEnv())
		if code != exitError || stdout != "" || stderr != tc.want {
			t.Fatalf("%v: code=%d stdout=%q stderr=%q, want stderr=%q", tc.args, code, stdout, stderr, tc.want)
		}
	}
}

func TestDBEnvFlagOnlyForInit(t *testing.T) {
	ln, accepted, stop := dupFlagListen(t)
	defer stop()
	dsn := "postgres://ticket_owner@" + ln.Addr().String() + "/tickets?sslmode=disable"
	env := map[string]string{"TICKET_LANG": "en", "TICKETS_DB_URL": dsn}
	want := "ticket: flag --env is only valid for db init\n"
	for _, args := range [][]string{
		{"db", "ping", "--env", "PROD"},
		{"--env", "PROD", "db", "ping"},
		{"db", "status", "--env", "PROD"},
		{"db", "--env", "PROD"},
		{"--env", "PROD", "list"},
	} {
		code, stdout, stderr := runDBCapture(args, env)
		if code != exitError || stdout != "" || stderr != want {
			t.Fatalf("%v: code=%d stdout=%q stderr=%q, want stderr=%q", args, code, stdout, stderr, want)
		}
	}
	if got := accepted.Load(); got != 0 {
		t.Fatalf("accepted connections = %d, want 0", got)
	}
}

func TestDBSingleFlagsStillWork(t *testing.T) {
	// WHY: the env DSN must point at a different listener, otherwise a silently dropped --db/--config
	// would still connect through TICKETS_DB_URL and the regression test would stay green.
	flagLn, flagAccepted, stopFlag := dupFlagListen(t)
	defer stopFlag()
	envLn, envAccepted, stopEnv := dupFlagListen(t)
	defer stopEnv()
	flagDSN := "postgres://ticket_owner@" + flagLn.Addr().String() + "/tickets?sslmode=disable"
	envDSN := "postgres://ticket_owner@" + envLn.Addr().String() + "/tickets?sslmode=disable"
	cfg := writeConfig(t, `{"db":"`+flagDSN+`"}`, 0o600)
	env := map[string]string{"TICKET_LANG": "en", "TICKETS_DB_URL": envDSN}
	for _, tc := range []struct {
		args   []string
		envHit bool
	}{
		{[]string{"--db", flagDSN, "db", "ping"}, false},
		{[]string{"db", "ping", "--db", flagDSN}, false},
		{[]string{"--config", cfg, "db", "ping"}, false},
		{[]string{"db", "ping", "--config", cfg}, false},
		{[]string{"--as", "alice", "db", "ping"}, true},
		{[]string{"db", "ping", "--as", "alice"}, true},
	} {
		flagBefore, envBefore := flagAccepted.Load(), envAccepted.Load()
		code, stdout, stderr := runDBCapture(tc.args, env)
		if code != exitError || stdout != "" || stderr == "" {
			t.Fatalf("%v: code=%d stdout=%q stderr=%q", tc.args, code, stdout, stderr)
		}
		for _, bad := range []string{"duplicate flag", "requires a", "only valid for db init"} {
			if strings.Contains(stderr, bad) {
				t.Fatalf("%v: stderr=%q contains %q", tc.args, stderr, bad)
			}
		}
		flagGot, envGot := flagAccepted.Load()-flagBefore, envAccepted.Load()-envBefore
		if tc.envHit {
			if envGot == 0 || flagGot != 0 {
				t.Fatalf("%v: env=%d flag=%d, want env>0 flag=0", tc.args, envGot, flagGot)
			}
			continue
		}
		if flagGot == 0 || envGot != 0 {
			t.Fatalf("%v: flag=%d env=%d, want flag>0 env=0", tc.args, flagGot, envGot)
		}
	}
}

func TestDBErrorTextMapping(t *testing.T) {
	en := domain.LangEN
	cfgErr := domain.DBConfigError(en)
	for _, tc := range []struct {
		err  error
		want string
	}{
		{db.ErrPasswordInDSN, cfgErr}, {db.ErrConfigInvalid, cfgErr},
		{db.ErrConfigPerm, cfgErr}, {db.ErrDSNInvalid, cfgErr},
		{db.ErrNeedsOwner, domain.DBMigrateNeedsOwner(en)},
		{db.ErrPrincipalMissing, domain.DBPrincipalMissing(en)},
		{&db.LabelError{State: "TEST"}, domain.DBLabelNotWritable(en)},
		{errors.Join(errors.New("wrap"), db.ErrDSNInvalid), cfgErr},
	} {
		if got := dbErrorText(en, tc.err, "hunter2"); got != tc.want {
			t.Errorf("%v: got %q want %q", tc.err, got, tc.want)
		}
	}
	if got := dbErrorText(en, errors.New("pw hunter2"), "hunter2"); strings.Contains(got, "hunter2") || !strings.Contains(got, "***") {
		t.Errorf("masked = %q", got)
	}
	env := map[string]string{"TICKETS_DB_PASSWORD": "envpw", "PGPASSWORD": "pgpw"}
	f := dbCLIFlags{db: "postgres://u:" + dsnSecret + "@127.0.0.1:55432/db?sslmode=disable"}
	got := strings.Join(dbSecrets(db.Config{Password: "cfgpw"}, env, nil, f), ",")
	for _, want := range []string{"cfgpw", "envpw", "pgpw", dsnSecret} {
		if !strings.Contains(got, want) {
			t.Errorf("dbSecrets missing %q: %s", want, got)
		}
	}
	if got := dbSecrets(db.Config{}, nil, &db.FileConfig{DBPassword: "filepw"}, dbCLIFlags{}); len(got) != 1 || got[0] != "filepw" {
		t.Errorf("dbSecrets with file = %v", got)
	}
}
