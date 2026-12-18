package matterclient

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestLoadLocationCached(t *testing.T) {
	loc, err := loadLocationCached("")
	if err != nil || loc != time.UTC {
		t.Fatalf("expected UTC for empty timezone, got %v, %v", loc, err)
	}

	loc, err = loadLocationCached("UTC")
	if err != nil || loc != time.UTC {
		t.Fatalf("expected UTC for UTC, got %v, %v", loc, err)
	}

	loc, err = loadLocationCached("Local")
	if err != nil || loc != time.Local {
		t.Fatalf("expected Local for Local, got %v, %v", loc, err)
	}

	loc1, err := loadLocationCached("Australia/Sydney")
	if err != nil || loc1 == nil {
		t.Fatalf("expected valid Australia/Sydney location, got %v, %v", loc1, err)
	}

	loc2, err := loadLocationCached("Australia/Sydney")
	if err != nil || loc2 != loc1 {
		t.Fatalf("expected cached pointer identity for Australia/Sydney, got %p vs %p (%v)", loc2, loc1, err)
	}

	badLoc, err := loadLocationCached("Invalid/NoSuchZone")
	if err == nil || badLoc != nil {
		t.Fatalf("expected error for invalid timezone, got %v, %v", badLoc, err)
	}

	tzLocMu.RLock()

	_, badCached := tzLocCache["Invalid/NoSuchZone"]

	tzLocMu.RUnlock()

	if badCached {
		t.Fatal("invalid timezone must not be cached")
	}
}

func TestUserTimezoneLocationConcurrent(t *testing.T) {
	if got := userTimezoneLocation(nil); got != nil {
		t.Fatalf("expected nil for nil user, got %v", got)
	}

	loc1, err := loadLocationCached("Australia/Sydney")
	if err != nil {
		t.Fatal(err)
	}

	u := &model.User{
		Timezone: model.StringMap{
			"useAutomaticTimezone": "true",
			"automaticTimezone":    "Australia/Sydney",
		},
	}

	if got := userTimezoneLocation(u); got != loc1 {
		t.Fatalf("expected cached Australia/Sydney location, got %v", got)
	}

	badUser := &model.User{
		Timezone: model.StringMap{
			"useAutomaticTimezone": "true",
			"automaticTimezone":    "Invalid/NoSuchZone",
		},
	}

	if got := userTimezoneLocation(badUser); got != time.UTC {
		t.Fatalf("expected UTC fallback for invalid user timezone, got %v", got)
	}

	// Verify concurrent safety under -race.
	var wg sync.WaitGroup

	for range 16 {
		wg.Go(func() {
			for range 100 {
				_, _ = loadLocationCached("America/New_York")
				_ = userTimezoneLocation(u)
			}
		})
	}

	wg.Wait()
}

func TestUpdateUsersFromJSONBatchedAndCallbackUnlocked(t *testing.T) {
	c := New("", "", "", "", "")
	c.User = &model.User{
		Id:       "me-id",
		Username: "me",
		Timezone: model.StringMap{
			"useAutomaticTimezone": "true",
			"automaticTimezone":    "Australia/Sydney",
		},
	}

	const total = 150 // spans 3 batches (64 + 64 + 22)

	var payload bytes.Buffer
	payload.WriteByte('[')

	for i := range total {
		if i > 0 {
			payload.WriteByte(',')
		}

		id := "u" + strconv.Itoa(i)

		entry := map[string]any{
			"id":       id,
			"username": "user" + strconv.Itoa(i),
			"roles":    "system_user",
			"props": map[string]string{
				"customStatus": "",
			},
			"timezone": map[string]string{
				"useAutomaticTimezone": "true",
				"automaticTimezone":    "Australia/Sydney",
			},
		}

		raw, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}

		payload.Write(raw)
	}

	payload.WriteByte(']')

	seen := 0

	count, err := c.updateUsersFromJSON(&payload, func(u *model.User) {
		seen++

		// Calling GetCachedUser (acquires Users.mu.RLock) inside fn proves fn runs unlocked.
		if cached := c.GetCachedUser(u.Id); cached == nil || cached.Username != u.Username {
			t.Errorf("expected cached user %s inside callback, got %v", u.Id, cached)
		}
	})
	if err != nil {
		t.Fatalf("updateUsersFromJSON failed: %v", err)
	}

	if count != total || seen != total {
		t.Fatalf("expected count=%d seen=%d, got count=%d seen=%d", total, total, count, seen)
	}

	if got := c.GetUserCount(); got != total {
		t.Fatalf("expected %d cached users, got %d", total, got)
	}
}

func TestApplyUserCacheUpdateCustomStatusTransitions(t *testing.T) {
	c := New("", "", "", "", "")
	c.User = &model.User{
		Id:       "me-id",
		Username: "me",
		Timezone: model.StringMap{
			"useAutomaticTimezone": "true",
			"automaticTimezone":    "Australia/Sydney",
		},
	}

	u := &model.User{
		Id:       "u-status",
		Username: "alice",
		Props: model.StringMap{
			"customStatus": `{"emoji":"palm_tree","text":"On vacation","duration":"dont_clear"}`,
		},
	}

	cached := c.UpdateUser(u)
	c.applyUserCacheUpdate(model.WebsocketEventUserUpdated, "", "", cached, true)

	if got := c.GetUserCustomStatus("u-status"); !strings.Contains(got, "On vacation") {
		t.Fatalf("expected custom status to be set, got %q", got)
	}

	// Clearing via nil Props still clears tracked custom status.
	cleared := &model.User{Id: "u-status", Username: "alice", Props: nil}
	c.applyUserCacheUpdate(model.WebsocketEventUserUpdated, "", "", cleared, true)

	if got := c.GetUserCustomStatus("u-status"); got != "" {
		t.Fatalf("expected custom status to be cleared, got %q", got)
	}
}

func BenchmarkUserTimezoneLocationCached(b *testing.B) {
	u := &model.User{
		Timezone: model.StringMap{
			"useAutomaticTimezone": "true",
			"automaticTimezone":    "Australia/Sydney",
		},
	}

	// Warm cache.
	_ = userTimezoneLocation(u)

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		_ = userTimezoneLocation(u)
	}
}

func BenchmarkUpdateUsersFromJSON200(b *testing.B) {
	c := New("", "", "", "", "")
	c.User = &model.User{
		Id:       "me-id",
		Username: "me",
		Timezone: model.StringMap{
			"useAutomaticTimezone": "true",
			"automaticTimezone":    "Australia/Sydney",
		},
	}

	var buf bytes.Buffer
	buf.WriteByte('[')

	for i := range 200 {
		if i > 0 {
			buf.WriteByte(',')
		}

		raw, err := json.Marshal(map[string]any{
			"id":       "u" + strconv.Itoa(i),
			"username": "user" + strconv.Itoa(i),
			"roles":    "system_user",
			"props":    map[string]string{"customStatus": ""},
			"timezone": map[string]string{
				"useAutomaticTimezone": "true",
				"automaticTimezone":    "Australia/Sydney",
			},
		})
		if err != nil {
			b.Fatal(err)
		}

		buf.Write(raw)
	}

	buf.WriteByte(']')

	data := buf.Bytes()

	// Warm existing users + timezone cache to benchmark steady-state channel sync updates.
	_, err := c.updateUsersFromJSON(bytes.NewReader(data), nil)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		_, err = c.updateUsersFromJSON(bytes.NewReader(data), nil)
		if err != nil {
			b.Fatal(err)
		}
	}
}
