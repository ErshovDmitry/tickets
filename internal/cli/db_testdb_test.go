package cli

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"ticket/internal/db"
)

const (
	cliTestDBAllowEnv, cliTestDBDSNEnv                    = "TICKETS_TEST_DB_ALLOW", "TICKETS_TEST_DB_DSN"
	cliTestDBPrefix, cliTestDBAdminDB                     = "tickets_test_", "postgres"
	cliTestDBOwner, cliTestDBAppUser                      = "ticket_owner", "ticket_app"
	cliTestDBScheme, cliTestDBFixturePW, cliTestDBSSLMode = "postgres", "ownerpw", "require"
	cliTestDBTimeout, cliTestDBLock                       = 10 * time.Second, "SELECT pg_advisory_lock(hashtext('ticket:db:migrate'))"
)

var cliTestDBCounter atomic.Uint64
var cliTestDBNameRe = regexp.MustCompile(`^tickets_test_[a-z0-9_]+$`)

func testDB(t *testing.T) (owner, app, admin string) {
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
	owner, app, admin = cliTestDBDSNs(parsed, name)
	if err := cliTestDBAdminExec(context.Background(), admin, "CREATE DATABASE "+name+" OWNER "+cliTestDBOwner); err != nil {
		t.Fatalf("test db: create %s: %s", name, db.MaskError(err, db.DSNPassword(base)))
	}
	t.Cleanup(func() {
		if !cliTestDBNameRe.MatchString(name) {
			t.Fatalf("test db cleanup refused: %q", name)
		}
		if err := cliTestDBAdminExec(context.Background(), admin, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("test db cleanup %s: %s", name, db.MaskError(err, db.DSNPassword(admin)))
		}
	})
	return owner, app, admin
}

func cliTestDBParseDSN(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.User == nil || u.User.Username() == "" {
		return nil, db.ErrDSNInvalid
	}
	if host := u.Hostname(); host != "127.0.0.1" && host != "::1" && host != "localhost" {
		return nil, db.ErrDSNInvalid
	}
	return u, nil
}

func cliTestDBDSNs(base *url.URL, name string) (owner, app, admin string) {
	build := func(dbName string, user *url.Userinfo) string {
		clone := *base
		clone.User, clone.Path, clone.RawPath = user, "/"+dbName, ""
		q := clone.Query()
		if q.Get("sslmode") == "" && !q.Has("ssl") {
			q.Set("sslmode", "disable")
			clone.RawQuery = q.Encode()
		}
		return clone.String()
	}
	return build(name, base.User), build(name, url.User(cliTestDBAppUser)), build(cliTestDBAdminDB, base.User)
}

func cliTestDBAssertDSN(t *testing.T, label, dsn, user, pw, sslmode string) {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil || u.User == nil {
		t.Fatalf("%s DSN: parse failed (%v)", label, err)
	}
	if got, has := u.User.Password(); got != pw || has != (pw != "") || u.User.Username() != user || u.Query().Get("sslmode") != sslmode {
		t.Fatalf("%s DSN = %q, want user=%q pw=%q sslmode=%q", label, dsn, user, pw, sslmode)
	}
}

func TestCliTestDBDSNUserinfo(t *testing.T) {
	base := &url.URL{Scheme: cliTestDBScheme, User: url.UserPassword(cliTestDBOwner, cliTestDBFixturePW), RawQuery: "sslmode=" + cliTestDBSSLMode}
	if u, err := url.Parse(os.Getenv(cliTestDBDSNEnv)); err == nil && u.Host != "" && u.Query().Get("sslmode") != "" {
		base.Host, base.RawQuery = u.Host, u.RawQuery
	}
	sslmode := base.Query().Get("sslmode")
	owner, app, admin := cliTestDBDSNs(base, cliTestDBPrefix+"x")
	cliTestDBAssertDSN(t, "owner", owner, cliTestDBOwner, cliTestDBFixturePW, sslmode)
	cliTestDBAssertDSN(t, "app", app, cliTestDBAppUser, "", sslmode)
	cliTestDBAssertDSN(t, "admin", admin, cliTestDBOwner, cliTestDBFixturePW, sslmode)
}

func cliTestDBHoldMigrateLock(t *testing.T, dsn string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cliTestDBTimeout)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("test db: lock connect: %v", err)
	}
	if _, err := conn.Exec(ctx, cliTestDBLock); err != nil {
		_ = conn.Close(context.Background())
		t.Fatalf("test db: lock: %v", err)
	}
	done := make(chan struct{})
	go func() { defer close(done); time.Sleep(3 * time.Second); _ = conn.Close(context.Background()) }()
	t.Cleanup(func() { <-done })
}

func cliTestDBAdminExec(ctx context.Context, dsn, sql string) error {
	cctx, cancel := context.WithTimeout(ctx, cliTestDBTimeout)
	defer cancel()
	conn, err := pgx.Connect(cctx, dsn)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	_, err = conn.Exec(cctx, sql)
	return err
}
