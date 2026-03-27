package api

import (
	"io/fs"
	"net/http"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/filesystem"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/logwatch/server/internal/auth"
)

func NewApp(
	authHandler *AuthHandler,
	ingestHandler *IngestHandler,
	logsHandler *LogsHandler,
	metricsHandler *MetricsHandler,
	checksHandler *ChecksHandler,
	alertsHandler *AlertsHandler,
	mw *auth.Middleware,
	frontendFS fs.FS,
	baseURL string,
) *fiber.App {
	app := fiber.New(fiber.Config{
		BodyLimit:             10 * 1024 * 1024,
		DisableStartupMessage: false,
	})

	app.Use(recover.New())
	app.Use(logger.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins:     baseURL,
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization",
		AllowMethods:     "GET, POST, PUT, DELETE, OPTIONS",
		AllowCredentials: true,
	}))
	app.Use(func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("X-XSS-Protection", "1; mode=block")
		c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		return c.Next()
	})

	// ── Auth (public) ──────────────────────────────────────────────────────────
	app.Post("/api/v1/auth/login", authHandler.Login)
	app.Post("/api/v1/auth/refresh", authHandler.Refresh)

	// ── Agent routes (agent-token auth) ───────────────────────────────────────
	// Registration is public — the agent supplies its own pre-shared token.
	app.Post("/api/v1/agent/register", ingestHandler.Register)

	// Middleware is applied per-route to avoid conflicting with JWT routes that
	// share the same /api/v1 prefix.
	app.Get("/api/v1/agent/heartbeat", mw.RequireAgentToken, ingestHandler.Heartbeat)
	app.Post("/api/v1/ingest/logs", mw.RequireAgentToken, ingestHandler.IngestLogs)
	app.Post("/api/v1/ingest/metrics", mw.RequireAgentToken, ingestHandler.IngestMetrics)
	app.Post("/api/v1/ingest/checks", mw.RequireAgentToken, checksHandler.IngestChecks)

	// ── Query routes (JWT auth) ────────────────────────────────────────────────
	app.Get("/api/v1/logs/search", mw.RequireJWT, logsHandler.Search)
	app.Get("/api/v1/logs/stream", mw.RequireJWT, logsHandler.Stream)
	app.Get("/api/v1/hosts", mw.RequireJWT, logsHandler.ListHosts)

	// ── Metrics ───────────────────────────────────────────────────────────────
	app.Get("/api/v1/metrics/query", mw.RequireJWT, metricsHandler.Query)
	app.Get("/api/v1/metrics/range", mw.RequireJWT, metricsHandler.Range)

	// ── Checks ───────────────────────────────────────────────────────────────
	app.Get("/api/v1/checks/results", mw.RequireJWT, checksHandler.Results)
	app.Get("/api/v1/checks/history", mw.RequireJWT, checksHandler.History)

	// ── Alerts ───────────────────────────────────────────────────────────────
	app.Get("/api/v1/alerts", mw.RequireJWT, alertsHandler.ListAlerts)
	app.Get("/api/v1/alerts/rules", mw.RequireJWT, alertsHandler.ListRules)
	app.Post("/api/v1/alerts/rules", mw.RequireJWT, alertsHandler.CreateRule)
	app.Put("/api/v1/alerts/rules/:id", mw.RequireJWT, alertsHandler.UpdateRule)
	app.Delete("/api/v1/alerts/rules/:id", mw.RequireJWT, alertsHandler.DeleteRule)
	app.Put("/api/v1/alerts/rules/:id/channels", mw.RequireJWT, alertsHandler.SetRuleChannels)
	app.Get("/api/v1/alerts/channels", mw.RequireJWT, alertsHandler.ListChannels)
	app.Post("/api/v1/alerts/channels", mw.RequireJWT, alertsHandler.CreateChannel)
	app.Delete("/api/v1/alerts/channels/:id", mw.RequireJWT, alertsHandler.DeleteChannel)

	// ── Frontend (SPA) ────────────────────────────────────────────────────────
	if frontendFS != nil {
		app.Use("/", filesystem.New(filesystem.Config{
			Root:         http.FS(frontendFS),
			Browse:       false,
			Index:        "index.html",
			NotFoundFile: "index.html",
		}))
	}

	return app
}
