package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// EnsureAdGuardSchema creates the table used by the AdGuard Home plugin.
// init.sql only runs on fresh databases, so existing ones get it from here.
func (s *Store) EnsureAdGuardSchema(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS adguard_managed (
		instance text NOT NULL,
		hostname text NOT NULL,
		PRIMARY KEY (instance, hostname)
	)`)
	if err != nil {
		return fmt.Errorf("create adguard_managed: %w", err)
	}
	return nil
}

// AdGuardManaged returns the hostnames CustomDNS manages in an AdGuard Home
// instance.
func (s *Store) AdGuardManaged(ctx context.Context, instance string) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT hostname FROM adguard_managed WHERE instance = $1`, instance)
	if err != nil {
		return nil, fmt.Errorf("list managed hostnames: %w", err)
	}
	hostnames, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list managed hostnames: %w", err)
	}
	return hostnames, nil
}

// SetAdGuardManaged replaces the set of managed hostnames for an instance.
// hostnames must not be nil.
func (s *Store) SetAdGuardManaged(ctx context.Context, instance string, hostnames []string) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`DELETE FROM adguard_managed WHERE instance = $1 AND hostname <> ALL($2::text[])`,
			instance, hostnames,
		); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO adguard_managed (instance, hostname)
			 SELECT $1, unnest($2::text[]) ON CONFLICT DO NOTHING`,
			instance, hostnames,
		)
		return err
	})
	if err != nil {
		return fmt.Errorf("save managed hostnames: %w", err)
	}
	return nil
}
