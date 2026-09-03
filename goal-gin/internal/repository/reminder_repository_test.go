package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"example.com/my-gin-app/internal/database"
	"example.com/my-gin-app/internal/model"
	"gorm.io/driver/sqlserver"
	"gorm.io/gorm"
)

// newTestRepository connects to a real SQL Server using SQLSERVER_DSN (e.g. the local
// docker-compose instance or the CI service container). These are integration tests, not
// unit tests: gorm's sqlserver driver has surprising upsert behavior that only shows up
// against the real database (see the comment on UpsertSchedule), so fakes can't catch it.
func newTestRepository(t *testing.T) *ReminderRepository {
	t.Helper()
	dsn := os.Getenv("SQLSERVER_DSN")
	if dsn == "" {
		t.Skip("SQLSERVER_DSN not set; skipping repository integration test (see infra/docker-compose.yml)")
	}
	db, err := gorm.Open(sqlserver.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("connect to SQLSERVER_DSN: %v", err)
	}
	if err := database.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewReminderRepository(db)
}

func uniqueID(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("%s-%d", t.Name(), time.Now().UnixNano())
}

func TestGetOrCreateUserIsIdempotent(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	lineUserID := uniqueID(t)

	first, err := repo.GetOrCreateUser(ctx, lineUserID, "Asia/Tokyo")
	if err != nil {
		t.Fatalf("first GetOrCreateUser: %v", err)
	}
	second, err := repo.GetOrCreateUser(ctx, lineUserID, "Asia/Tokyo")
	if err != nil {
		t.Fatalf("second GetOrCreateUser: %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("expected the same user row, got ids %d and %d", first.ID, second.ID)
	}
}

func TestUpdateProfileAndChangeProfile(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	lineUserID := uniqueID(t)

	if _, err := repo.GetOrCreateUser(ctx, lineUserID, "Asia/Tokyo"); err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	if err := repo.UpdateProfile(ctx, lineUserID, "資格を取る", "推し1号"); err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	user, err := repo.GetOrCreateUser(ctx, lineUserID, "Asia/Tokyo")
	if err != nil {
		t.Fatalf("GetOrCreateUser after update: %v", err)
	}
	if user.Goal != "資格を取る" || user.Oshi != "推し1号" {
		t.Fatalf("unexpected profile after update: goal=%q oshi=%q", user.Goal, user.Oshi)
	}
}

// TestCreateScheduleIfMissingIsIdempotent is a regression test for a real production bug:
// gorm.io/driver/sqlserver only builds a MERGE (upsert) statement when the insert values
// already contain the auto-increment primary key. For a brand-new row (no id yet) it silently
// falls back to a plain INSERT, so a naive clause.OnConflict{DoNothing:true} still throws a
// duplicate-key error on the (user_id, name) unique index instead of doing nothing.
func TestCreateScheduleIfMissingIsIdempotent(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	lineUserID := uniqueID(t)

	user, err := repo.GetOrCreateUser(ctx, lineUserID, "Asia/Tokyo")
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}

	first := &model.ReminderSchedule{
		UserID: user.ID, Name: "default-morning", TimeOfDay: "09:30",
		Timezone: "Asia/Tokyo", Message: "がんばろう", Enabled: true, NextRunAt: time.Now().UTC(),
	}
	if err := repo.CreateScheduleIfMissing(ctx, first); err != nil {
		t.Fatalf("first CreateScheduleIfMissing: %v", err)
	}

	second := &model.ReminderSchedule{
		UserID: user.ID, Name: "default-morning", TimeOfDay: "09:30",
		Timezone: "Asia/Tokyo", Message: "別のメッセージ", Enabled: true, NextRunAt: time.Now().UTC(),
	}
	if err := repo.CreateScheduleIfMissing(ctx, second); err != nil {
		t.Fatalf("second CreateScheduleIfMissing should be a silent no-op, got error: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("expected the existing row to be reused, got ids %d and %d", first.ID, second.ID)
	}
}

// TestUpsertScheduleUpdatesExistingRow is a regression test for the same driver limitation as
// above: re-registering an existing (user_id, name) reminder must update it in place, not error.
func TestUpsertScheduleUpdatesExistingRow(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	lineUserID := uniqueID(t)

	user, err := repo.GetOrCreateUser(ctx, lineUserID, "Asia/Tokyo")
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}

	first := &model.ReminderSchedule{
		UserID: user.ID, Name: "筋トレ", TimeOfDay: "19:30",
		Timezone: "Asia/Tokyo", Message: "頑張ろう", Enabled: true, NextRunAt: time.Now().UTC(),
	}
	if err := repo.UpsertSchedule(ctx, first); err != nil {
		t.Fatalf("first UpsertSchedule: %v", err)
	}

	second := &model.ReminderSchedule{
		UserID: user.ID, Name: "筋トレ", TimeOfDay: "20:00",
		Timezone: "Asia/Tokyo", Message: "今日も頑張ろう", Enabled: true, NextRunAt: time.Now().UTC(),
	}
	if err := repo.UpsertSchedule(ctx, second); err != nil {
		t.Fatalf("second UpsertSchedule should update in place, got error: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("expected upsert to reuse the existing row, got ids %d and %d", first.ID, second.ID)
	}
	if second.TimeOfDay != "20:00" || second.Message != "今日も頑張ろう" {
		t.Fatalf("expected updated fields to persist, got time=%q message=%q", second.TimeOfDay, second.Message)
	}
}

func TestFindDueAndAdvanceSchedule(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	lineUserID := uniqueID(t)

	user, err := repo.GetOrCreateUser(ctx, lineUserID, "Asia/Tokyo")
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}

	past := time.Now().UTC().Add(-time.Minute)
	schedule := &model.ReminderSchedule{
		UserID: user.ID, Name: uniqueID(t), TimeOfDay: "09:30",
		Timezone: "Asia/Tokyo", Message: "test", Enabled: true, NextRunAt: past,
	}
	if err := repo.UpsertSchedule(ctx, schedule); err != nil {
		t.Fatalf("UpsertSchedule: %v", err)
	}

	due, err := repo.FindDue(ctx, time.Now().UTC(), 100)
	if err != nil {
		t.Fatalf("FindDue: %v", err)
	}
	found := false
	for _, s := range due {
		if s.ID == schedule.ID {
			found = true
			if s.User.LineUserID != lineUserID {
				t.Fatalf("expected preloaded user, got %q", s.User.LineUserID)
			}
		}
	}
	if !found {
		t.Fatalf("expected schedule %d to be due", schedule.ID)
	}

	next := time.Now().UTC().Add(24 * time.Hour)
	if err := repo.AdvanceSchedule(ctx, schedule.ID, next); err != nil {
		t.Fatalf("AdvanceSchedule: %v", err)
	}
	dueAfterAdvance, err := repo.FindDue(ctx, time.Now().UTC(), 100)
	if err != nil {
		t.Fatalf("FindDue after advance: %v", err)
	}
	for _, s := range dueAfterAdvance {
		if s.ID == schedule.ID {
			t.Fatalf("schedule %d should no longer be due after being advanced", schedule.ID)
		}
	}
}

