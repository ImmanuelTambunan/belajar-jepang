package controllers

import (
	"time"

	"belajar-jepang-api/config"
	"belajar-jepang-api/middleware"
	"belajar-jepang-api/models"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// Item types accepted by the progress endpoints. "kana" is stored in user_character_progress,
// "kanji" and "vocab" in user_study_progress.
const itemTypeKana = "kana"

// maxSyncItems caps one sync request (214 kana + 103 kanji + 30 vocab today, with room to grow).
const maxSyncItems = 2000

// ProgressItem is one learner progress record, independent of where it is stored.
type ProgressItem struct {
	ItemType        string     `json:"item_type"` // "kana", "kanji" or "vocab"
	ItemID          uint       `json:"item_id"`   // character id, kanji id or vocabulary id
	Status          string     `json:"status"`    // "learning" or "memorized"
	ReviewCount     int        `json:"review_count"`
	AccuracyScore   *float64   `json:"accuracy_score"`
	LastPracticedAt *time.Time `json:"last_practiced_at"`
}

// progressFields points at the mutable columns shared by both progress tables.
type progressFields struct {
	Status          *string
	ReviewCount     *int
	AccuracyScore   **float64
	LastPracticedAt **time.Time
}

// mergeProgress folds an incoming record into a stored one: the review count never goes down,
// and status/accuracy come from whichever side was practiced most recently.
func mergeProgress(dst progressFields, in ProgressItem, isNew bool) {
	if in.ReviewCount > *dst.ReviewCount {
		*dst.ReviewCount = in.ReviewCount
	}
	incomingIsNewer := isNew || *dst.LastPracticedAt == nil ||
		(in.LastPracticedAt != nil && in.LastPracticedAt.After(**dst.LastPracticedAt))
	if !incomingIsNewer {
		return
	}
	if in.Status != "" {
		*dst.Status = in.Status
	}
	if in.AccuracyScore != nil {
		*dst.AccuracyScore = in.AccuracyScore
	}
	if in.LastPracticedAt != nil {
		t := in.LastPracticedAt.UTC()
		*dst.LastPracticedAt = &t
	}
}

func validStatus(s string) bool {
	return s == "" || s == "learning" || s == "memorized"
}

// existingIDs returns which of the given IDs exist in the table behind model.
func existingIDs(db *gorm.DB, model interface{}, ids []uint) (map[uint]bool, error) {
	found := make(map[uint]bool, len(ids))
	if len(ids) == 0 {
		return found, nil
	}
	var rows []uint
	if err := db.Model(model).Where("id IN ?", ids).Pluck("id", &rows).Error; err != nil {
		return nil, err
	}
	for _, id := range rows {
		found[id] = true
	}
	return found, nil
}

func itemTableModel(itemType string) interface{} {
	switch itemType {
	case itemTypeKana:
		return &models.Character{}
	case models.ItemTypeKanji:
		return &models.Kanji{}
	case models.ItemTypeVocab:
		return &models.Vocabulary{}
	}
	return nil
}

// upsertProgressItem merges one item into the user's stored progress (inside tx).
func upsertProgressItem(tx *gorm.DB, userID uint, item ProgressItem) error {
	if item.ItemType == itemTypeKana {
		var p models.UserCharacterProgress
		res := tx.Where("user_id = ? AND character_id = ?", userID, item.ItemID).Limit(1).Find(&p)
		if res.Error != nil {
			return res.Error
		}
		isNew := res.RowsAffected == 0
		if isNew {
			p = models.UserCharacterProgress{UserID: userID, CharacterID: item.ItemID, Status: "learning"}
		}
		mergeProgress(progressFields{&p.Status, &p.ReviewCount, &p.AccuracyScore, &p.LastPracticedAt}, item, isNew)
		return tx.Save(&p).Error
	}

	var p models.StudyProgress
	res := tx.Where("user_id = ? AND item_type = ? AND item_id = ?", userID, item.ItemType, item.ItemID).Limit(1).Find(&p)
	if res.Error != nil {
		return res.Error
	}
	isNew := res.RowsAffected == 0
	if isNew {
		p = models.StudyProgress{UserID: userID, ItemType: item.ItemType, ItemID: item.ItemID, Status: "learning"}
	}
	mergeProgress(progressFields{&p.Status, &p.ReviewCount, &p.AccuracyScore, &p.LastPracticedAt}, item, isNew)
	return tx.Save(&p).Error
}

// loadAllProgress returns every progress record of the user, kana first.
func loadAllProgress(db *gorm.DB, userID uint) ([]ProgressItem, error) {
	var kana []models.UserCharacterProgress
	if err := db.Where("user_id = ?", userID).Order("character_id ASC").Find(&kana).Error; err != nil {
		return nil, err
	}
	var study []models.StudyProgress
	if err := db.Where("user_id = ?", userID).Order("item_type ASC, item_id ASC").Find(&study).Error; err != nil {
		return nil, err
	}

	items := make([]ProgressItem, 0, len(kana)+len(study))
	for _, p := range kana {
		items = append(items, ProgressItem{itemTypeKana, p.CharacterID, p.Status, p.ReviewCount, p.AccuracyScore, p.LastPracticedAt})
	}
	for _, p := range study {
		items = append(items, ProgressItem{p.ItemType, p.ItemID, p.Status, p.ReviewCount, p.AccuracyScore, p.LastPracticedAt})
	}
	return items, nil
}

// GetAllProgress returns all of the user's kana, kanji and vocabulary progress.
// GET /api/progress/all
func GetAllProgress(c *fiber.Ctx) error {
	items, err := loadAllProgress(config.DB, middleware.CurrentUserID(c))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"status":  "error",
			"message": "Gagal mengambil progres: " + err.Error(),
		})
	}
	return c.JSON(fiber.Map{"status": "success", "count": len(items), "data": items})
}

