package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"ticket/internal/db"
	"ticket/internal/domain"
)

const unreachableDSN = "postgres://ticket_app@127.0.0.1:1/tickets?sslmode=disable"

func requireTestDB(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TICKETS_TEST_DB_DSN")
	if os.Getenv("TICKETS_TEST_DB_ALLOW") != "1" || dsn == "" {
		t.Skip("TICKETS_TEST_DB_ALLOW=1 and TICKETS_TEST_DB_DSN required")
	}
	return dsn
}

func TestDBPing(t *testing.T) {
	en := domain.LangEN
	baseEnv := func(extra map[string]string) map[string]string {
		env := map[string]string{"TICKET_LANG": string(en)}
		for k, v := range extra {
			env[k] = v
		}
		return env
	}

	t.Run("trailing flag unreachable port masks password", func(t *testing.T) {
		work := t.TempDir()
		t.Chdir(work)
		env := baseEnv(map[string]string{"TICKETS_DB_PASSWORD": "s3cr3t-env"})
		code, stdout, stderr := runDBCapture([]string{"db", "ping", "--db", unreachableDSN}, env)
		if code != 1 || stdout != "" || stderr == "" {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if strings.Contains(stderr, "s3cr3t-env") {
			t.Fatalf("password leaked: %q", stderr)
		}
		if entries, err := os.ReadDir(work); err != nil || len(entries) != 0 {
			t.Fatalf("files created in cwd: %v err=%v", entries, err)
		}
	})

	t.Run("password in flag rejected before connect", func(t *testing.T) {
		args := []string{"db", "ping", "--db", "postgres://u:topsecretpw@127.0.0.1:1/tickets?sslmode=disable"}
		code, stdout, stderr := runDBCapture(args, baseEnv(nil))
		if code != 1 || stdout != "" || stderr != domain.DBConfigError(en)+"\n" {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if strings.Contains(stderr, "topsecretpw") {
			t.Fatalf("password leaked: %q", stderr)
		}
	})
	t.Run("leading flag form", func(t *testing.T) {
		code, stdout, stderr := runDBCapture([]string{"--db", unreachableDSN, "db", "ping"}, baseEnv(nil))
		if code != 1 || stdout != "" || stderr == "" {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})
	t.Run("help after subcommand", func(t *testing.T) {
		code, stdout, stderr := runDBCapture([]string{"db", "ping", "-h"}, baseEnv(nil))
		if code != 0 || stderr != "" || stdout != domain.DBUsage(en)+"\n" {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})

	t.Run("broken config", func(t *testing.T) {
		broken := writeConfig(t, `{"db_password":"supersecret","bad":1}`, 0o600)
		code, stdout, stderr := runDBCapture([]string{"db", "ping", "--config", broken}, baseEnv(nil))
		if code != 1 || stdout != "" || stderr != domain.DBConfigError(en)+"\n" {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})
	t.Run("default dsn under guard", func(t *testing.T) {
		_ = requireTestDB(t)
		code, _, stderr := runDBCapture([]string{"db", "ping"}, baseEnv(nil))
		if code != 0 && (code != 1 || stderr == "") {
			t.Fatalf("default DSN: code=%d stderr=%q", code, stderr)
		}
	})
	t.Run("success under guard", func(t *testing.T) {
		dsn := requireTestDB(t)
		work := t.TempDir()
		t.Chdir(work)
		code, stdout, stderr := runDBCapture([]string{"db", "ping"}, baseEnv(map[string]string{"TICKETS_DB_URL": dsn}))
		if code != 0 || stderr != "" || stdout != domain.DBPingOK(en)+"\n" {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if entries, err := os.ReadDir(work); err != nil || len(entries) != 0 {
			t.Fatalf("files created in cwd: %v err=%v", entries, err)
		}
	})
}

func TestDBPingHelpers(t *testing.T) {
	if defaultPingTimeout != 5*time.Second {
		t.Fatalf("defaultPingTimeout = %v", defaultPingTimeout)
	}
	if got := pingTimeout(db.Config{}); got != defaultPingTimeout {
		t.Fatalf("zero timeout: got %v", got)
	}
	if got := pingTimeout(db.Config{ConnectTimeout: 7 * time.Second}); got != 7*time.Second {
		t.Fatalf("explicit timeout: got %v", got)
	}
	if err := pingDB(context.Background(), db.Config{DSN: unreachableDSN, ConnectTimeout: time.Second}); err == nil || errors.Is(err, db.ErrDSNInvalid) {
		t.Fatalf("pingDB unreachable: err=%v", err)
	}
	opts := dbOpts{cfg: db.Config{DSN: unreachableDSN}, lang: domain.LangEN, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	var nilCtx context.Context
	if code := runDBPing(nilCtx, opts); code != 1 {
		t.Fatalf("nil ctx: code=%d", code)
	}
}
