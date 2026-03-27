package ch

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/logwatch/server/internal/models"
)

func SearchLogs(ctx context.Context, conn driver.Conn, p models.LogSearchParams) ([]models.LogEntry, int, error) {
	if p.Limit <= 0 || p.Limit > 1000 {
		p.Limit = 100
	}
	if p.Order == "" {
		p.Order = "desc"
	}

	where, args := buildLogWhere(p)
	order := "DESC"
	if strings.ToLower(p.Order) == "asc" {
		order = "ASC"
	}

	// Count query
	countSQL := fmt.Sprintf(`SELECT count() FROM logs %s`, where)
	var total uint64
	if err := conn.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count logs: %w", err)
	}

	// Data query
	dataSQL := fmt.Sprintf(`
		SELECT ts, host_id, host_name, level, source, message, parsed, tags
		FROM logs %s
		ORDER BY ts %s
		LIMIT %d OFFSET %d`,
		where, order, p.Limit, p.Offset,
	)

	rows, err := conn.Query(ctx, dataSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query logs: %w", err)
	}
	defer rows.Close()

	var logs []models.LogEntry
	for rows.Next() {
		var e models.LogEntry
		var tags map[string]string
		if err := rows.Scan(&e.Ts, &e.HostID, &e.HostName, &e.Level, &e.Source, &e.Message, &e.Parsed, &tags); err != nil {
			return nil, 0, fmt.Errorf("scan log row: %w", err)
		}
		e.Tags = tags
		logs = append(logs, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return logs, int(total), nil
}

// StreamSince returns logs newer than the given cursor timestamp for SSE streaming.
func StreamSince(ctx context.Context, conn driver.Conn, since time.Time, hostFilter, levelFilter string) ([]models.LogEntry, error) {
	args := []any{since}
	conditions := []string{"ts > ?"}

	if hostFilter != "" {
		conditions = append(conditions, "host_name = ?")
		args = append(args, hostFilter)
	}
	if levelFilter != "" {
		levels := strings.Split(levelFilter, ",")
		placeholders := make([]string, len(levels))
		for i, l := range levels {
			placeholders[i] = "?"
			args = append(args, strings.TrimSpace(l))
		}
		conditions = append(conditions, fmt.Sprintf("level IN (%s)", strings.Join(placeholders, ",")))
	}

	sql := fmt.Sprintf(`
		SELECT ts, host_id, host_name, level, source, message, parsed, tags
		FROM logs WHERE %s
		ORDER BY ts ASC LIMIT 200`,
		strings.Join(conditions, " AND "),
	)

	rows, err := conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("stream query: %w", err)
	}
	defer rows.Close()

	var logs []models.LogEntry
	for rows.Next() {
		var e models.LogEntry
		var tags map[string]string
		if err := rows.Scan(&e.Ts, &e.HostID, &e.HostName, &e.Level, &e.Source, &e.Message, &e.Parsed, &tags); err != nil {
			return nil, err
		}
		e.Tags = tags
		logs = append(logs, e)
	}
	return logs, rows.Err()
}

func buildLogWhere(p models.LogSearchParams) (string, []any) {
	var conditions []string
	var args []any

	if !p.From.IsZero() {
		conditions = append(conditions, "ts >= ?")
		args = append(args, p.From)
	}
	if !p.To.IsZero() {
		conditions = append(conditions, "ts <= ?")
		args = append(args, p.To)
	}
	if p.Host != "" {
		conditions = append(conditions, "host_name = ?")
		args = append(args, p.Host)
	}
	if p.Level != "" {
		levels := strings.Split(p.Level, ",")
		placeholders := make([]string, len(levels))
		for i, l := range levels {
			placeholders[i] = "?"
			args = append(args, strings.TrimSpace(l))
		}
		conditions = append(conditions, fmt.Sprintf("level IN (%s)", strings.Join(placeholders, ",")))
	}
	if p.Source != "" {
		conditions = append(conditions, "source LIKE ?")
		args = append(args, strings.ReplaceAll(p.Source, "*", "%"))
	}
	if p.Q != "" {
		conditions = append(conditions, "positionCaseInsensitive(message, ?) > 0")
		args = append(args, p.Q)
	}

	if len(conditions) == 0 {
		return "", args
	}
	return "WHERE " + strings.Join(conditions, " AND "), args
}