// SyncProgressRequest carries progress recorded on a device (e.g. while offline).
type SyncProgressRequest struct {
	Items []ProgressItem `json:"items"`
}

// SyncProgress merges the device's progress into the account and returns the merged result.
// Unknown items are skipped and counted, never stored.
// POST /api/progress/sync
func SyncProgress(c *fiber.Ctx) error {
	var req SyncProgressRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"status":  "error",
			"message": "Format request tidak valid: " + err.Error(),
		})
	}
	if len(req.Items) > maxSyncItems {
		return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{
			"status":  "error",
			"message": "Terlalu banyak item dalam satu sinkronisasi",
		})
	}

	// Look up which referenced items really exist, per type.
	idsByType := map[string][]uint{}
	for _, it := range req.Items {
		if itemTableModel(it.ItemType) != nil && it.ItemID != 0 {
			idsByType[it.ItemType] = append(idsByType[it.ItemType], it.ItemID)
		}
	}
	valid := map[string]map[uint]bool{}
	for itemType, ids := range idsByType {
		found, err := existingIDs(config.DB, itemTableModel(itemType), ids)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"status": "error", "message": err.Error()})
		}
		valid[itemType] = found
	}

	userID := middleware.CurrentUserID(c)
	applied, skipped := 0, 0
	err := config.DB.Transaction(func(tx *gorm.DB) error {
		for _, it := range req.Items {
			if !valid[it.ItemType][it.ItemID] || !validStatus(it.Status) || it.ReviewCount < 0 {
				skipped++
				continue
			}
			if err := upsertProgressItem(tx, userID, it); err != nil {
				return err
			}
			applied++
		}
		return nil
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"status":  "error",
			"message": "Gagal menyinkronkan progres: " + err.Error(),
		})
	}

	items, err := loadAllProgress(config.DB, userID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"status": "error", "message": err.Error()})
	}
	return c.JSON(fiber.Map{
		"status":  "success",
		"applied": applied,
		"skipped": skipped,
		"count":   len(items),
		"data":    items,
	})
}

// updateStudyProgress handles POST /api/progress/update for kanji and vocabulary items.
func updateStudyProgress(c *fiber.Ctx, req UpdateProgressRequest) error {
	if req.ItemID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"status": "error", "message": "item_id wajib diisi"})
	}
	found, err := existingIDs(config.DB, itemTableModel(req.ItemType), []uint{req.ItemID})
	if err != nil || !found[req.ItemID] {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"status": "error", "message": "Item tidak ditemukan dalam database"})
	}

	userID := middleware.CurrentUserID(c)
	var p models.StudyProgress
	err = config.DB.Where(models.StudyProgress{UserID: userID, ItemType: req.ItemType, ItemID: req.ItemID}).
		Attrs(models.StudyProgress{Status: "learning"}).
		FirstOrCreate(&p).Error
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"status": "error", "message": "Gagal menyimpan progres: " + err.Error()})
	}

	applyProgressUpdate(&p.Status, &p.ReviewCount, &p.AccuracyScore, &p.LastPracticedAt, req)
	if err := config.DB.Save(&p).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"status": "error", "message": "Gagal memperbarui progres: " + err.Error()})
	}
	return c.JSON(fiber.Map{"status": "success", "message": "Progres berhasil diperbarui", "data": p})
}

// applyProgressUpdate applies one practice action to a progress record.
// An update that carries only an accuracy score keeps the current status.
func applyProgressUpdate(status *string, reviewCount *int, accuracy **float64, last **time.Time, req UpdateProgressRequest) {
	if req.Status != "" {
		*status = req.Status
	}
	if req.IncrementReview == nil || *req.IncrementReview {
		*reviewCount++
	}
	if req.AccuracyScore != nil {
		*accuracy = req.AccuracyScore
	}
	now := time.Now()
	*last = &now
}
