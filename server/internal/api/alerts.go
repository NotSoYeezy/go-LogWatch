package api

import (
	"encoding/json"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/logwatch/server/internal/db"
	"github.com/logwatch/server/internal/models"
)

type AlertsHandler struct {
	alerts *db.AlertStore
}

func NewAlertsHandler(alerts *db.AlertStore) *AlertsHandler {
	return &AlertsHandler{alerts: alerts}
}

// ── Alert Rules ───────────────────────────────────────────────────────────────

// GET /api/v1/alerts/rules
func (h *AlertsHandler) ListRules(c *fiber.Ctx) error {
	rules, err := h.alerts.ListRules(c.Context())
	if err != nil {
		slog.Error("list alert rules", "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", err.Error()))
	}
	if rules == nil {
		rules = []models.AlertRule{}
	}
	return c.JSON(fiber.Map{"rules": rules})
}

// POST /api/v1/alerts/rules
func (h *AlertsHandler) CreateRule(c *fiber.Ctx) error {
	var rule models.AlertRule
	if err := c.BodyParser(&rule); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "invalid JSON"))
	}
	if rule.Name == "" || rule.Type == "" {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "name and type required"))
	}
	if rule.Config == nil {
		rule.Config = json.RawMessage(`{}`)
	}
	if rule.Severity == "" {
		rule.Severity = "warning"
	}
	if rule.CooldownS == 0 {
		rule.CooldownS = 900
	}
	rule.Enabled = true

	id, err := h.alerts.CreateRule(c.Context(), &rule)
	if err != nil {
		slog.Error("create alert rule", "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", err.Error()))
	}
	rule.ID = id
	return c.Status(fiber.StatusCreated).JSON(rule)
}

// PUT /api/v1/alerts/rules/:id
func (h *AlertsHandler) UpdateRule(c *fiber.Ctx) error {
	id := c.Params("id")
	existing, err := h.alerts.GetRule(c.Context(), id)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(errResp("NOT_FOUND", "rule not found"))
	}

	var update models.AlertRule
	if err := c.BodyParser(&update); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "invalid JSON"))
	}
	update.ID = existing.ID
	if update.Name == "" {
		update.Name = existing.Name
	}
	if update.Config == nil {
		update.Config = existing.Config
	}
	if update.Severity == "" {
		update.Severity = existing.Severity
	}
	if update.CooldownS == 0 {
		update.CooldownS = existing.CooldownS
	}

	if err := h.alerts.UpdateRule(c.Context(), &update); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", err.Error()))
	}
	return c.JSON(update)
}

// DELETE /api/v1/alerts/rules/:id
func (h *AlertsHandler) DeleteRule(c *fiber.Ctx) error {
	id := c.Params("id")
	if err := h.alerts.DeleteRule(c.Context(), id); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", err.Error()))
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// ── Active Alerts ─────────────────────────────────────────────────────────────

// GET /api/v1/alerts?status=firing|resolved
func (h *AlertsHandler) ListAlerts(c *fiber.Ctx) error {
	status := c.Query("status", "firing")
	if status == "all" {
		status = ""
	}
	alerts, err := h.alerts.ListAlerts(c.Context(), status)
	if err != nil {
		slog.Error("list alerts", "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", err.Error()))
	}
	if alerts == nil {
		alerts = []models.Alert{}
	}
	return c.JSON(fiber.Map{"alerts": alerts})
}

// ── Notification Channels ─────────────────────────────────────────────────────

// GET /api/v1/alerts/channels
func (h *AlertsHandler) ListChannels(c *fiber.Ctx) error {
	channels, err := h.alerts.ListChannels(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", err.Error()))
	}
	if channels == nil {
		channels = []models.NotificationChannel{}
	}
	return c.JSON(fiber.Map{"channels": channels})
}

// POST /api/v1/alerts/channels
func (h *AlertsHandler) CreateChannel(c *fiber.Ctx) error {
	var channel models.NotificationChannel
	if err := c.BodyParser(&channel); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "invalid JSON"))
	}
	if channel.Name == "" || channel.Type == "" {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "name and type required"))
	}
	if channel.Config == nil {
		channel.Config = json.RawMessage(`{}`)
	}
	channel.Enabled = true

	id, err := h.alerts.CreateChannel(c.Context(), &channel)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", err.Error()))
	}
	channel.ID = id
	return c.Status(fiber.StatusCreated).JSON(channel)
}

// DELETE /api/v1/alerts/channels/:id
func (h *AlertsHandler) DeleteChannel(c *fiber.Ctx) error {
	id := c.Params("id")
	if err := h.alerts.DeleteChannel(c.Context(), id); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", err.Error()))
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// PUT /api/v1/alerts/rules/:id/channels — set channel list for a rule
func (h *AlertsHandler) SetRuleChannels(c *fiber.Ctx) error {
	id := c.Params("id")
	var body struct {
		ChannelIDs []string `json:"channel_ids"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "invalid JSON"))
	}
	if err := h.alerts.SetRuleChannels(c.Context(), id, body.ChannelIDs); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", err.Error()))
	}
	return c.SendStatus(fiber.StatusNoContent)
}
