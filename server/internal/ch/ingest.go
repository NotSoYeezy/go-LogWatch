package ch

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/logwatch/server/internal/models"
)

func InsertLogs(ctx context.Context, conn driver.Conn, hostID, hostName string, entries []models.RawLogEntry) error {
	batch, err := conn.PrepareBatch(ctx, `INSERT INTO logs (ts, host_id, host_name, level, source, message, parsed, tags)`)
	if err != nil {
		return fmt.Errorf("prepare batch: %w", err)
	}

	now := time.Now().UTC()
	fiveMinFuture := now.Add(5 * time.Minute)

	for _, e := range entries {
		ts := e.Ts.UTC()
		if ts.IsZero() {
			ts = now
		}
		// Replace timestamps too far in the future
		if ts.After(fiveMinFuture) {
			ts = now
		}

		// Sanitize null bytes
		msg := strings.ReplaceAll(e.Message, "\x00", "")
		src := strings.ReplaceAll(e.Source, "\x00", "")

		// Serialize parsed to JSON string
		parsedStr := ""
		if e.Parsed != nil {
			b, _ := json.Marshal(e.Parsed)
			parsedStr = string(b)
		}

		tags := e.Tags
		if tags == nil {
			tags = map[string]string{}
		}

		if err := batch.Append(ts, hostID, hostName, e.Level, src, msg, parsedStr, tags); err != nil {
			return fmt.Errorf("batch append: %w", err)
		}
	}

	return batch.Send()
}
