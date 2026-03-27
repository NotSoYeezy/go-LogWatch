package ch

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/logwatch/server/internal/models"
)

func InsertChecks(ctx context.Context, conn driver.Conn, hostID string, checks []models.RawCheckResult) error {
	batch, err := conn.PrepareBatch(ctx, `INSERT INTO check_results (ts, host_id, check_name, status, duration_ms, message)`)
	if err != nil {
		return fmt.Errorf("prepare checks batch: %w", err)
	}

	now := time.Now().UTC()
	for _, c := range checks {
		if err := batch.Append(now, hostID, c.Name, c.Status, c.DurationMs, c.Message); err != nil {
			return fmt.Errorf("checks batch append: %w", err)
		}
	}
	return batch.Send()
}

// QueryChecksLatest returns the most recent result for each check on each host.
// hostID filters by host UUID; pass empty string for all hosts.
func QueryChecksLatest(ctx context.Context, conn driver.Conn, hostID string) ([]models.CheckResult, error) {
	var args []any
	hostCond := ""
	if hostID != "" {
		hostCond = "WHERE host_id = ?"
		args = append(args, hostID)
	}

	// Use max(ts) for the timestamp and argMax for the other fields
	sql := fmt.Sprintf(`
		SELECT
			max(ts)                 AS ts,
			host_id,
			''                      AS host_name,
			check_name,
			argMax(status, ts)      AS status,
			argMax(duration_ms, ts) AS duration_ms,
			argMax(message, ts)     AS message
		FROM check_results
		%s
		GROUP BY host_id, check_name
		ORDER BY check_name`, hostCond)

	rows, err := conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("query checks latest: %w", err)
	}
	defer rows.Close()

	var results []models.CheckResult
	for rows.Next() {
		var r models.CheckResult
		if err := rows.Scan(&r.Ts, &r.HostID, &r.HostName, &r.CheckName, &r.Status, &r.DurationMs, &r.Message); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, rows.Err()
}

// QueryChecksHistory returns recent check results for a specific check.
func QueryChecksHistory(ctx context.Context, conn driver.Conn, hostID, checkName string, limit int) ([]models.CheckResult, error) {
	if limit <= 0 {
		limit = 100
	}
	var conditions []string
	var args []any
	if hostID != "" {
		conditions = append(conditions, "host_id = ?")
		args = append(args, hostID)
	}
	if checkName != "" {
		conditions = append(conditions, "check_name = ?")
		args = append(args, checkName)
	}
	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}

	sql := fmt.Sprintf(`
		SELECT ts, host_id, '' AS host_name, check_name, status, duration_ms, message
		FROM check_results %s
		ORDER BY ts DESC LIMIT %d`, where, limit)

	rows, err := conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("query checks history: %w", err)
	}
	defer rows.Close()

	var results []models.CheckResult
	for rows.Next() {
		var r models.CheckResult
		if err := rows.Scan(&r.Ts, &r.HostID, &r.HostName, &r.CheckName, &r.Status, &r.DurationMs, &r.Message); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, rows.Err()
}

// CountCheckFailures counts recent failures for a check — used by alert engine.
func CountCheckFailures(ctx context.Context, conn driver.Conn, checkName string, hosts []string, ofLastM int) (int, error) {
	var hostCond string
	var args []any
	args = append(args, checkName, ofLastM)
	if len(hosts) > 0 {
		placeholders := make([]string, len(hosts))
		for i, h := range hosts {
			placeholders[i] = "?"
			args = append(args, h)
		}
		hostCond = fmt.Sprintf("AND host_id IN (%s)", strings.Join(placeholders, ","))
	}

	sql := fmt.Sprintf(`
		SELECT countIf(status = 'fail')
		FROM (
			SELECT status FROM check_results
			WHERE check_name = ? %s
			ORDER BY ts DESC LIMIT ?
		)`, hostCond)

	var count uint64
	if err := conn.QueryRow(ctx, sql, args...).Scan(&count); err != nil {
		return 0, err
	}
	return int(count), nil
}
