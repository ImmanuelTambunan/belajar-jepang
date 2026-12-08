package controllers

import (
	"math"

	"belajar-jepang-api/config"
	"belajar-jepang-api/middleware"
	"belajar-jepang-api/models"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// ProgressSummaryResponse holds aggregated statistics of character memorization.
type ProgressSummaryResponse struct {
	TotalCharacters     int64   `json:"total_characters"`
	MemorizedCount      int64   `json:"memorized_count"`
	LearningCount       int64   `json:"learning_count"`
	ActiveLearningCount int64   `json:"active_learning_count"`
	Percentage          float64 `json:"percentage"`
}

// GetProgressSummary returns the count of characters learning vs memorized.
// Accepts optional ?script=hiragana|katakana|all (default: 'hiragana').
// GET /api/progress/summary
func GetProgressSummary(c *fiber.Ctx) error {
	userID := middleware.CurrentUserID(c)
	script := c.Query("script")
	if script == "" {
		script = c.Query("type")
	}
	if script == "" {
		script = "hiragana"
	}

	charQuery := config.DB.Model(&models.Character{})
	if script != "all" {
		charQuery = charQuery.Where("`script_type` = ? OR `type` = ?", script, script)
	}

	var totalCharacters int64
	charQuery.Count(&totalCharacters)
	if totalCharacters == 0 {
		totalCharacters = 107
	}

	memorizedQuery := config.DB.Model(&models.UserCharacterProgress{}).
		Joins("JOIN `characters` ON `characters`.`id` = `user_character_progress`.`character_id`").
		Where("`user_character_progress`.`status` = ?", "memorized").
		Where("`user_character_progress`.`user_id` = ?", userID)
	if script != "all" {
		memorizedQuery = memorizedQuery.Where("`characters`.`script_type` = ? OR `characters`.`type` = ?", script, script)
	}
	var memorizedCount int64
	memorizedQuery.Count(&memorizedCount)

	learningQuery := config.DB.Model(&models.UserCharacterProgress{}).
		Joins("JOIN `characters` ON `characters`.`id` = `user_character_progress`.`character_id`").
		Where("`user_character_progress`.`status` = ?", "learning").
		Where("`user_character_progress`.`user_id` = ?", userID)
	if script != "all" {
		learningQuery = learningQuery.Where("`characters`.`script_type` = ? OR `characters`.`type` = ?", script, script)
	}
	var activeLearningCount int64
	learningQuery.Count(&activeLearningCount)

	learningCount := totalCharacters - memorizedCount
	if learningCount < 0 {
		learningCount = 0
	}

	percentage := 0.0
	if totalCharacters > 0 {
		percentage = math.Round((float64(memorizedCount)/float64(totalCharacters))*10000) / 100
	}

	summary := ProgressSummaryResponse{
		TotalCharacters:     totalCharacters,
		MemorizedCount:      memorizedCount,
		LearningCount:       learningCount,
		ActiveLearningCount: activeLearningCount,
		Percentage:          percentage,
	}

	return c.JSON(fiber.Map{
		"status": "success",
		"script": script,
		"data":   summary,
	})
}

// UpdateProgressRequest defines payload for updating practice progress.
// Kana use character_id (or item_type "kana" + item_id); Kanji and vocabulary use
// item_type "kanji"/"vocab" + item_id.
type UpdateProgressRequest struct {
	CharacterID     uint     `json:"character_id"`
	ItemType        string   `json:"item_type"`
	ItemID          uint     `json:"item_id"`
	Status          string   `json:"status"` // "learning" or "memorized"; empty keeps the current status
	IncrementReview *bool    `json:"increment_review"`
	AccuracyScore   *float64 `json:"accuracy_score"`
}

// UpdateProgress saves or updates progress for a kana character, a Kanji or a vocabulary word.
// POST /api/progress/update
func UpdateProgress(c *fiber.Ctx) error {
	var req UpdateProgressRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"status":  "error",
			"message": "Format request tidak valid: " + err.Error(),
		})
	}

	if !validStatus(req.Status) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"status":  "error",
			"message": "status harus berupa 'learning' atau 'memorized'",
		})
	}

	switch req.ItemType {
	case "", itemTypeKana:
		if req.CharacterID == 0 {
			req.CharacterID = req.ItemID
		}
	case models.ItemTypeKanji, models.ItemTypeVocab:
		return updateStudyProgress(c, req)
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"status":  "error",
			"message": "item_type harus berupa 'kana', 'kanji' atau 'vocab'",
		})
	}

	if req.CharacterID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"status":  "error",
			"message": "character_id wajib diisi",
		})
	}

	// Validate character exists
	var char models.Character
	if err := config.DB.First(&char, req.CharacterID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"status":  "error",
			"message": "Karakter tidak ditemukan dalam database",
		})
	}

	// Find or create this user's progress record
	var progress models.UserCharacterProgress
	err := config.DB.Where(models.UserCharacterProgress{
		UserID:      middleware.CurrentUserID(c),
		CharacterID: req.CharacterID,
	}).Attrs(models.UserCharacterProgress{Status: "learning"}).FirstOrCreate(&progress).Error
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"status":  "error",
			"message": "Gagal menyimpan progres: " + err.Error(),
		})
	}

	applyProgressUpdate(&progress.Status, &progress.ReviewCount, &progress.AccuracyScore, &progress.LastPracticedAt, req)

	if err := config.DB.Save(&progress).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"status":  "error",
			"message": "Gagal memperbarui progres: " + err.Error(),
		})
	}

	return c.JSON(fiber.Map{
		"status":  "success",
		"message": "Progres karakter berhasil diperbarui",
		"data":    progress,
	})
}

