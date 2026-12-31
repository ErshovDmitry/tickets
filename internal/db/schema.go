package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

func SchemaExists(ctx context.Context, q Queryer) (bool, error) {
	var exists bool
	if err := q.QueryRow(ctx, "SELECT to_regnamespace('ticket') IS NOT NULL").Scan(&exists); err != nil {
		return false, labelQueryError("probe schema", err)
	}
	return exists, nil
}

func RequireOwner(ctx context.Context, q Queryer) error {
	var isOwner bool
	if err := q.QueryRow(ctx, "SELECT current_user = 'ticket_owner' OR pg_has_role(current_user, 'ticket_owner', 'MEMBER')").Scan(&isOwner); err != nil {
		return labelQueryError("check owner", err)
	}
	if !isOwner {
		return ErrNeedsOwner
	}
	return nil
}

// WHY: only the ticket schema is dropped; the cluster-wide role ticket_app and the
// extension pg_trgm (CREATE EXTENSION ... WITH SCHEMA public, migrations/0002_indexes.sql:1)
// stay, while ALTER DEFAULT PRIVILEGES ... IN SCHEMA ticket (migrations/0003_rls.sql:25)
// goes with the schema and is recreated when migrations are applied again.
func DropTicketSchema(ctx context.Context, q interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}) error {
	if _, err := q.Exec(ctx, "DROP SCHEMA ticket CASCADE"); err != nil {
		return errors.New(MaskError(err))
	}
	return nil
}
