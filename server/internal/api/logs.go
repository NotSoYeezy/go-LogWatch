package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/logwatch/server/internal/ch"
	"github.com/logwatch/server/internal/db"
	"github.com/logwatch/server/internal/models"

	chdriver "github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

type LogsHandler struct {
	hosts *db.HostStore
	ch    chdriver.Conn
}

func NewLogsHandler(hosts *db.HostStore, chConn chdriver.Conn) *LogsHandler {
	return &LogsHandler{hosts: hosts, ch: chConn}
}

func (h *LogsHandler) Search(c *fiber.Ctx) error {
	if h.ch == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(errResp("DEGRADED", "log storage unavailable"))
	}
	p, err := parseSearchParams(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", err.Error()))
	}

	logs, total, err := ch.SearchLogs(c.Context(), h.ch, p)
	if err != nil {
		slog.Error("search logs", "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", "query failed"))
	}

	if logs == nil {
		logs = []models.LogEntry{}
	}

	return c.JSON(models.LogSearchResponse{
		Logs:    logs,
		Total:   total,
		HasMore: p.Offset+len(logs) < total,
	})
}

func (h *LogsHandler) Stream(c *fiber.Ctx) error {
	if h.ch == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(errResp("DEGRADED", "log storage unavailable"))
	}
	hostFilter := c.Query("host")
	levelFilter := c.Query("level")

	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")

	c.Status(fiber.StatusOK)

	ctx := c.Context()
	cursor := time.Now().UTC().Add(-5 * time.Second)

	ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()

		// Send a comment to establish the connection
		fmt.Fprintf(w, ": connected\n\n")
		w.Flush()

		for {
			select {
			case <-ticker.C:
				logs, err := ch.StreamSince(ctx, h.ch, cursor, hostFilter, levelFilter)
				if err != nil {
					slog.Error("stream logs", "err", err)
					continue
				}
				for _, entry := range logs {
					if entry.Ts.After(cursor) {
						cursor = entry.Ts
					}
					data, _ := json.Marshal(entry)
					fmt.Fprintf(w, "data: %s\n\n", data)
				}
				if err := w.Flush(); err != nil {
					return
				}
			}
		}
	})

	return nil
}

func (h *LogsHandler) ListHosts(c *fiber.Ctx) error {
	hosts, err := h.hosts.List(c.Context())
	if err != nil {
		slog.Error("list hosts", "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", "query failed"))
	}
	if hosts == nil {
		hosts = []*models.Host{}
	}
	return c.JSON(fiber.Map{"hosts": hosts})
}

func parseSearchParams(c *fiber.Ctx) (models.LogSearchParams, error) {
	var p models.LogSearchParams

	p.Q = c.Query("q")
	p.Host = c.Query("host")
	p.Level = c.Query("level")
	p.Source = c.Query("source")
	p.Order = c.Query("order", "desc")

	if fromStr := c.Query("from"); fromStr != "" {
		t, err := time.Parse(time.RFC3339, fromStr)
		if err != nil {
			return p, fmt.Errorf("invalid 'from' timestamp")
		}
		p.From = t
	} else {
		p.From = time.Now().Add(-1 * time.Hour)
	}

	if toStr := c.Query("to"); toStr != "" {
		t, err := time.Parse(time.RFC3339, toStr)
		if err != nil {
			return p, fmt.Errorf("invalid 'to' timestamp")
		}
		p.To = t
	}

	if limitStr := c.Query("limit"); limitStr != "" {
		n, err := strconv.Atoi(limitStr)
		if err != nil || n < 1 {
			return p, fmt.Errorf("invalid 'limit'")
		}
		p.Limit = n
	} else {
		p.Limit = 100
	}

	if offsetStr := c.Query("offset"); offsetStr != "" {
		n, err := strconv.Atoi(offsetStr)
		if err != nil || n < 0 {
			return p, fmt.Errorf("invalid 'offset'")
		}
		p.Offset = n
	}

	return p, nil
}
