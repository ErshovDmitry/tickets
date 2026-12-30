package cli

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"ticket/internal/db"
)

const (
	cliTestDBAllowEnv = "TICKETS_TEST_DB_ALLOW"
	cliTestDBDSNEnv   = "TICKETS_TEST_DB_DSN"
	cliTestDBPrefix   = "tickets_test_"
	cliTestDBAdminDB  = "postgres"
	cliTestDBOwner    = "ticket_owner"
	cliTestDBAppUser  = "ticket_app"
	cliTestDBTimeout  = 10 * time.Second
)

var (
	cliTestDBCounter atomic.Uint64
	cliTestDBNameRe  = regexp.MustCompile(`^tickets_test_[a-z0-9_]+$`)
)

func testDB(t *testing.T) (string, string) {
	t.Helper()
	base := os.Getenv(cliTestDBDSNEnv)
	if os.Getenv(cliTestDBAllowEnv) != "1" || base == "" {
		t.Skip(cliTestDBAllowEnv + "=1 and " + cliTestDBDSNEnv + " required")
	}
	parsed, err := cliTestDBParseDSN(base)
	if err != nil {
		t.Fatalf("test db: %s: %v", cliTestDBDSNEnv, err)
	}
	name := fmt.Sprintf("%s%d_%d", cliTestDBPrefix, os.Getpid(), cliTestDBCounter.Add(1))
	if err := cliTestDBAdminExec(context.Background(), parsed, "CREATE DATABASE "+name+" OWNER "+cliTestDBOwner); err != nil {
		t.Fatalf("test db: create %s: %s", name, db.MaskError(err, db.DSNPassword(base)))
	}
	t.Cleanup(func() { cliTestDBDrop(t, parsed, name) })
	return cliTestDBDSN(parsed, name, parsed.User), cliTestDBDSN(parsed, name, url.User(cliTestDBAppUser))
}

func cliTestDBParseDSN(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return nil, db.ErrDSNInvalid
	}
	if u.User == nil || u.User.Username() == "" || !cliTestLoopback(u.Hostname()) {
		return nil, db.ErrDSNInvalid
	}
	return u, nil
}

func cliTestLoopback(host string) bool {
	return host == "127.0.0.1" || host == "::1" || host == "localhost"
}

func cliTestDBDSN(u *url.URL, name string, user *url.Userinfo) string {
	clone := *u
	clone.User = user
	clone.Path = "/" + name
	clone.RawPath = ""
	q := clone.Query()
	if q.Get("sslmode") == "" && !q.Has("ssl") {
		q.Set("sslmode", "disable")
		clone.RawQuery = q.Encode()
	}
	return clone.String()
}

func cliTestDBValidName(name string) error {
	if !strings.HasPrefix(name, cliTestDBPrefix) || !cliTestDBNameRe.MatchString(name) {
		return fmt.Errorf("test db name %q is not a %s* identifier", name, cliTestDBPrefix)
	}
	return nil
}

func cliTestDBDrop(t *testing.T, u *url.URL, name string) {
	t.Helper()
	if err := cliTestDBValidName(name); err != nil {
		t.Fatalf("test db cleanup refused: %v", err)
	}
	if err := cliTestDBAdminExec(context.Background(), u, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
		t.Errorf("test db cleanup %s: %s", name, db.MaskError(err, db.DSNPassword(u.String())))
	}
}

func cliTestDBExpectNoConns(t *testing.T, dsn string) {
	t.Helper()
	u, err := cliTestDBParseDSN(dsn)
	if err != nil || cliTestDBValidName(strings.TrimPrefix(u.Path, "/")) != nil {
		t.Fatalf("test db: unexpected DSN: %v", err)
	}
	name := strings.TrimPrefix(u.Path, "/")
	sql := "DO $$ BEGIN IF EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = '" + name + "' AND pid <> pg_backend_pid()) THEN RAISE EXCEPTION 'connection remains'; END IF; END $$"
	if err := cliTestDBAdminExec(context.Background(), u, sql); err != nil {
		t.Fatalf("test db: connections to %s remain after run: %s", name, db.MaskError(err, db.DSNPassword(dsn)))
	}
}

func TestCliTestDBDSNUserinfo(t *testing.T) {
	pw := "ownerpw"
	u, _ := url.Parse("postgres://ticket_owner:" + pw + "@127.0.0.1:55432/tickets?sslmode=disable")
	owner, _ := url.Parse(cliTestDBDSN(u, cliTestDBPrefix+"x", u.User))
	app, _ := url.Parse(cliTestDBDSN(u, cliTestDBPrefix+"x", url.User(cliTestDBAppUser)))
	if got, _ := owner.User.Password(); got != pw {
		t.Fatalf("owner password = %q", got)
	}
	if _, ok := app.User.Password(); ok {
		t.Fatalf("app DSN carries a password: %s", app)
	}
}

func cliTestDBAdminExec(ctx context.Context, u *url.URL, sql string) error {
	cctx, cancel := context.WithTimeout(ctx, cliTestDBTimeout)
	defer cancel()
	conn, err := pgx.Connect(cctx, cliTestDBDSN(u, cliTestDBAdminDB, u.User))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	_, err = conn.Exec(cctx, sql)
	return err
}
