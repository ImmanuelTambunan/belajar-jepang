package controllers_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"belajar-jepang-api/config"
	"belajar-jepang-api/models"
	"belajar-jepang-api/routes"
	"github.com/glebarez/sqlite"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// newTestApp wires the real routes to a fresh in-memory SQLite database.
func newTestApp(t *testing.T) *fiber.App {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1) // one connection keeps the in-memory DB alive and shared
	if err := db.AutoMigrate(&models.User{}, &models.Character{}, &models.CharacterReading{},
		&models.CharacterStroke{}, &models.UserCharacterProgress{}, &models.ExamResult{},
		&models.Kanji{}, &models.Vocabulary{}, &models.StudyProgress{}, &models.UserGamification{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	jlpt := "N5"
	for i, sym := range []string{"あ", "い", "う"} {
		db.Create(&models.Character{ID: uint(i + 1), Symbol: sym, Character: sym, ScriptType: "hiragana",
			Type: "hiragana", Category: "gojuon", RowGroup: "vowel", StrokeCount: 1, StrokesCount: 1, JlptLevel: &jlpt})
	}
	for i, k := range []string{"一", "二"} {
		db.Create(&models.Kanji{ID: uint(i + 1), Character: k, JlptLevel: "N5", StrokeCount: i + 1, Onyomi: "-",
			Kunyomi: "-", MeaningID: "-", MeaningEN: "-", Category: "numbers", SvgStrokes: "[]"})
	}
	db.Create(&models.Vocabulary{ID: 1, Word: "安全", Reading: "あんぜん", Romaji: "anzen", MeaningID: "keselamatan",
		MeaningEN: "safety", Category: "Keselamatan Kerja (Anzen)", JlptLevel: "N5", ExampleJP: "-", ExampleID: "-"})
	config.DB = db

	app := fiber.New()
	routes.SetupRoutes(app)
	return app
}

func call(t *testing.T, app *fiber.App, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func register(t *testing.T, app *fiber.App, name, email string) string {
	t.Helper()
	status, out := call(t, app, http.MethodPost, "/api/auth/register", "",
		map[string]string{"name": name, "email": email, "password": "rahasia123"})
	if status != http.StatusCreated {
		t.Fatalf("register %s: status %d, body %v", email, status, out)
	}
	return out["data"].(map[string]any)["token"].(string)
}

func memorizedCount(t *testing.T, app *fiber.App, token string) float64 {
	t.Helper()
	status, out := call(t, app, http.MethodGet, "/api/progress/summary?script=hiragana", token, nil)
	if status != http.StatusOK {
		t.Fatalf("summary: status %d, body %v", status, out)
	}
	return out["data"].(map[string]any)["memorized_count"].(float64)
}

func TestRegisterLoginAndMe(t *testing.T) {
	app := newTestApp(t)
	register(t, app, "Budi", "Budi@Example.com")

	if status, _ := call(t, app, http.MethodPost, "/api/auth/register", "",
		map[string]string{"name": "Budi 2", "email": "budi@example.com", "password": "rahasia123"}); status != http.StatusConflict {
		t.Errorf("duplicate email: want 409, got %d", status)
	}
	if status, _ := call(t, app, http.MethodPost, "/api/auth/register", "",
		map[string]string{"name": "X", "email": "x@example.com", "password": "pendek"}); status != http.StatusBadRequest {
		t.Errorf("short password: want 400, got %d", status)
	}
	if status, _ := call(t, app, http.MethodPost, "/api/auth/login", "",
		map[string]string{"email": "budi@example.com", "password": "salah-password"}); status != http.StatusUnauthorized {
		t.Errorf("wrong password: want 401, got %d", status)
	}

	status, out := call(t, app, http.MethodPost, "/api/auth/login", "",
		map[string]string{"email": "BUDI@example.com", "password": "rahasia123"})
	if status != http.StatusOK {
		t.Fatalf("login: want 200, got %d (%v)", status, out)
	}
	data := out["data"].(map[string]any)
	if _, leaked := data["user"].(map[string]any)["password_hash"]; leaked {
		t.Error("password hash must never be returned")
	}

	status, out = call(t, app, http.MethodGet, "/api/auth/me", data["token"].(string), nil)
	if status != http.StatusOK || out["data"].(map[string]any)["email"] != "budi@example.com" {
		t.Errorf("me: status %d, body %v", status, out)
	}
}

func TestPersonalEndpointsRequireLogin(t *testing.T) {
	app := newTestApp(t)
	cases := []struct{ method, path string }{
		{http.MethodGet, "/api/progress/summary"},
		{http.MethodPost, "/api/progress/update"},
		{http.MethodGet, "/api/progress/practice-queue"},
		{http.MethodPost, "/api/progress/reset"},
		{http.MethodPost, "/api/exam/submit"},
		{http.MethodGet, "/api/exam/history"},
		{http.MethodGet, "/api/analytics/overview"},
		{http.MethodDelete, "/api/analytics/reset"},
		{http.MethodPost, "/api/analytics/reset"},
		{http.MethodGet, "/api/auth/me"},
	}
	for _, tc := range cases {
		if status, _ := call(t, app, tc.method, tc.path, "", nil); status != http.StatusUnauthorized {
			t.Errorf("%s %s without token: want 401, got %d", tc.method, tc.path, status)
		}
		if status, _ := call(t, app, tc.method, tc.path, "not-a-real-token", nil); status != http.StatusUnauthorized {
			t.Errorf("%s %s with bad token: want 401, got %d", tc.method, tc.path, status)
		}
	}

	// Public learning content stays open.
	if status, _ := call(t, app, http.MethodGet, "/api/characters/hiragana", "", nil); status != http.StatusOK {
		t.Errorf("public characters: want 200, got %d", status)
	}
}

func TestProgressAndResetAreScopedPerUser(t *testing.T) {
	app := newTestApp(t)
	alice := register(t, app, "Alice", "alice@example.com")
	bob := register(t, app, "Bob", "bob@example.com")

	for _, id := range []int{1, 2} {
		if status, out := call(t, app, http.MethodPost, "/api/progress/update", alice,
			map[string]any{"character_id": id, "status": "memorized"}); status != http.StatusOK {
			t.Fatalf("alice update: %d %v", status, out)
		}
	}
	// Bob tracks the same character: must not collide with Alice's row.
	if status, out := call(t, app, http.MethodPost, "/api/progress/update", bob,
		map[string]any{"character_id": 1, "status": "memorized"}); status != http.StatusOK {
		t.Fatalf("bob update: %d %v", status, out)
	}
	call(t, app, http.MethodPost, "/api/exam/submit", alice,
		map[string]any{"script_type": "hiragana", "total_questions": 10, "correct_answers": 8})

	if got := memorizedCount(t, app, alice); got != 2 {
		t.Errorf("alice memorized: want 2, got %v", got)
	}
	if got := memorizedCount(t, app, bob); got != 1 {
		t.Errorf("bob memorized: want 1, got %v", got)
	}

	_, hist := call(t, app, http.MethodGet, "/api/exam/history", bob, nil)
	if hist["count"].(float64) != 0 {
		t.Errorf("bob must not see alice's exams, got %v", hist["count"])
	}

	_, queue := call(t, app, http.MethodGet, "/api/progress/practice-queue?mode=unmemorized", bob, nil)
	if queue["count"].(float64) != 2 {
		t.Errorf("bob unmemorized queue: want 2 (い, う), got %v", queue["count"])
	}

	// Bob resets: only his own data goes.
	if status, _ := call(t, app, http.MethodPost, "/api/progress/reset", bob, nil); status != http.StatusOK {
		t.Fatalf("bob reset: %d", status)
	}
	if got := memorizedCount(t, app, bob); got != 0 {
		t.Errorf("bob after reset: want 0, got %v", got)
	}
	if got := memorizedCount(t, app, alice); got != 2 {
		t.Errorf("alice after bob's reset: want 2, got %v", got)
	}
	_, hist = call(t, app, http.MethodGet, "/api/exam/history", alice, nil)
	if hist["count"].(float64) != 1 {
		t.Errorf("alice exam history after bob's reset: want 1, got %v", hist["count"])
	}
}

func TestFirstUserClaimsLegacyProgress(t *testing.T) {
	app := newTestApp(t)
	// Rows written before accounts existed have user_id = 0.
	config.DB.Create(&models.UserCharacterProgress{CharacterID: 3, Status: "memorized"})
	config.DB.Create(&models.ExamResult{TotalQuestions: 10, CorrectAnswers: 10, Score: 100})

	first := register(t, app, "Pemilik", "pemilik@example.com")
	second := register(t, app, "Tamu", "tamu@example.com")

	if got := memorizedCount(t, app, first); got != 1 {
		t.Errorf("first user should inherit legacy progress: want 1, got %v", got)
	}
	if got := memorizedCount(t, app, second); got != 0 {
		t.Errorf("second user must start empty: want 0, got %v", got)
	}
	_, hist := call(t, app, http.MethodGet, "/api/exam/history", first, nil)
	if hist["count"].(float64) != 1 {
		t.Errorf("first user should inherit legacy exams: want 1, got %v", hist["count"])
	}
}
