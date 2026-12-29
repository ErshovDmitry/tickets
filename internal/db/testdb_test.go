package db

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
)

const (
	testDBAllowEnv  = "TICKETS_TEST_DB_ALLOW"
	testDBDSNEnv    = "TICKETS_TEST_DB_DSN"
	testDBPrefix    = "tickets_test_"
	testDBAdminName = "postgres"
	testDBOwnerRole = "ticket_owner"
	testDBAppUser   = "ticket_app"
	testDBHost      = "127.0.0.1"
	testDBPort      = "55432"
	testDBTimeout   = 10 * time.Second
)

var testDBCounter, testDBNameRe = atomic.Uint64{}, regexp.MustCompile(`^tickets_test_[a-z0-9_]+$`)

func testDB(t *testing.T) (string, string) {
	t.Helper()
	base := os.Getenv(testDBDSNEnv)
	if os.Getenv(testDBAllowEnv) != "1" || base == "" {
		t.Skip(testDBAllowEnv + "=1 and " + testDBDSNEnv + " required")
	}
	parsed, err := parseTestDBDSN(base)
	if err != nil {
		t.Fatalf("test db: %s: %v", testDBDSNEnv, err)
	}
	name := fmt.Sprintf("%s%d_%d", testDBPrefix, os.Getpid(), testDBCounter.Add(1))
	if err := createTestDB(context.Background(), parsed, name); err != nil {
		t.Fatalf("test db: create %s: %s", name, MaskError(err, DSNPassword(base)))
	}
	t.Logf("testdb created: %s", name)
	t.Cleanup(func() { dropTestDB(t, parsed, name) })
	return dsnWithDatabase(parsed, name, parsed.User).String(), dsnWithDatabase(parsed, name, url.User(testDBAppUser)).String()
}
func migratedTestDB(t *testing.T) (*DB, string) {
	t.Helper()
	ownerDSN, _ := testDB(t)
	d := openTestDB(t, ownerDSN)
	ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
	defer cancel()
	if _, err := Migrate(ctx, d); err != nil {
		t.Fatalf("test db: migrate: %s", MaskError(err, DSNPassword(ownerDSN)))
	}
	return d, ownerDSN
}
func openTestDB(t *testing.T, ownerDSN string) *DB {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testDBTimeout)
	defer cancel()
	d, err := Open(ctx, Config{DSN: ownerDSN, ConnectTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("test db: open: %s", MaskError(err, DSNPassword(ownerDSN)))
	}
	t.Cleanup(d.Close)
	return d
}
func parseTestDBDSN(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || !isPostgresScheme(u.Scheme) {
		return nil, ErrDSNInvalid
	}
	if !isLoopbackTarget(u) {
		return nil, fmt.Errorf("test DSN must target %s:%s", testDBHost, testDBPort)
	}
	return u, nil
}
func isPostgresScheme(s string) bool { return s == "postgres" || s == "postgresql" }
func isLoopbackTarget(u *url.URL) bool {
	return u.Hostname() == testDBHost && u.Port() == testDBPort
}
func dsnWithDatabase(u *url.URL, name string, user *url.Userinfo) *url.URL {
	clone := *u
	clone.User = user
	clone.Path = "/" + name
	clone.RawPath = ""
	return &clone
}
func validateTestDBName(name string) error {
	if !strings.HasPrefix(name, testDBPrefix) || !testDBNameRe.MatchString(name) {
		return fmt.Errorf("test db name %q is not a %s* identifier", name, testDBPrefix)
	}
	return nil
}
func createTestDB(ctx context.Context, u *url.URL, name string) error {
	if err := validateTestDBName(name); err != nil {
		return err
	}
	return execOnAdmin(ctx, u, "CREATE DATABASE "+name+" OWNER "+testDBOwnerRole)
}
func dropTestDB(t *testing.T, u *url.URL, name string) {
	t.Helper()
	if err := validateTestDBName(name); err != nil {
		t.Fatalf("test db cleanup refused: %v", err)
	}
	if err := execOnAdmin(context.Background(), u, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
		t.Errorf("test db cleanup %s: %s", name, MaskError(err, DSNPassword(u.String())))
		return
	}
	t.Logf("testdb dropped: %s", name)
}
func execOnAdmin(ctx context.Context, u *url.URL, sql string) error {
	cctx, cancel := context.WithTimeout(ctx, testDBTimeout)
	defer cancel()
	conn, err := pgx.Connect(cctx, dsnWithDatabase(u, testDBAdminName, u.User).String())
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	_, err = conn.Exec(cctx, sql)
	return err
}
