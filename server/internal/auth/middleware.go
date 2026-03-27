package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Middleware struct {
	jwt *JWTService
	db  *pgxpool.Pool
}

func NewMiddleware(jwt *JWTService, db *pgxpool.Pool) *Middleware {
	return &Middleware{jwt: jwt, db: db}
}

// RequireJWT validates a user JWT access token.
// Also accepts token via ?token= query param (needed for EventSource / SSE).
func (m *Middleware) RequireJWT(c *fiber.Ctx) error {
	token := extractBearer(c)
	if token == "" {
		token = c.Query("token") // SSE fallback
	}
	if token == "" {
		return respondUnauthorized(c, "missing token")
	}
	claims, err := m.jwt.VerifyToken(token)
	if err != nil {
		if err == ErrExpiredToken {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": fiber.Map{"code": "TOKEN_EXPIRED", "message": "token expired", "expired": true},
			})
		}
		return respondUnauthorized(c, "invalid token")
	}
	if claims.Type != "access" {
		return respondUnauthorized(c, "invalid token type")
	}
	c.Locals("user_id", claims.UserID)
	c.Locals("role", claims.Role)
	return c.Next()
}

// RequireRole checks that the authenticated user has one of the given roles.
func (m *Middleware) RequireRole(roles ...string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		role, _ := c.Locals("role").(string)
		for _, r := range roles {
			if role == r {
				return c.Next()
			}
		}
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": fiber.Map{"code": "FORBIDDEN", "message": "insufficient permissions"},
		})
	}
}

// RequireAgentToken validates a token against hashed agent tokens in the DB.
// Sets host_id in locals on success.
func (m *Middleware) RequireAgentToken(c *fiber.Ctx) error {
	token := extractBearer(c)
	if token == "" {
		return respondUnauthorized(c, "missing agent token")
	}
	hash := hashToken(token)

	var hostID, hostName string
	err := m.db.QueryRow(context.Background(),
		`SELECT id, name FROM hosts WHERE token_hash = $1 AND disabled = FALSE`, hash,
	).Scan(&hostID, &hostName)

	if err != nil {
		if err == pgx.ErrNoRows {
			slog.Warn("agent token not found in DB",
				"token_prefix", safePrefix(token),
				"hash_prefix", hash[:12],
				"path", c.Path(),
			)
		} else {
			slog.Error("agent token DB lookup failed",
				"err", err,
				"path", c.Path(),
			)
		}
		return respondUnauthorized(c, "invalid agent token")
	}

	c.Locals("host_id", hostID)
	c.Locals("host_name", hostName)
	return c.Next()
}

func extractBearer(c *fiber.Ctx) string {
	h := c.Get("Authorization")
	if h == "" {
		return ""
	}
	parts := strings.SplitN(h, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func respondUnauthorized(c *fiber.Ctx, msg string) error {
	return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
		"error": fiber.Map{"code": "UNAUTHORIZED", "message": msg},
	})
}

// safePrefix shows only the first 8 chars of a token for safe logging.
func safePrefix(s string) string {
	if len(s) <= 8 {
		return s
	}
	return s[:8] + "..."
}
