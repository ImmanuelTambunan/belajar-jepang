package routes

import (
	"time"

	"belajar-jepang-api/controllers"
	"belajar-jepang-api/middleware"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
)

// SetupRoutes registers all API routes into the Fiber application.
func SetupRoutes(app *fiber.App) {
	api := app.Group("/api")

	// Healthcheck endpoint
	api.Get("/health", controllers.HealthCheck)

	// Characters endpoints
	api.Get("/characters/hiragana", controllers.GetHiraganaCharacters)
	api.Get("/characters/katakana", controllers.GetKatakanaCharacters)
	api.Get("/characters", controllers.GetAllCharacters)
	api.Get("/characters/:id", controllers.GetCharacterDetail)

	// Kanji endpoints (Fase 10.1 JLPT N5)
	api.Get("/kanjis", controllers.GetKanjis)
	api.Get("/kanjis/:id", controllers.GetKanjiDetail)

	// Practical Workplace Vocabulary endpoints (Fase 12: Shigoto Nihongo)
	api.Get("/vocabularies", controllers.GetVocabularies)
	api.Get("/vocabularies/:id", controllers.GetVocabularyDetail)

	// Account endpoints. Register/login are rate limited per IP to slow down password guessing.
	authGroup := api.Group("/auth")
	authLimiter := limiter.New(limiter.Config{
		Max:        10,
		Expiration: time.Minute,
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"status":  "error",
				"message": "Terlalu banyak percobaan, coba lagi sebentar lagi",
			})
		},
	})
	authGroup.Post("/register", authLimiter, controllers.Register)
	authGroup.Post("/login", authLimiter, controllers.Login)
	authGroup.Get("/me", middleware.RequireAuth, controllers.Me)

	// Everything below is personal data: it requires a valid login token
	// and only ever reads or changes the logged-in user's own records.

	// User progress & practice memorization endpoints
	progress := api.Group("/progress", middleware.RequireAuth)
	progress.Get("/summary", controllers.GetProgressSummary)
	progress.Get("/all", controllers.GetAllProgress)
	progress.Post("/sync", controllers.SyncProgress)
	progress.Post("/update", controllers.UpdateProgress)
	progress.Get("/practice-queue", controllers.GetPracticeQueue)
	progress.Post("/reset", controllers.ResetProgressAndAnalytics)

	// XP & daily streak
	gamification := api.Group("/gamification", middleware.RequireAuth)
	gamification.Get("/", controllers.GetGamification)
	gamification.Post("/sync", controllers.SyncGamification)

	// Exam endpoints
	exam := api.Group("/exam", middleware.RequireAuth)
	exam.Post("/submit", controllers.SubmitExam)
	exam.Get("/history", controllers.GetExamHistory)

	// Analytics & Statistics Dashboard endpoints
	analytics := api.Group("/analytics", middleware.RequireAuth)
	analytics.Get("/overview", controllers.GetAnalyticsOverview)
	analytics.Get("/accuracy-by-row", controllers.GetAccuracyByRow)
	analytics.Get("/exam-history", controllers.GetExamHistoryAnalytics)
	analytics.Delete("/reset", controllers.ResetProgressAndAnalytics)
	analytics.Post("/reset", controllers.ResetProgressAndAnalytics)
}
