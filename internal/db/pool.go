package db

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const afterReleaseTimeout, maxConnLifetime, maxConnIdleTime, healthCheckPeriod = 2 * time.Second, 30 * time.Minute, 5 * time.Minute, 30 * time.Second

type Principal struct {
	Login string
	ID    int64
	Role  string
}

type DB struct {
	pool *pgxpool.Pool
	cfg  Config
}

func poolConfig(cfg Config) (*pgxpool.Config, error) {
	pc, err := pgxpool.ParseConfig(EffectiveDSN(cfg))
	if err != nil {
		return nil, maskedError(err, cfg)
	}
	maxConns := cfg.MaxConns
	if maxConns <= 0 {
		maxConns = defaultMaxConns
	}
	timeout := connectTimeout(cfg)
	pc.MaxConns = maxConns
	pc.ConnConfig.ConnectTimeout = timeout
	return pc, nil
}

func Open(ctx context.Context, cfg Config) (*DB, error) {
	pc, err := poolConfig(cfg)
	if err != nil {
		return nil, err
	}
	pc.MinConns = 0
	pc.MaxConnLifetime = maxConnLifetime
	pc.MaxConnIdleTime = maxConnIdleTime
	pc.HealthCheckPeriod = healthCheckPeriod
	pc.AfterRelease = afterRelease
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, maskedError(err, cfg)
	}
	d := &DB{pool: pool, cfg: cfg}
	if err := d.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return d, nil
}

func afterRelease(conn *pgx.Conn) bool {
	// WHY: pgxpool does not pass a context to AfterRelease, so the cleanup is bounded to avoid hanging a returned connection.
	ctx, cancel := context.WithTimeout(context.Background(), afterReleaseTimeout)
	defer cancel()
	// WHY: pg_advisory_lock survives RESET ALL, so locks are released before the session settings are reset.
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_unlock_all()"); err != nil {
		return false
	}
	// WHY: RESET ALL clears SET LOCAL settings in case a transaction leaked; pgxpool kills non-idle connections before this callback.
	if _, err := conn.Exec(ctx, "RESET ALL"); err != nil {
		return false
	}
	return true
}

func connectTimeout(cfg Config) time.Duration {
	if cfg.ConnectTimeout <= 0 {
		return defaultConnectTimeout
	}
	return cfg.ConnectTimeout
}

func maskedError(err error, cfg Config) error {
	return errors.New(MaskError(err, cfg.Password, DSNPassword(EffectiveDSN(cfg))))
}

func (d *DB) Close() {
	if d == nil || d.pool == nil {
		return
	}
	d.pool.Close()
}

func (d *DB) Pool() *pgxpool.Pool {
	if d == nil {
		return nil
	}
	return d.pool
}

func (d *DB) Ping(ctx context.Context) error {
	if d == nil || d.pool == nil {
		return ErrDSNInvalid
	}
	pctx, cancel := context.WithTimeout(ctx, connectTimeout(d.cfg))
	defer cancel()
	if err := d.pool.Ping(pctx); err != nil {
		return maskedError(err, d.cfg)
	}
	return nil
}

func (d *DB) ResolvePrincipal(ctx context.Context, login string) (Principal, error) {
	if login == "" || d == nil || d.pool == nil {
		return Principal{}, ErrPrincipalMissing
	}
	var p Principal
	p.Login = login
	err := d.pool.QueryRow(ctx, "SELECT user_id, user_role FROM ticket.app_resolve_principal($1)", login).
		Scan(&p.ID, &p.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrPrincipalMissing
	}
	if err != nil {
		return Principal{}, maskedError(err, d.cfg)
	}
	return p, nil
}

func (d *DB) configureTx(ctx context.Context, tx pgx.Tx, p Principal) error {
	if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1::text, true), set_config('app.user_role', $2::text, true)", strconv.FormatInt(p.ID, 10), p.Role); err != nil {
		return maskedError(err, d.cfg)
	}
	for _, q := range []string{"SET LOCAL lock_timeout = '5s'", "SET LOCAL statement_timeout = '30s'", "SET LOCAL idle_in_transaction_session_timeout = '15s'"} {
		if _, err := tx.Exec(ctx, q); err != nil {
			return maskedError(err, d.cfg)
		}
	}
	return nil
}

func (d *DB) Tx(ctx context.Context, p Principal, fn func(pgx.Tx) error) error {
	if d.Pool() == nil {
		return ErrDSNInvalid
	}
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return maskedError(err, d.cfg)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return d.runTx(ctx, tx, p, fn)
}

func (d *DB) runTx(ctx context.Context, tx pgx.Tx, p Principal, fn func(pgx.Tx) error) error {
	if err := d.configureTx(ctx, tx, p); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return maskedError(err, d.cfg)
	}
	return nil
}
