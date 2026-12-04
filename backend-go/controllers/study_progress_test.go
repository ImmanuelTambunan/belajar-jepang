package controllers_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v2"
)

type item = map[string]any

// allProgress returns the user's progress keyed by "type:id".
func allProgress(t *testing.T, app *fiber.App, token string) map[string]item {
	t.Helper()
	status, out := call(t, app, http.MethodGet, "/api/progress/all", token, nil)
	if status != http.StatusOK {
		t.Fatalf("progress/all: %d %v", status, out)
	}
	byKey := map[string]item{}
	for _, raw := range out["data"].([]any) {
		it := raw.(map[string]any)
		byKey[fmt.Sprintf("%s:%.0f", it["item_type"], it["item_id"])] = it
	}
	return byKey
}

func TestKanjiAndVocabProgressPerUser(t *testing.T) {
	app := newTestApp(t)
	alice := register(t, app, "Alice", "alice@example.com")
	bob := register(t, app, "Bob", "bob@example.com")

	for _, body := range []item{
		{"item_type": "kanji", "item_id": 1, "status": "memorized"},
		{"item_type": "vocab", "item_id": 1, "status": "learning"},
		{"character_id": 2, "status": "memorized"},
	} {
		if status, out := call(t, app, http.MethodPost, "/api/progress/update", alice, body); status != http.StatusOK {
			t.Fatalf("update %v: %d %v", body, status, out)
		}
	}
	if status, _ := call(t, app, http.MethodPost, "/api/progress/update", alice,
		item{"item_type": "kanji", "item_id": 999, "status": "memorized"}); status != http.StatusNotFound {
		t.Errorf("unknown kanji: want 404, got %d", status)
	}
	if status, _ := call(t, app, http.MethodPost, "/api/progress/update", alice,
		item{"item_type": "grammar", "item_id": 1}); status != http.StatusBadRequest {
		t.Errorf("unknown item_type: want 400, got %d", status)
	}

	// An accuracy-only update must not undo "memorized".
	call(t, app, http.MethodPost, "/api/progress/update", alice,
		item{"item_type": "kanji", "item_id": 1, "accuracy_score": 91.5, "increment_review": false})

	got := allProgress(t, app, alice)
	if len(got) != 3 {
		t.Fatalf("alice should have 3 records, got %d: %v", len(got), got)
	}
	k := got["kanji:1"]
	if k["status"] != "memorized" || k["accuracy_score"] != 91.5 || k["review_count"] != 1.0 {
		t.Errorf("kanji 1 after accuracy update: %v", k)
	}
	if got["vocab:1"]["status"] != "learning" || got["kana:2"]["status"] != "memorized" {
		t.Errorf("unexpected records: %v", got)
	}
	if len(allProgress(t, app, bob)) != 0 {
		t.Error("bob must not see alice's kanji/vocab progress")
	}

	// Reset removes kanji and vocab progress too, for this user only.
	call(t, app, http.MethodPost, "/api/progress/update", bob, item{"item_type": "vocab", "item_id": 1, "status": "memorized"})
	call(t, app, http.MethodPost, "/api/progress/reset", alice, nil)
	if n := len(allProgress(t, app, alice)); n != 0 {
		t.Errorf("alice after reset: want 0 records, got %d", n)
	}
	if n := len(allProgress(t, app, bob)); n != 1 {
		t.Errorf("bob after alice's reset: want 1 record, got %d", n)
	}
}

func TestSyncMergesDeviceProgress(t *testing.T) {
	app := newTestApp(t)
	alice := register(t, app, "Alice", "alice@example.com")

	// Server state: kanji 1 memorized "now", review_count 1.
	call(t, app, http.MethodPost, "/api/progress/update", alice, item{"item_type": "kanji", "item_id": 1, "status": "memorized"})

	status, out := call(t, app, http.MethodPost, "/api/progress/sync", alice, item{"items": []item{
		// Older device record: status must not override, but the higher review count is kept.
		{"item_type": "kanji", "item_id": 1, "status": "learning", "review_count": 5, "last_practiced_at": "2020-01-01T00:00:00Z"},
		// New records from the device.
		{"item_type": "kanji", "item_id": 2, "status": "memorized", "review_count": 2, "accuracy_score": 80, "last_practiced_at": "2026-01-01T00:00:00Z"},
		{"item_type": "vocab", "item_id": 1, "status": "memorized", "review_count": 1, "last_practiced_at": "2026-01-01T00:00:00Z"},
		{"item_type": "kana", "item_id": 3, "status": "memorized", "review_count": 4, "last_practiced_at": "2026-01-01T00:00:00Z"},
		// Invalid ones are skipped.
		{"item_type": "kanji", "item_id": 999, "status": "memorized"},
		{"item_type": "grammar", "item_id": 1, "status": "memorized"},
		{"item_type": "vocab", "item_id": 1, "status": "hacked"},
	}})
	if status != http.StatusOK {
		t.Fatalf("sync: %d %v", status, out)
	}
	if out["applied"] != 4.0 || out["skipped"] != 3.0 {
		t.Errorf("sync counts: applied %v skipped %v", out["applied"], out["skipped"])
	}

	got := allProgress(t, app, alice)
	if k := got["kanji:1"]; k["status"] != "memorized" || k["review_count"] != 5.0 {
		t.Errorf("kanji 1 should stay memorized with review_count 5: %v", k)
	}
	if k := got["kanji:2"]; k["status"] != "memorized" || k["accuracy_score"] != 80.0 {
		t.Errorf("kanji 2 from device: %v", k)
	}
	if got["vocab:1"]["status"] != "memorized" || got["kana:3"]["review_count"] != 4.0 {
		t.Errorf("vocab/kana from device: %v", got)
	}

	// A newer device record wins.
	call(t, app, http.MethodPost, "/api/progress/sync", alice, item{"items": []item{
		{"item_type": "kanji", "item_id": 1, "status": "learning", "review_count": 6, "last_practiced_at": "2099-01-01T00:00:00Z"},
	}})
	if k := allProgress(t, app, alice)["kanji:1"]; k["status"] != "learning" || k["review_count"] != 6.0 {
		t.Errorf("newer device record should win: %v", k)
	}

	if status, _ := call(t, app, http.MethodPost, "/api/progress/sync", "", item{"items": []item{}}); status != http.StatusUnauthorized {
		t.Errorf("sync without login: want 401, got %d", status)
	}
}
