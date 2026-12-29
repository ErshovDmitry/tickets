package db

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const unreachableDSN = "postgres://ticket_app@127.0.0.1:1/tickets?sslmode=disable"
const secret = "s3cr3t-pass"
const secretDSN = "postgres://ticket_app:" + secret + "@127.0.0.1:1/tickets?sslmode=disable"

func TestOpenConnectTimeout(t *testing.T) {
	for _, tc := range []struct {
		cfg     Config
		timeout time.Duration
	}{
		{Config{DSN: DefaultDSN, ConnectTimeout: 250 * time.Millisecond}, 250 * time.Millisecond},
		{Config{DSN: DefaultDSN}, 5 * time.Second},
	} {
		pc, err := poolConfig(tc.cfg)
		if err != nil {
			t.Fatal(err)
		}
		if pc.ConnConfig.ConnectTimeout != tc.timeout || pc.MaxConns != 4 {
			t.Fatalf("got %v/%d, want %v/4", pc.ConnConfig.ConnectTimeout, pc.MaxConns, tc.timeout)
		}
	}
	if afterReleaseTimeout != 2*time.Second || maxConnLifetime != 30*time.Minute || maxConnIdleTime != 5*time.Minute || healthCheckPeriod != 30*time.Second {
		t.Fatal("pool timing constants changed")
	}
}

func TestOpenFails(t *testing.T) {
	masked := Config{DSN: secretDSN, Password: secret}
	start := time.Now()
	_, err := Open(context.Background(), masked)
	if err == nil {
		t.Fatal("Open succeeded on unreachable port")
	}
	if time.Since(start) > 7*time.Second || err.Error() == "" || strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), EffectiveDSN(masked)) {
		t.Fatalf("elapsed=%v err=%q", time.Since(start), err.Error())
	}
	start = time.Now()
	if _, err := Open(context.Background(), Config{DSN: strings.Replace(unreachableDSN, "disable", "bogus", 1)}); err == nil || time.Since(start) > time.Second {
		t.Fatalf("invalid sslmode err=%v", err)
	}
}

func TestNilDBAndTxBeginFailsMasked(t *testing.T) {
	var d *DB
	d.Close()
	if d.Pool() != nil || d.Ping(context.Background()) == nil {
		t.Fatal("nil DB must be inert and Ping must fail")
	}
	if _, err := d.ResolvePrincipal(context.Background(), "alice"); !errors.Is(err, ErrPrincipalMissing) {
		t.Fatalf("nil DB err=%v", err)
	}
	empty := &DB{}
	empty.Close()
	if empty.Ping(context.Background()) == nil || empty.Pool() != nil {
		t.Fatal("DB without pool Ping must fail")
	}
	if _, err := empty.ResolvePrincipal(context.Background(), "alice"); !errors.Is(err, ErrPrincipalMissing) {
		t.Fatalf("DB without pool err=%v", err)
	}
	if err := empty.Tx(context.Background(), Principal{}, nil); !errors.Is(err, ErrDSNInvalid) {
		t.Fatalf("Tx without pool err=%v", err)
	}
	cfg := Config{DSN: secretDSN, Password: secret, ConnectTimeout: 250 * time.Millisecond}
	pc, err := poolConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), pc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	live := &DB{pool: pool, cfg: cfg}
	start := time.Now()
	if _, err := live.ResolvePrincipal(context.Background(), ""); !errors.Is(err, ErrPrincipalMissing) || time.Since(start) > 100*time.Millisecond {
		t.Fatal("empty login must fail on pool")
	}
	start = time.Now()
	if err := live.Tx(context.Background(), Principal{ID: 7, Role: "observer"}, func(pgx.Tx) error { t.Fatal("fn must not run"); return nil }); err == nil || time.Since(start) > 3*time.Second || strings.Contains(err.Error(), secret) {
		t.Fatalf("Tx err=%v elapsed=%v", err, time.Since(start))
	}
}
