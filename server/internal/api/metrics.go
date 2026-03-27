package api

import (
	"strings"
	"time"

	chdriver "github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/gofiber/fiber/v2"
	"github.com/logwatch/server/internal/ch"
	"github.com/logwatch/server/internal/db"
	"github.com/logwatch/server/internal/models"
)

func parseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339, s)
}

type MetricsHandler struct {
	hosts *db.HostStore
	ch    chdriver.Conn
}

func NewMetricsHandler(hosts *db.HostStore, chConn chdriver.Conn) *MetricsHandler {
	return &MetricsHandler{hosts: hosts, ch: chConn}
}

// GET /api/v1/metrics/query — latest values
func (h *MetricsHandler) Query(c *fiber.Ctx) error {
	if h.ch == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(errResp("DEGRADED", "metrics unavailable"))
	}

	p := models.MetricQueryParams{
		Host: c.Query("host"),
	}
	if names := c.Query("names"); names != "" {
		p.Names = strings.Split(names, ",")
	}
	p.From, _ = parseTime(c.Query("from"))
	p.To, _ = parseTime(c.Query("to"))

	points, err := ch.QueryMetricsLatest(c.Context(), h.ch, p)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", err.Error()))
	}
	if points == nil {
		points = []models.MetricPoint{}
	}
	return c.JSON(fiber.Map{"points": points})
}

// GET /api/v1/metrics/range — time series
func (h *MetricsHandler) Range(c *fiber.Ctx) error {
	if h.ch == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(errResp("DEGRADED", "metrics unavailable"))
	}

	p := models.MetricQueryParams{
		Host: c.Query("host"),
		Step: c.Query("step"),
	}
	if names := c.Query("names"); names != "" {
		p.Names = strings.Split(names, ",")
	}
	p.From, _ = parseTime(c.Query("from"))
	p.To, _ = parseTime(c.Query("to"))

	series, err := ch.QueryMetricsRange(c.Context(), h.ch, p)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", err.Error()))
	}
	if series == nil {
		series = []models.MetricSeries{}
	}
	return c.JSON(fiber.Map{"series": series})
}
