package api

import (
	"github.com/gofiber/fiber/v2"
	"github.com/logwatch/server/internal/auth"
	"github.com/logwatch/server/internal/db"
	"github.com/logwatch/server/internal/models"
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	users *db.UserStore
	jwt   *auth.JWTService
}

func NewAuthHandler(users *db.UserStore, jwt *auth.JWTService) *AuthHandler {
	return &AuthHandler{users: users, jwt: jwt}
}

func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var req models.LoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "invalid JSON"))
	}
	if req.Email == "" || req.Password == "" {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "email and password required"))
	}

	user, passwordHash, err := h.users.GetByEmail(c.Context(), req.Email)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(errResp("UNAUTHORIZED", "invalid credentials"))
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(errResp("UNAUTHORIZED", "invalid credentials"))
	}

	accessToken, err := h.jwt.IssueAccessToken(user.ID, user.Role)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", "token generation failed"))
	}
	refreshToken, err := h.jwt.IssueRefreshToken(user.ID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", "token generation failed"))
	}

	h.users.UpdateLastLogin(c.Context(), user.ID)

	return c.JSON(models.LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		User:         *user,
	})
}

func (h *AuthHandler) Refresh(c *fiber.Ctx) error {
	var req models.RefreshRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(errResp("BAD_REQUEST", "invalid JSON"))
	}

	claims, err := h.jwt.VerifyToken(req.RefreshToken)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(errResp("UNAUTHORIZED", "invalid refresh token"))
	}
	if claims.Type != "refresh" {
		return c.Status(fiber.StatusUnauthorized).JSON(errResp("UNAUTHORIZED", "not a refresh token"))
	}

	user, err := h.users.GetByID(c.Context(), claims.UserID)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(errResp("UNAUTHORIZED", "user not found"))
	}

	accessToken, err := h.jwt.IssueAccessToken(user.ID, user.Role)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(errResp("INTERNAL", "token generation failed"))
	}

	return c.JSON(fiber.Map{"access_token": accessToken})
}

func errResp(code, msg string) fiber.Map {
	return fiber.Map{"error": fiber.Map{"code": code, "message": msg}}
}
