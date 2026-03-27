package ch

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// Connect opens a ClickHouse connection.
// It first connects to the "default" database, creates the target database if
// needed, then reconnects using that database so all subsequent queries work.
func Connect(ctx context.Context, dsn string) (driver.Conn, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse clickhouse DSN: %w", err)
	}

	host := u.Host
	if host == "" {
		host = "localhost:9000"
	}

	dbName := "default"
	if p := strings.TrimPrefix(u.Path, "/"); p != "" {
		dbName = p
	}

	username := "default"
	password := ""
	if u.User != nil {
		if u.User.Username() != "" {
			username = u.User.Username()
		}
		password, _ = u.User.Password()
	}

	// Step 1: connect to "default" so we can create the target database.
	bootstrap, err := clickhouse.Open(&clickhouse.Options{
		Addr: []string{host},
		Auth: clickhouse.Auth{
			Database: "default",
			Username: username,
			Password: password,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("clickhouse bootstrap open: %w", err)
	}
	if err := bootstrap.Ping(ctx); err != nil {
		return nil, fmt.Errorf("clickhouse ping: %w", err)
	}

	// Step 2: create target database if it doesn't exist.
	if dbName != "default" {
		if err := bootstrap.Exec(ctx, fmt.Sprintf(
			"CREATE DATABASE IF NOT EXISTS %s", dbName,
		)); err != nil {
			return nil, fmt.Errorf("create database %s: %w", dbName, err)
		}
	}
	bootstrap.Close()

	// Step 3: reconnect using the target database.
	conn, err := clickhouse.Open(&clickhouse.Options{
		Addr: []string{host},
		Auth: clickhouse.Auth{
			Database: dbName,
			Username: username,
			Password: password,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("clickhouse open: %w", err)
	}
	if err := conn.Ping(ctx); err != nil {
		return nil, fmt.Errorf("clickhouse ping (db=%s): %w", dbName, err)
	}
	return conn, nil
}

func InitSchema(ctx context.Context, conn driver.Conn, sql string) error {
	for _, stmt := range splitSQL(sql) {
		stmt = trimSQL(stmt)
		if stmt == "" {
			continue
		}
		if err := conn.Exec(ctx, stmt); err != nil {
			preview := stmt
			if len(preview) > 120 {
				preview = preview[:120] + "..."
			}
			return fmt.Errorf("clickhouse schema: %w\nSQL: %s", err, preview)
		}
	}
	return nil
}

func splitSQL(sql string) []string {
	return strings.Split(sql, ";")
}

func trimSQL(sql string) string {
	return strings.TrimSpace(sql)
}
