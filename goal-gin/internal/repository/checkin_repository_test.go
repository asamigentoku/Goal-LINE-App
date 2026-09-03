package repository

import (
	"context"
	"testing"
)

// TestRecordCheckInIsIdempotentPerDay is a regression test for the same driver limitation
// documented on ReminderRepository.UpsertSchedule: re-checking in on the same day must not
// double-insert or error on the (user_id, date) unique index.
func TestRecordCheckInIsIdempotentPerDay(t *testing.T) {
	users := newTestRepository(t)
	checkins := NewCheckInRepository(users.db)
	ctx := context.Background()
	lineUserID := uniqueID(t)

	user, err := users.GetOrCreateUser(ctx, lineUserID, "Asia/Tokyo")
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}

	created, err := checkins.RecordCheckIn(ctx, user.ID, "2026-09-04", "postback")
	if err != nil || !created {
		t.Fatalf("first RecordCheckIn: created=%v err=%v", created, err)
	}

	created2, err := checkins.RecordCheckIn(ctx, user.ID, "2026-09-04", "photo")
	if err != nil {
		t.Fatalf("second RecordCheckIn should be a silent no-op, got error: %v", err)
	}
	if created2 {
		t.Fatalf("expected second RecordCheckIn on the same day to report the row already existed")
	}
}

func TestRecentDatesReturnsNewestFirst(t *testing.T) {
	users := newTestRepository(t)
	checkins := NewCheckInRepository(users.db)
	ctx := context.Background()
	lineUserID := uniqueID(t)

	user, err := users.GetOrCreateUser(ctx, lineUserID, "Asia/Tokyo")
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}

	for _, date := range []string{"2026-09-02", "2026-09-04", "2026-09-03"} {
		if _, err := checkins.RecordCheckIn(ctx, user.ID, date, "postback"); err != nil {
			t.Fatalf("RecordCheckIn(%s): %v", date, err)
		}
	}

	dates, err := checkins.RecentDates(ctx, user.ID, 10)
	if err != nil {
		t.Fatalf("RecentDates: %v", err)
	}
	want := []string{"2026-09-04", "2026-09-03", "2026-09-02"}
	if len(dates) != len(want) {
		t.Fatalf("expected %v, got %v", want, dates)
	}
	for i, d := range want {
		if dates[i] != d {
			t.Fatalf("expected %v, got %v", want, dates)
		}
	}
}
