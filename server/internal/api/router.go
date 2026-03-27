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

	// ── Query routes (JWT auth) ────────────────────────────────────────────────
	app.Get("/api/v1/logs/search", mw.RequireJWT, logsHandler.Search)
	app.Get("/api/v1/logs/stream", mw.RequireJWT, logsHandler.Stream)
	app.Get("/api/v1/hosts", mw.RequireJWT, logsHandler.ListHosts)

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
