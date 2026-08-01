package store

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/onaman/custom_dns/internal/api"
)

var (
	ErrNotFound      = errors.New("entry not found")
	ErrAlreadyExists = errors.New("entry already exists")
	ErrInvalidInput  = errors.New("invalid input")
)

// Store provides DNS entry persistence backed by Postgres.
type Store struct {
	pool *pgxpool.Pool
}

// New opens a connection pool to the given DSN.
func New(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Store{pool: pool}, nil
}

// Close releases the connection pool.
func (s *Store) Close() {
	s.pool.Close()
}

// Version returns the current list version.
func (s *Store) Version(ctx context.Context) (int64, error) {
	var raw string
	err := s.pool.QueryRow(ctx, `SELECT value FROM meta WHERE key = 'list_version'`).Scan(&raw)
	if err != nil {
		return 0, fmt.Errorf("get version: %w", err)
	}
	var v int64
	if _, err := fmt.Sscan(raw, &v); err != nil {
		return 0, fmt.Errorf("parse version %q: %w", raw, err)
	}
	return v, nil
}

// List returns all entries and the current version.
func (s *Store) List(ctx context.Context) (int64, []api.Entry, error) {
	version, err := s.Version(ctx)
	if err != nil {
		return 0, nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT hostname, ip FROM dns_entries ORDER BY hostname`)
	if err != nil {
		return 0, nil, fmt.Errorf("list entries: %w", err)
	}
	defer rows.Close()

	entries := make([]api.Entry, 0)
	for rows.Next() {
		var e api.Entry
		if err := rows.Scan(&e.Hostname, &e.IP); err != nil {
			return 0, nil, fmt.Errorf("scan entry: %w", err)
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return 0, nil, fmt.Errorf("iterate entries: %w", err)
	}
	return version, entries, nil
}

// Create inserts a new entry and bumps the list version.
func (s *Store) Create(ctx context.Context, hostname, ip string) (int64, error) {
	hostname, ip, err := normalize(hostname, ip)
	if err != nil {
		return 0, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		`INSERT INTO dns_entries (hostname, ip, updated_at) VALUES ($1, $2, $3)`,
		hostname, ip, time.Now().UTC(),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, ErrAlreadyExists
		}
		return 0, fmt.Errorf("insert entry: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return 0, ErrAlreadyExists
	}

	version, err := bumpVersion(ctx, tx)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return version, nil
}

// Update changes the IP for an existing hostname and bumps the list version.
func (s *Store) Update(ctx context.Context, hostname, ip string) (int64, error) {
	hostname, ip, err := normalize(hostname, ip)
	if err != nil {
		return 0, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		`UPDATE dns_entries SET ip = $2, updated_at = $3 WHERE hostname = $1`,
		hostname, ip, time.Now().UTC(),
	)
	if err != nil {
		return 0, fmt.Errorf("update entry: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return 0, ErrNotFound
	}

	version, err := bumpVersion(ctx, tx)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return version, nil
}

// Delete removes an entry and bumps the list version.
func (s *Store) Delete(ctx context.Context, hostname string) (int64, error) {
	hostname = strings.TrimSpace(strings.ToLower(hostname))
	if hostname == "" {
		return 0, fmt.Errorf("%w: hostname is required", ErrInvalidInput)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `DELETE FROM dns_entries WHERE hostname = $1`, hostname)
	if err != nil {
		return 0, fmt.Errorf("delete entry: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return 0, ErrNotFound
	}

	version, err := bumpVersion(ctx, tx)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return version, nil
}

func bumpVersion(ctx context.Context, tx pgx.Tx) (int64, error) {
	var raw string
	err := tx.QueryRow(ctx,
		`UPDATE meta SET value = (value::bigint + 1)::text WHERE key = 'list_version' RETURNING value`,
	).Scan(&raw)
	if err != nil {
		return 0, fmt.Errorf("bump version: %w", err)
	}
	var v int64
	if _, err := fmt.Sscan(raw, &v); err != nil {
		return 0, fmt.Errorf("parse bumped version %q: %w", raw, err)
	}
	return v, nil
}

func normalize(hostname, ip string) (string, string, error) {
	hostname = strings.TrimSpace(strings.ToLower(hostname))
	ip = strings.TrimSpace(ip)
	if hostname == "" {
		return "", "", fmt.Errorf("%w: hostname is required", ErrInvalidInput)
	}
	if strings.ContainsAny(hostname, " \t\r\n") {
		return "", "", fmt.Errorf("%w: hostname must not contain whitespace", ErrInvalidInput)
	}
	if parsed := net.ParseIP(ip); parsed == nil {
		return "", "", fmt.Errorf("%w: invalid IP address", ErrInvalidInput)
	}
	return hostname, ip, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}
