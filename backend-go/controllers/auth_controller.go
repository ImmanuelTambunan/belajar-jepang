package controllers

import (
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"

	"belajar-jepang-api/auth"
	"belajar-jepang-api/config"
	"belajar-jepang-api/middleware"
	"belajar-jepang-api/models"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

const (
	minPasswordLength = 8
	maxPasswordBytes  = 72 // bcrypt ignores anything past 72 bytes
)

// RegisterRequest is the payload for creating an account.
type RegisterRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginRequest is the payload for signing in.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func authError(c *fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(fiber.Map{"status": "error", "message": message})
}

func tokenResponse(c *fiber.Ctx, status int, user models.User) error {
	token, expiresAt, err := auth.GenerateToken(user.ID)
	if err != nil {
		return authError(c, fiber.StatusInternalServerError, "Gagal membuat token login")
	}
	return c.Status(status).JSON(fiber.Map{
		"status": "success",
		"data": fiber.Map{
			"token":      token,
			"expires_at": expiresAt,
			"user":       user,
		},
	})
}

// Register creates a new account and returns an access token.
// The very first account also takes over progress saved before accounts existed (user_id = 0).
// POST /api/auth/register
func Register(c *fiber.Ctx) error {
	var req RegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return authError(c, fiber.StatusBadRequest, "Format request tidak valid")
	}

	name := strings.TrimSpace(req.Name)
	email := normalizeEmail(req.Email)

	if name == "" || utf8.RuneCountInString(name) > 100 {
		return authError(c, fiber.StatusBadRequest, "Nama wajib diisi (maksimal 100 karakter)")
	}
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 191 {
		return authError(c, fiber.StatusBadRequest, "Format email tidak valid")
	}
	if utf8.RuneCountInString(req.Password) < minPasswordLength || len(req.Password) > maxPasswordBytes {
		return authError(c, fiber.StatusBadRequest, "Password minimal 8 karakter dan maksimal 72 byte")
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		return authError(c, fiber.StatusInternalServerError, "Gagal memproses password")
	}

	user := models.User{Name: name, Email: email, PasswordHash: hash}
	err = config.DB.Transaction(func(tx *gorm.DB) error {
		var existing int64
		if err := tx.Model(&models.User{}).Where("email = ?", email).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return errEmailTaken
		}

		var userCount int64
		if err := tx.Model(&models.User{}).Count(&userCount).Error; err != nil {
			return err
		}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}

		// First account claims legacy single-user data recorded before login existed.
		if userCount == 0 {
			if err := tx.Model(&models.UserCharacterProgress{}).Where("user_id = ?", 0).
				Update("user_id", user.ID).Error; err != nil {
				return err
			}
			if err := tx.Model(&models.ExamResult{}).Where("user_id = ?", 0).
				Update("user_id", user.ID).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, errEmailTaken) {
		return authError(c, fiber.StatusConflict, "Email sudah terdaftar")
	}
	if err != nil {
		return authError(c, fiber.StatusInternalServerError, "Gagal membuat akun")
	}

	return tokenResponse(c, fiber.StatusCreated, user)
}

var errEmailTaken = errors.New("email already registered")

// Login checks credentials and returns an access token.
// POST /api/auth/login
func Login(c *fiber.Ctx) error {
	var req LoginRequest
	if err := c.BodyParser(&req); err != nil {
		return authError(c, fiber.StatusBadRequest, "Format request tidak valid")
	}

	var user models.User
	err := config.DB.Where("email = ?", normalizeEmail(req.Email)).First(&user).Error
	if err != nil || len(req.Password) > maxPasswordBytes || !auth.CheckPassword(user.PasswordHash, req.Password) {
		return authError(c, fiber.StatusUnauthorized, "Email atau password salah")
	}

	return tokenResponse(c, fiber.StatusOK, user)
}

// Me returns the account behind the current token.
// GET /api/auth/me
func Me(c *fiber.Ctx) error {
	var user models.User
	if err := config.DB.First(&user, middleware.CurrentUserID(c)).Error; err != nil {
		return authError(c, fiber.StatusUnauthorized, "Akun tidak ditemukan, silakan login ulang")
	}
	return c.JSON(fiber.Map{"status": "success", "data": user})
}
