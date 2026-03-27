package db

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func Connect(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("pgxpool.New: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("postgres ping: %w", err)
	}
	return pool, nil
}

// Migrate runs all pending migrations. Each Migration.SQL may contain multiple
// statements separated by semicolons — they are split and executed one at a time
// to be compatible with pgx's extended query protocol.
func Migrate(ctx context.Context, pool *pgxpool.Pool, migrations []Migration) error {
	if _, err := pool.Exec(ctx, `SELECT pg_advisory_lock(12345678)`); err != nil {
		return fmt.Errorf("advisory lock: %w", err)
	}
	defer pool.Exec(ctx, `SELECT pg_advisory_unlock(12345678)`) //nolint:errcheck

	if _, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ DEFAULT NOW()
		)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	for _, m := range migrations {
		var exists bool
		if err := pool.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`, m.Version,
		).Scan(&exists); err != nil {
			return fmt.Errorf("check migration %s: %w", m.Version, err)
		}
		if exists {
			continue
		}

		// Split on semicolons and run each statement individually.
		for _, stmt := range splitStatements(m.SQL) {
			if _, err := pool.Exec(ctx, stmt); err != nil {
				return fmt.Errorf("apply migration %s statement %q: %w", m.Version, truncate(stmt, 80), err)
			}
		}

		if _, err := pool.Exec(ctx,
			`INSERT INTO schema_migrations(version) VALUES($1)`, m.Version,
		); err != nil {
			return fmt.Errorf("record migration %s: %w", m.Version, err)
		}
	}

	return seedAdmin(ctx, pool)
}

type Migration struct {
	Version string
	SQL     string
}

func seedAdmin(ctx context.Context, pool *pgxpool.Pool) error {
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("changeme"), 12)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO users(email, name, password, role)
		VALUES($1, $2, $3, $4)
		ON CONFLICT(email) DO NOTHING`,
		"admin@logwatch.local", "Admin", string(hash), "admin",
	)
	return err
}

// splitStatements splits a SQL string on semicolons, trimming whitespace,
// and returns only non-empty statements.
func splitStatements(sql string) []string {
	raw := strings.Split(sql, ";")
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
