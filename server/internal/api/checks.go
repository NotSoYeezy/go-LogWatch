package api

import (
	"log/slog"

	chdriver "github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/gofiber/fiber/v2"
	"github.com/logwatch/server/internal/ch"
	"github.com/logwatch/server/internal/db"
	"github.com/logwatch/server/internal/models"
)

type ChecksHandler struct {
	hosts *db.HostStore
	ch    chdriver.Conn
}

func NewChecksHandler(hosts *db.HostStore, chConn chdriver.Conn) *ChecksHandler {
	return &ChecksHandler{hosts: hosts, ch: chConn}
}

// GET /api/v1/checks/results
func (h *ChecksHandler) Results(c *fiber.Ctx) error {
	if h.ch == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(errResp("DEGRADED", "checks unavailable"))
	}

	hostFilter := c.Query("host_id")
	results, err := ch.QueryChecksLatest(c.Context(), h.ch, hostFilter)
	if err != nil {
		slog.Error("query checks", "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", err.Error()))
	}
	if results == nil {
		results = []models.CheckResult{}
	}
	return c.JSON(fiber.Map{"results": results})
}

// GET /api/v1/checks/history?host_id=&check_name=&limit=
func (h *ChecksHandler) History(c *fiber.Ctx) error {
	if h.ch == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(errResp("DEGRADED", "checks unavailable"))
	}

	hostID := c.Query("host_id")
	checkName := c.Query("check_name")
	limit := c.QueryInt("limit", 100)

	results, err := ch.QueryChecksHistory(c.Context(), h.ch, hostID, checkName, limit)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", err.Error()))
	}
	if results == nil {
		results = []models.CheckResult{}
	}
	return c.JSON(fiber.Map{"results": results})
}

// IngestChecks handles POST /api/v1/ingest/checks (called by agents)
func (h *ChecksHandler) IngestChecks(c *fiber.Ctx) error {
	if h.ch == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(errResp("DEGRADED", "checks unavailable"))
	}

	hostID, _ := c.Locals("host_id").(string)

	var batch models.CheckIngestBatch
	if err := c.BodyParser(&batch); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "invalid JSON"))
	}
	if len(batch.Checks) == 0 {
		return c.SendStatus(fiber.StatusNoContent)
	}

	if err := ch.InsertChecks(c.Context(), h.ch, hostID, batch.Checks); err != nil {
		slog.Error("insert checks", "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", "ingest failed"))
	}
	return c.SendStatus(fiber.StatusNoContent)
}
