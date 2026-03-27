package ch

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/logwatch/server/internal/models"
)

func InsertMetrics(ctx context.Context, conn driver.Conn, hostID, hostName string, metrics []models.RawMetric) error {
	batch, err := conn.PrepareBatch(ctx, `INSERT INTO metrics (ts, host_id, host_name, name, value, tags)`)
	if err != nil {
		return fmt.Errorf("prepare metrics batch: %w", err)
	}

	now := time.Now().UTC()
	for _, m := range metrics {
		tags := m.Tags
		if tags == nil {
			tags = map[string]string{}
		}
		if err := batch.Append(now, hostID, hostName, m.Name, m.Value, tags); err != nil {
			return fmt.Errorf("metrics batch append: %w", err)
		}
	}
	return batch.Send()
}

// QueryMetricsLatest returns the latest value for each metric name on the given host(s).
func QueryMetricsLatest(ctx context.Context, conn driver.Conn, p models.MetricQueryParams) ([]models.MetricPoint, error) {
	var conditions []string
	var args []any

	if p.Host != "" {
		conditions = append(conditions, "host_name = ?")
		args = append(args, p.Host)
	}
	if len(p.Names) > 0 {
		placeholders := make([]string, len(p.Names))
		for i, n := range p.Names {
			placeholders[i] = "?"
			args = append(args, n)
		}
		conditions = append(conditions, fmt.Sprintf("name IN (%s)", strings.Join(placeholders, ",")))
	}
	if !p.From.IsZero() {
		conditions = append(conditions, "ts >= ?")
		args = append(args, p.From)
	}
	if !p.To.IsZero() {
		conditions = append(conditions, "ts <= ?")
		args = append(args, p.To)
	}

	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}

	sql := fmt.Sprintf(`
		SELECT ts, host_id, host_name, name, value
		FROM metrics %s
		ORDER BY ts DESC
		LIMIT 1000`, where)

	rows, err := conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("query metrics latest: %w", err)
	}
	defer rows.Close()

	var points []models.MetricPoint
	for rows.Next() {
		var p models.MetricPoint
		if err := rows.Scan(&p.Ts, &p.HostID, &p.HostName, &p.Name, &p.Value); err != nil {
			return nil, err
		}
		points = append(points, p)
	}
	return points, rows.Err()
}

// QueryMetricsRange returns a time series for the given params.
func QueryMetricsRange(ctx context.Context, conn driver.Conn, p models.MetricQueryParams) ([]models.MetricSeries, error) {
	from := p.From
	to := p.To
	if from.IsZero() {
		from = time.Now().Add(-1 * time.Hour)
	}
	if to.IsZero() {
		to = time.Now()
	}

	var conditions []string
	var args []any

	conditions = append(conditions, "ts >= ?")
	args = append(args, from)
	conditions = append(conditions, "ts <= ?")
	args = append(args, to)

	if p.Host != "" {
		conditions = append(conditions, "host_name = ?")
		args = append(args, p.Host)
	}
	if len(p.Names) > 0 {
		placeholders := make([]string, len(p.Names))
		for i, n := range p.Names {
			placeholders[i] = "?"
			args = append(args, n)
		}
		conditions = append(conditions, fmt.Sprintf("name IN (%s)", strings.Join(placeholders, ",")))
	}

	where := "WHERE " + strings.Join(conditions, " AND ")
	sql := fmt.Sprintf(`
		SELECT ts, host_id, host_name, name, value
		FROM metrics %s
		ORDER BY name, host_name, ts ASC
		LIMIT 50000`, where)

	rows, err := conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("query metrics range: %w", err)
	}
	defer rows.Close()

	// Group into series by name+hostname
	type key struct{ name, host string }
	seriesMap := map[key]*models.MetricSeries{}

	for rows.Next() {
		var pt models.MetricPoint
		if err := rows.Scan(&pt.Ts, &pt.HostID, &pt.HostName, &pt.Name, &pt.Value); err != nil {
			return nil, err
		}
		k := key{pt.Name, pt.HostName}
		if _, ok := seriesMap[k]; !ok {
			seriesMap[k] = &models.MetricSeries{Name: pt.Name, HostName: pt.HostName}
		}
		seriesMap[k].Points = append(seriesMap[k].Points, pt)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	result := make([]models.MetricSeries, 0, len(seriesMap))
	for _, s := range seriesMap {
		result = append(result, *s)
	}
	return result, nil
}

// CountMetricThreshold counts how many data points exceed a threshold in the window.
// Used by the alert engine.
func CountMetricThreshold(ctx context.Context, conn driver.Conn, metricName, hostPattern, agg, op string, threshold float64, windowM int) (float64, error) {
	from := time.Now().Add(-time.Duration(windowM) * time.Minute)

	var aggExpr string
	switch agg {
	case "max":
		aggExpr = "max(value)"
	case "min":
		aggExpr = "min(value)"
	default:
		aggExpr = "avg(value)"
	}

	var hostCond string
	var args []any
	args = append(args, metricName, from)
	if hostPattern != "" {
		hostCond = "AND match(host_name, ?)"
		args = append(args, hostPattern)
	}

	sql := fmt.Sprintf(`
		SELECT %s FROM metrics
		WHERE name = ? AND ts >= ? %s`, aggExpr, hostCond)

	var val float64
	if err := conn.QueryRow(ctx, sql, args...).Scan(&val); err != nil {
		return 0, err
	}

	// Evaluate operator
	switch op {
	case ">":
		if val > threshold {
			return val, nil
		}
	case ">=":
		if val >= threshold {
			return val, nil
		}
	case "<":
		if val < threshold {
			return val, nil
		}
	case "<=":
		if val <= threshold {
			return val, nil
		}
	}
	return 0, nil
}
