package api

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/logwatch/server/internal/ch"
	"github.com/logwatch/server/internal/db"
	"github.com/logwatch/server/internal/models"
	"github.com/redis/go-redis/v9"

	chdriver "github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

type IngestHandler struct {
	hosts *db.HostStore
	ch    chdriver.Conn
	redis *redis.Client
}

func NewIngestHandler(hosts *db.HostStore, chConn chdriver.Conn, rdb *redis.Client) *IngestHandler {
	return &IngestHandler{hosts: hosts, ch: chConn, redis: rdb}
}

func (h *IngestHandler) Register(c *fiber.Ctx) error {
	var req models.RegisterAgentRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "invalid JSON"))
	}
	if req.Name == "" || req.Token == "" {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "name and token required"))
	}

	ip := c.IP()
	hostID, err := h.hosts.Register(c.Context(), req.Name, req.Token, req.Tags, ip)
	if err != nil {
		slog.Error("register host", "name", req.Name, "ip", ip, "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", "registration failed"))
	}

	return c.Status(fiber.StatusCreated).JSON(models.RegisterAgentResponse{HostID: hostID})
}

func (h *IngestHandler) Heartbeat(c *fiber.Ctx) error {
	hostID, _ := c.Locals("host_id").(string)
	if err := h.hosts.Heartbeat(c.Context(), hostID); err != nil {
		slog.Error("heartbeat", "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", "heartbeat failed"))
	}
	return c.SendStatus(fiber.StatusOK)
}

func (h *IngestHandler) IngestLogs(c *fiber.Ctx) error {
	if h.ch == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(errResp("DEGRADED", "log storage unavailable"))
	}

	hostID, _ := c.Locals("host_id").(string)
	hostName, _ := c.Locals("host_name").(string)

	var batch models.IngestBatch
	if err := c.BodyParser(&batch); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "invalid JSON"))
	}
	if len(batch.Batch) == 0 {
		return c.SendStatus(fiber.StatusNoContent)
	}
	if len(batch.Batch) > 10000 {
		return c.Status(fiber.StatusRequestEntityTooLarge).JSON(errResp("TOO_LARGE", "batch exceeds 10000 entries"))
	}

	if err := ch.InsertLogs(c.Context(), h.ch, hostID, hostName, batch.Batch); err != nil {
		slog.Error("insert logs to clickhouse", "err", err)
		// Fallback: push to Redis queue
		if h.redis != nil {
			h.pushFallback(batch)
		}
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", "ingest failed"))
	}

	return c.SendStatus(fiber.StatusNoContent)
}

func (h *IngestHandler) pushFallback(batch models.IngestBatch) {
	data, err := json.Marshal(batch)
	if err != nil {
		return
	}
	h.redis.LPush(context.Background(), "ingest:fallback", data)
}

func (h *IngestHandler) IngestMetrics(c *fiber.Ctx) error {
	if h.ch == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(errResp("DEGRADED", "metrics storage unavailable"))
	}

	hostID, _ := c.Locals("host_id").(string)
	hostName, _ := c.Locals("host_name").(string)

	var batch models.MetricIngestBatch
	if err := c.BodyParser(&batch); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "invalid JSON"))
	}
	if len(batch.Metrics) == 0 {
		return c.SendStatus(fiber.StatusNoContent)
	}

	if err := ch.InsertMetrics(c.Context(), h.ch, hostID, hostName, batch.Metrics); err != nil {
		slog.Error("insert metrics to clickhouse", "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", "ingest failed"))
	}
	return c.SendStatus(fiber.StatusNoContent)
}
