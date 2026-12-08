package controllers

import (
	"time"

	"belajar-jepang-api/config"
	"belajar-jepang-api/middleware"
	"belajar-jepang-api/models"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// maxXPDeltaPerSync bounds one sync so a bad client cannot add absurd amounts at once.
// A full study day earns a few hundred XP; guest XP uploaded at first login can be larger.
const maxXPDeltaPerSync = 100000

const dateLayout = "2006-01-02"

// SyncGamificationRequest carries XP earned on a device since its last sync and the device's
// view of the streak. XP is sent as a delta so progress made on two devices adds up.
type SyncGamificationRequest struct {
	XPDelta        int64  `json:"xp_delta"`
	DailyStreak    int    `json:"daily_streak"`
	LastActiveDate string `json:"last_active_date"` // learner's local date, YYYY-MM-DD; may be empty
}

func gamificationJSON(c *fiber.Ctx, g models.UserGamification) error {
	return c.JSON(fiber.Map{
		"status": "success",
		"data": fiber.Map{
			"total_xp":         g.TotalXP,
			"daily_streak":     g.DailyStreak,
			"last_active_date": g.LastActiveDate,
		},
	})
}

// GetGamification returns the user's XP and streak.
// GET /api/gamification
func GetGamification(c *fiber.Ctx) error {
	g := models.UserGamification{UserID: middleware.CurrentUserID(c)}
	if err := config.DB.Limit(1).Find(&g, "user_id = ?", g.UserID).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"status": "error", "message": err.Error()})
	}
	return gamificationJSON(c, g)
}

// mergeStreak keeps the streak belonging to the most recent active date.
// On the same date the longer streak wins (two devices active on the same day).
func mergeStreak(g *models.UserGamification, streak int, date string) {
	switch {
	case date > g.LastActiveDate:
		g.LastActiveDate = date
		g.DailyStreak = streak
	case date == g.LastActiveDate && streak > g.DailyStreak:
		g.DailyStreak = streak
	}
}

// SyncGamification adds XP earned on a device and merges its streak, then returns the account state.
// POST /api/gamification/sync
func SyncGamification(c *fiber.Ctx) error {
	var req SyncGamificationRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"status": "error", "message": "Format request tidak valid"})
	}
	if req.XPDelta < 0 || req.XPDelta > maxXPDeltaPerSync {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"status": "error", "message": "xp_delta harus antara 0 dan 100000"})
	}
	if req.DailyStreak < 0 || req.DailyStreak > 100000 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"status": "error", "message": "daily_streak tidak valid"})
	}
	if req.LastActiveDate != "" {
		d, err := time.Parse(dateLayout, req.LastActiveDate)
		// Allow one day ahead of UTC for learners east of UTC.
		if err != nil || d.After(time.Now().UTC().AddDate(0, 0, 1)) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"status": "error", "message": "last_active_date harus berformat YYYY-MM-DD dan tidak di masa depan"})
		}
	}

	userID := middleware.CurrentUserID(c)
	var g models.UserGamification
	err := config.DB.Transaction(func(tx *gorm.DB) error {
		g = models.UserGamification{UserID: userID}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Limit(1).Find(&g, "user_id = ?", userID).Error; err != nil {
			return err
		}
		g.UserID = userID
		g.TotalXP += req.XPDelta
		if req.LastActiveDate != "" {
			mergeStreak(&g, req.DailyStreak, req.LastActiveDate)
		}
		return tx.Save(&g).Error
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"status": "error", "message": "Gagal menyimpan XP: " + err.Error()})
	}
	return gamificationJSON(c, g)
}
