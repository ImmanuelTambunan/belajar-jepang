package models

import "time"

// UserGamification stores a user's XP and daily streak.
// LastActiveDate is the learner's local calendar date (YYYY-MM-DD) of their last activity.
type UserGamification struct {
	UserID         uint      `gorm:"primaryKey;autoIncrement:false;column:user_id" json:"user_id"`
	TotalXP        int64     `gorm:"not null;default:0;column:total_xp" json:"total_xp"`
	DailyStreak    int       `gorm:"not null;default:0;column:daily_streak" json:"daily_streak"`
	LastActiveDate string    `gorm:"size:10;not null;default:'';column:last_active_date" json:"last_active_date"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (UserGamification) TableName() string {
	return "user_gamification"
}