// TestCreateNotificationDedupesByKey is a regression test for the same OnConflict driver bug:
// re-dispatching the same scheduled run must not double-insert (and must not error).
func TestCreateNotificationDedupesByKey(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	lineUserID := uniqueID(t)
	dedupKey := uniqueID(t)

	user, err := repo.GetOrCreateUser(ctx, lineUserID, "Asia/Tokyo")
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	schedule := &model.ReminderSchedule{
		UserID: user.ID, Name: uniqueID(t), TimeOfDay: "09:30",
		Timezone: "Asia/Tokyo", Message: "test", Enabled: true, NextRunAt: time.Now().UTC(),
	}
	if err := repo.UpsertSchedule(ctx, schedule); err != nil {
		t.Fatalf("UpsertSchedule: %v", err)
	}

	first := &model.Notification{
		ScheduleID: schedule.ID, UserID: user.ID, DedupKey: dedupKey,
		ScheduledAt: time.Now().UTC(), Status: model.NotificationPending,
	}
	created, err := repo.CreateNotification(ctx, first)
	if err != nil || !created {
		t.Fatalf("first CreateNotification: created=%v err=%v", created, err)
	}

	second := &model.Notification{
		ScheduleID: schedule.ID, UserID: user.ID, DedupKey: dedupKey,
		ScheduledAt: time.Now().UTC(), Status: model.NotificationPending,
	}
	created2, err := repo.CreateNotification(ctx, second)
	if err != nil {
		t.Fatalf("second CreateNotification should be a silent no-op, got error: %v", err)
	}
	if created2 {
		t.Fatalf("expected second CreateNotification to report the row already existed")
	}

	status, err := repo.NotificationStatus(ctx, first.ID)
	if err != nil {
		t.Fatalf("NotificationStatus: %v", err)
	}
	if status != model.NotificationPending {
		t.Fatalf("unexpected status: %q", status)
	}

	if err := repo.UpdateNotification(ctx, first.ID, model.NotificationSent, ""); err != nil {
		t.Fatalf("UpdateNotification: %v", err)
	}
	status, err = repo.NotificationStatus(ctx, first.ID)
	if err != nil {
		t.Fatalf("NotificationStatus after update: %v", err)
	}
	if status != model.NotificationSent {
		t.Fatalf("expected sent status, got %q", status)
	}
}

func TestFindNotificationByDedupKeyNotFound(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	if _, err := repo.FindNotificationByDedupKey(ctx, uniqueID(t)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("expected ErrRecordNotFound, got %v", err)
	}
}
