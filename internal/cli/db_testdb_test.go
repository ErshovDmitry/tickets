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
	cliTestDBAllowEnv, cliTestDBDSNEnv = "TICKETS_TEST_DB_ALLOW", "TICKETS_TEST_DB_DSN"
	cliTestDBPrefix, cliTestDBAdminDB  = "tickets_test_", "postgres"
	cliTestDBOwner, cliTestDBAppUser   = "ticket_owner", "ticket_app"
	cliTestDBTimeout, cliTestDBLock    = 10 * time.Second, "SELECT pg_advisory_lock(hashtext('ticket:db:migrate'))"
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
	owner, app, admin = cliTestDBDSN(parsed, name, parsed.User), cliTestDBDSN(parsed, name, url.User(cliTestDBAppUser)), cliTestDBDSN(parsed, cliTestDBAdminDB, parsed.User)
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

func cliTestDBDSN(u *url.URL, name string, user *url.Userinfo) string {
	clone := *u
	clone.User, clone.Path, clone.RawPath = user, "/"+name, ""
	q := clone.Query()
	if q.Get("sslmode") == "" && !q.Has("ssl") {
		q.Set("sslmode", "disable")
		clone.RawQuery = q.Encode()
	}
	return clone.String()
}

func cliTestDBAssertPassword(t *testing.T, label, dsn, want string) {
	t.Helper()
	u, err := cliTestDBParseDSN(dsn)
	if err != nil {
		t.Fatalf("%s DSN: %v", label, err)
	}
	if got, has := u.User.Password(); got != want || has != (want != "") {
		t.Fatalf("%s DSN password = %q (set=%v), want %q", label, got, has, want)
	}
}

func TestCliTestDBDSNUserinfo(t *testing.T) {
	pw := "ownerpw"
	u, _ := url.Parse("postgres://ticket_owner:" + pw + "@127.0.0.1:55432/tickets?sslmode=disable")
	cliTestDBAssertPassword(t, "owner", cliTestDBDSN(u, cliTestDBPrefix+"x", u.User), pw)
	cliTestDBAssertPassword(t, "app", cliTestDBDSN(u, cliTestDBPrefix+"x", url.User(cliTestDBAppUser)), "")
	t.Run("testDB keeps base password in owner and admin DSN", func(t *testing.T) {
		t.Setenv(cliTestDBDSNEnv, "postgres://"+cliTestDBOwner+":"+pw+"@127.0.0.1:55432/"+cliTestDBAdminDB+"?sslmode=disable")
		ownerDSN, appDSN, adminDSN := testDB(t)
		cliTestDBAssertPassword(t, "owner", ownerDSN, pw)
		cliTestDBAssertPassword(t, "app", appDSN, "")
		cliTestDBAssertPassword(t, "admin", adminDSN, pw)
	})
}

func cliTestDBHoldMigrateLock(t *testing.T, dsn string) {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatalf("test db: lock connect: %v", err)
	}
	if _, err := conn.Exec(context.Background(), cliTestDBLock); err != nil {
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
