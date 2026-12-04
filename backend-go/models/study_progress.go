package models

import "time"

// Item types stored in StudyProgress. Kana progress lives in UserCharacterProgress.
const (
	ItemTypeKanji = "kanji"
	ItemTypeVocab = "vocab"
)

// StudyProgress tracks a user's memorization state for a Kanji or a vocabulary word.
type StudyProgress struct {
	ID              uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID          uint       `gorm:"uniqueIndex:idx_study_user_item,priority:1;not null;column:user_id" json:"user_id"`
	ItemType        string     `gorm:"uniqueIndex:idx_study_user_item,priority:2;size:10;not null;column:item_type" json:"item_type"`
	ItemID          uint       `gorm:"uniqueIndex:idx_study_user_item,priority:3;not null;column:item_id" json:"item_id"`
	Status          string     `gorm:"size:20;not null;default:'learning';column:status" json:"status"`
	ReviewCount     int        `gorm:"not null;default:0;column:review_count" json:"review_count"`
	AccuracyScore   *float64   `gorm:"column:accuracy_score" json:"accuracy_score,omitempty"`
	LastPracticedAt *time.Time `gorm:"column:last_practiced_at" json:"last_practiced_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (StudyProgress) TableName() string {
	return "user_study_progress"
}
