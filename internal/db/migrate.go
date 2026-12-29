package db

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var embeddedMigrations embed.FS
var migrationFileRe = regexp.MustCompile(`^([0-9]{4})_([a-z0-9]+(?:_[a-z0-9]+)*)\.sql$`)

type migration struct {
	version             int
	name, sql, checksum string
}
type MigrateResult struct {
	From, To         int
	Applied, Skipped []string
}
type dbConn interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func loadMigrations(fsys fs.FS) ([]migration, error) {
	root, err := fs.Sub(fsys, "migrations")
	if err != nil {
		return nil, fmt.Errorf("migrations: %w", err)
	}
	entries, err := fs.ReadDir(root, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	out := make([]migration, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		match := migrationFileRe.FindStringSubmatch(name)
		if match == nil {
			return nil, fmt.Errorf("invalid migration filename %q", name)
		}
		version, _ := strconv.Atoi(match[1])
		body, readErr := fs.ReadFile(root, name)
		if readErr != nil {
			return nil, fmt.Errorf("read migration %s: %w", name, readErr)
		}
		sum := sha256.Sum256(body)
		out = append(out, migration{version: version, name: name, sql: string(body), checksum: hex.EncodeToString(sum[:])})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	for i, m := range out {
		if m.version != i+1 {
			return nil, fmt.Errorf("migration numbering gap: expected %d, got %d (%s)", i+1, m.version, m.name)
		}
	}
	return out, nil
}
func validDB(db *DB) bool { return db != nil && db.Pool() != nil }
func EnsureSchema(ctx context.Context, db *DB) error {
	if !validDB(db) {
		return ErrDSNInvalid
	}
	return db.bootstrap(ctx, db.Pool())
}
func Migrate(ctx context.Context, db *DB) (MigrateResult, error) {
	return migrate(ctx, db, embeddedMigrations)
}
func migrate(ctx context.Context, db *DB, fsys fs.FS) (MigrateResult, error) {
	if !validDB(db) {
		return MigrateResult{}, ErrDSNInvalid
	}
	migrations, err := loadMigrations(fsys)
	if err != nil {
		return MigrateResult{}, err
	}
	conn, err := db.Pool().Acquire(ctx)
	if err != nil {
		return MigrateResult{}, maskedError(err, db.cfg)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(hashtext('ticket:db:migrate'))"); err != nil {
		return MigrateResult{}, maskedError(err, db.cfg)
	}
	defer func() {
		uctx, cancel := context.WithTimeout(context.Background(), afterReleaseTimeout)
		defer cancel()
		_, _ = conn.Exec(uctx, "SELECT pg_advisory_unlock(hashtext('ticket:db:migrate'))")
	}()
	return db.runMigrations(ctx, conn, migrations)
}
func (d *DB) runMigrations(ctx context.Context, conn *pgxpool.Conn, ms []migration) (MigrateResult, error) {
	var isOwner bool
	if err := conn.QueryRow(ctx, "SELECT current_user = 'ticket_owner' OR pg_has_role(current_user, 'ticket_owner', 'MEMBER')").Scan(&isOwner); err != nil {
		return MigrateResult{}, maskedError(err, d.cfg)
	}
	if !isOwner {
		return MigrateResult{}, ErrNeedsOwner
	}
	if err := d.bootstrap(ctx, conn); err != nil {
		return MigrateResult{}, err
	}
	from, err := d.currentVersion(ctx, conn)
	if err != nil {
		return MigrateResult{}, err
	}
	return d.applyMigrations(ctx, conn, ms, from)
}
func (d *DB) applyMigrations(ctx context.Context, conn *pgxpool.Conn, ms []migration, from int) (MigrateResult, error) {
	res := MigrateResult{From: from, To: from}
	for _, m := range ms {
		applied, err := d.applyMigration(ctx, conn, m)
		if err != nil {
			return MigrateResult{}, err
		}
		if applied {
			res.Applied = append(res.Applied, m.name)
			res.To = max(res.To, m.version)
		} else {
			res.Skipped = append(res.Skipped, m.name)
		}
	}
	return res, nil
}
func (d *DB) bootstrap(ctx context.Context, conn dbConn) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return maskedError(err, d.cfg)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	for _, q := range []string{"CREATE SCHEMA IF NOT EXISTS ticket", "CREATE TABLE IF NOT EXISTS ticket.schema_migrations (version int PRIMARY KEY, name text NOT NULL, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())"} {
		if _, err := tx.Exec(ctx, q); err != nil {
			return maskedError(err, d.cfg)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return maskedError(err, d.cfg)
	}
	return nil
}
func (d *DB) applyMigration(ctx context.Context, conn *pgxpool.Conn, m migration) (bool, error) {
	var stored string
	err := conn.QueryRow(ctx, "SELECT checksum FROM ticket.schema_migrations WHERE version = $1", m.version).Scan(&stored)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, maskedError(err, d.cfg)
	}
	if err != nil {
		return d.txApply(ctx, conn, m)
	}
	if stored != m.checksum {
		return false, fmt.Errorf("migration %d (%s): checksum mismatch", m.version, m.name)
	}
	return false, nil
}
func (d *DB) txApply(ctx context.Context, conn *pgxpool.Conn, m migration) (bool, error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return false, maskedError(err, d.cfg)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := d.execMigration(ctx, tx, m); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("migration %d (%s): %w", m.version, m.name, maskedError(err, d.cfg))
	}
	return true, nil
}
func (d *DB) execMigration(ctx context.Context, tx pgx.Tx, m migration) error {
	if _, err := tx.Exec(ctx, m.sql); err != nil {
		return fmt.Errorf("migration %d (%s): %w", m.version, m.name, maskedError(err, d.cfg))
	}
	if _, err := tx.Exec(ctx, "INSERT INTO ticket.schema_migrations (version, name, checksum) VALUES ($1, $2, $3)", m.version, m.name, m.checksum); err != nil {
		return fmt.Errorf("migration %d (%s): %w", m.version, m.name, maskedError(err, d.cfg))
	}
	return nil
}
func CurrentVersion(ctx context.Context, db *DB) (int, error) {
	if !validDB(db) {
		return 0, ErrDSNInvalid
	}
	var exists bool
	if err := db.Pool().QueryRow(ctx, "SELECT to_regclass('ticket.schema_migrations') IS NOT NULL").Scan(&exists); err != nil {
		return 0, maskedError(err, db.cfg)
	}
	if !exists {
		return 0, nil
	}
	return db.currentVersion(ctx, db.Pool())
}
func (d *DB) currentVersion(ctx context.Context, q dbConn) (int, error) {
	var version int
	if err := q.QueryRow(ctx, "SELECT COALESCE(max(version), 0) FROM ticket.schema_migrations").Scan(&version); err != nil {
		return 0, maskedError(err, d.cfg)
	}
	return version, nil
}
