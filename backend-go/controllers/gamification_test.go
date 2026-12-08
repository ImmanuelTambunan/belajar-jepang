package controllers_test

import (
	"net/http"
	"testing"
	"time"
)

func TestGamificationSyncAddsXPAndMergesStreak(t *testing.T) {
	app := newTestApp(t)
	alice := register(t, app, "Alice", "alice@example.com")
	bob := register(t, app, "Bob", "bob@example.com")
	today := time.Now().UTC().Format("2006-01-02")
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")

	get := func(token string) map[string]any {
		status, out := call(t, app, http.MethodGet, "/api/gamification", token, nil)
		if status != http.StatusOK {
			t.Fatalf("get gamification: %d %v", status, out)
		}
		return out["data"].(map[string]any)
	}

	if g := get(alice); g["total_xp"] != 0.0 || g["daily_streak"] != 0.0 {
		t.Fatalf("new account should start at 0: %v", g)
	}

	// Device A: 50 XP, streak 3 ending yesterday. Device B: 30 XP, streak 1 today.
	call(t, app, http.MethodPost, "/api/gamification/sync", alice, item{"xp_delta": 50, "daily_streak": 3, "last_active_date": yesterday})
	_, out := call(t, app, http.MethodPost, "/api/gamification/sync", alice, item{"xp_delta": 30, "daily_streak": 1, "last_active_date": today})
	g := out["data"].(map[string]any)
	if g["total_xp"] != 80.0 || g["daily_streak"] != 1.0 || g["last_active_date"] != today {
		t.Errorf("after two devices: %v", g)
	}

	// An older device view must not overwrite the newer streak.
	call(t, app, http.MethodPost, "/api/gamification/sync", alice, item{"xp_delta": 0, "daily_streak": 9, "last_active_date": "2020-01-01"})
	// Same day, longer streak wins.
	call(t, app, http.MethodPost, "/api/gamification/sync", alice, item{"xp_delta": 5, "daily_streak": 4, "last_active_date": today})
	if g := get(alice); g["total_xp"] != 85.0 || g["daily_streak"] != 4.0 {
		t.Errorf("merge rules: %v", g)
	}

	// Invalid payloads are rejected.
	for _, bad := range []item{
		{"xp_delta": -10},
		{"xp_delta": 1000000},
		{"xp_delta": 1, "last_active_date": "kemarin"},
		{"xp_delta": 1, "daily_streak": 1, "last_active_date": "2999-01-01"},
	} {
		if status, _ := call(t, app, http.MethodPost, "/api/gamification/sync", alice, bad); status != http.StatusBadRequest {
			t.Errorf("payload %v: want 400, got %d", bad, status)
		}
	}

	// Other users are not affected; reset clears only the caller.
	if g := get(bob); g["total_xp"] != 0.0 {
		t.Errorf("bob must not see alice's XP: %v", g)
	}
	call(t, app, http.MethodPost, "/api/gamification/sync", bob, item{"xp_delta": 10, "daily_streak": 1, "last_active_date": today})
	call(t, app, http.MethodPost, "/api/progress/reset", alice, nil)
	if g := get(alice); g["total_xp"] != 0.0 || g["daily_streak"] != 0.0 {
		t.Errorf("alice after reset: %v", g)
	}
	if g := get(bob); g["total_xp"] != 10.0 {
		t.Errorf("bob after alice's reset: %v", g)
	}

	if status, _ := call(t, app, http.MethodGet, "/api/gamification", "", nil); status != http.StatusUnauthorized {
		t.Errorf("without login: want 401, got %d", status)
	}
}