// GetPracticeQueue retrieves a prioritized queue of characters for practice.
// Prioritizes "learning" status or unpracticed characters, ordered by review_count ASC.
// Accepts optional ?script=hiragana|katakana|all (default: 'hiragana').
// GET /api/progress/practice-queue
func GetPracticeQueue(c *fiber.Ctx) error {
	userID := middleware.CurrentUserID(c)
	script := c.Query("script")
	if script == "" {
		script = c.Query("type")
	}
	if script == "" {
		script = "hiragana"
	}

	query := config.DB.
		Table("characters").
		Select("characters.*").
		Joins("LEFT JOIN user_character_progress ON user_character_progress.character_id = characters.id AND user_character_progress.user_id = ?", userID).
		Preload("Readings").
		Preload("Strokes", func(db *gorm.DB) *gorm.DB {
			return db.Order("`character_strokes`.`stroke_number` ASC")
		})

	if script != "all" {
		query = query.Where("`characters`.`script_type` = ? OR `characters`.`type` = ?", script, script)
	}

	if row := c.Query("row"); row != "" {
		query = query.Where("`characters`.`row_group` = ?", row)
	}

	if mode := c.Query("mode"); mode == "unmemorized" {
		query = query.Where("`user_character_progress`.`status` IS NULL OR `user_character_progress`.`status` != ?", "memorized")
	}

	// Prioritize: unmemorized/learning first, least reviewed first, then character ID
	query = query.Order("CASE WHEN user_character_progress.status = 'memorized' THEN 1 ELSE 0 END ASC, COALESCE(user_character_progress.review_count, 0) ASC, characters.id ASC")

	limit := c.QueryInt("limit", 15)
	if limit > 0 {
		query = query.Limit(limit)
	}

	var characters []models.Character
	if err := query.Find(&characters).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"status":  "error",
			"message": "Gagal mengambil antrean latihan: " + err.Error(),
		})
	}

	// Fetch progress map for these characters
	progressMap := make(map[uint]models.UserCharacterProgress)
	if len(characters) > 0 {
		var charIDs []uint
		for _, ch := range characters {
			charIDs = append(charIDs, ch.ID)
		}
		var progresses []models.UserCharacterProgress
		config.DB.Where("user_id = ? AND character_id IN ?", userID, charIDs).Find(&progresses)
		for _, p := range progresses {
			progressMap[p.CharacterID] = p
		}
	}

	return c.JSON(fiber.Map{
		"status":   "success",
		"count":    len(characters),
		"data":     characters,
		"progress": progressMap,
	})
}

// ResetProgressAndAnalytics clears the current user's character progress and exam results.
// Other users' data is never touched.
// POST /api/progress/reset
// DELETE /api/analytics/reset
func ResetProgressAndAnalytics(c *fiber.Ctx) error {
	userID := middleware.CurrentUserID(c)
	if userID == 0 {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"status":  "error",
			"message": "Silakan login terlebih dahulu",
		})
	}

	// Execute inside database transaction to ensure atomicity
	err := config.DB.Transaction(func(tx *gorm.DB) error {
		// 1. Delete this user's character progress records
		if err := tx.Where("user_id = ?", userID).Delete(&models.UserCharacterProgress{}).Error; err != nil {
			return err
		}

		// 2. Delete this user's exam results
		if err := tx.Where("user_id = ?", userID).Delete(&models.ExamResult{}).Error; err != nil {
			return err
		}

		// 3. Delete this user's Kanji and vocabulary progress
		if err := tx.Where("user_id = ?", userID).Delete(&models.StudyProgress{}).Error; err != nil {
			return err
		}

		// 4. Reset this user's XP and streak
		if err := tx.Where("user_id = ?", userID).Delete(&models.UserGamification{}).Error; err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"status":  "error",
			"message": "Gagal mereset data progres dan analitik: " + err.Error(),
		})
	}

	return c.JSON(fiber.Map{
		"status":  "ok",
		"message": "Seluruh riwayat dan progres akun ini berhasil direset",
	})
}
