// Package middleware holds Fiber middlewares shared by the API routes.
package middleware

import (
	"strings"

	"belajar-jepang-api/auth"
	"github.com/gofiber/fiber/v2"
)

// UserIDKey is the c.Locals key holding the authenticated user's ID.
const UserIDKey = "userID"

// RequireAuth rejects requests without a valid "Authorization: Bearer <token>" header.
func RequireAuth(c *fiber.Ctx) error {
	header := c.Get(fiber.HeaderAuthorization)
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return unauthorized(c, "Silakan login terlebih dahulu")
	}

	userID, err := auth.ParseToken(strings.TrimSpace(header[len(prefix):]))
	if err != nil {
		return unauthorized(c, err.Error())
	}

	c.Locals(UserIDKey, userID)
	return c.Next()
}

// CurrentUserID returns the authenticated user's ID (0 if RequireAuth did not run).
func CurrentUserID(c *fiber.Ctx) uint {
	id, _ := c.Locals(UserIDKey).(uint)
	return id
}

func unauthorized(c *fiber.Ctx, message string) error {
	return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
		"status":  "error",
		"message": message,
	})
}
