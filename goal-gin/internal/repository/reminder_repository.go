package repository

import (
	"context"
	"time"

	"example.com/my-gin-app/internal/model"
	"gorm.io/gorm"
)

type ReminderRepository struct {
	db *gorm.DB
}

func NewReminderRepository(db *gorm.DB) *ReminderRepository {
	return &ReminderRepository{db: db}
}

func (r *ReminderRepository) GetOrCreateUser(ctx context.Context, lineUserID, timezone string) (*model.User, error) {
	user := model.User{LineUserID: lineUserID}
	err := r.db.WithContext(ctx).Where(model.User{LineUserID: lineUserID}).
		Attrs(model.User{Phase: model.PhaseOnboarding, Timezone: timezone}).FirstOrCreate(&user).Error
	return &user, err
}

func (r *ReminderRepository) UpdateProfile(ctx context.Context, lineUserID, goal, oshi string) error {
	return r.db.WithContext(ctx).Model(&model.User{}).
		Where("line_user_id = ?", lineUserID).
		Updates(map[string]any{"goal": goal, "oshi": oshi}).Error
}

// UpsertSchedule / CreateScheduleIfMissing / CreateNotification use Where+Attrs/Assign+FirstOrCreate
// instead of clause.OnConflict: gorm.io/driver/sqlserver only builds a MERGE statement when the
// insert values already include the auto-increment primary key, so OnConflict silently falls back
// to a plain INSERT for our new-row upserts and just errors on the unique index instead of upserting.
func (r *ReminderRepository) UpsertSchedule(ctx context.Context, schedule *model.ReminderSchedule) error {
	return r.db.WithContext(ctx).
		Where(model.ReminderSchedule{UserID: schedule.UserID, Name: schedule.Name}).
		Assign(model.ReminderSchedule{
			TimeOfDay: schedule.TimeOfDay,
			Timezone:  schedule.Timezone,
			Message:   schedule.Message,
			Enabled:   schedule.Enabled,
			NextRunAt: schedule.NextRunAt,
		}).
		FirstOrCreate(schedule).Error
}

func (r *ReminderRepository) CreateScheduleIfMissing(ctx context.Context, schedule *model.ReminderSchedule) error {
	return r.db.WithContext(ctx).
		Where(model.ReminderSchedule{UserID: schedule.UserID, Name: schedule.Name}).
		Attrs(*schedule).
		FirstOrCreate(schedule).Error
}

func (r *ReminderRepository) FindDue(ctx context.Context, now time.Time, limit int) ([]model.ReminderSchedule, error) {
	var schedules []model.ReminderSchedule
	err := r.db.WithContext(ctx).Preload("User").
		Where("enabled = ? AND next_run_at <= ?", true, now).
		Order("next_run_at").Limit(limit).Find(&schedules).Error
	return schedules, err
}

func (r *ReminderRepository) AdvanceSchedule(ctx context.Context, id uint, next time.Time) error {
	return r.db.WithContext(ctx).Model(&model.ReminderSchedule{}).
		Where("id = ?", id).Update("next_run_at", next).Error
}

func (r *ReminderRepository) CreateNotification(ctx context.Context, notification *model.Notification) (bool, error) {
	tx := r.db.WithContext(ctx).
		Where(model.Notification{DedupKey: notification.DedupKey}).
		Attrs(*notification).
		FirstOrCreate(notification)
	return tx.RowsAffected == 1, tx.Error
}

func (r *ReminderRepository) DeleteNotification(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Delete(&model.Notification{}, id).Error
}

func (r *ReminderRepository) FindNotificationByDedupKey(ctx context.Context, dedupKey string) (*model.Notification, error) {
	var notification model.Notification
	if err := r.db.WithContext(ctx).Where("dedup_key = ?", dedupKey).First(&notification).Error; err != nil {
		return nil, err
	}
	return &notification, nil
}

func (r *ReminderRepository) NotificationStatus(ctx context.Context, id uint) (string, error) {
	var notification model.Notification
	err := r.db.WithContext(ctx).Select("status").First(&notification, id).Error
	return notification.Status, err
}

func (r *ReminderRepository) UpdateNotification(ctx context.Context, id uint, status, lastError string) error {
	values := map[string]any{"status": status, "last_error": lastError}
	if status == model.NotificationSent {
		now := time.Now().UTC()
		values["sent_at"] = &now
	}
	return r.db.WithContext(ctx).Model(&model.Notification{}).Where("id = ?", id).Updates(values).Error
}

func (r *ReminderRepository) UpdateTone(ctx context.Context, lineUserID, tone string) error {
	return r.db.WithContext(ctx).Model(&model.User{}).
		Where("line_user_id = ?", lineUserID).
		Update("tone", tone).Error
}

func (r *ReminderRepository) UpdateLastActive(ctx context.Context, lineUserID string, at time.Time) error {
	return r.db.WithContext(ctx).Model(&model.User{}).
		Where("line_user_id = ?", lineUserID).
		Update("last_active_at", at).Error
}

// FindInactiveUsers はチャット開始済み(PhaseChat)で最終活動がbefore以前、かつ
// beforeより後に再エンゲージメント通知を送っていないユーザーを返す。
func (r *ReminderRepository) FindInactiveUsers(ctx context.Context, before time.Time, limit int) ([]model.User, error) {
	var users []model.User
	err := r.db.WithContext(ctx).
		Where("phase = ? AND last_active_at < ? AND (last_nudged_at IS NULL OR last_nudged_at < ?)", model.PhaseChat, before, before).
		Limit(limit).Find(&users).Error
	return users, err
}

func (r *ReminderRepository) MarkNudged(ctx context.Context, id uint, at time.Time) error {
	return r.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", id).Update("last_nudged_at", at).Error
}

// FindDueForReport はチャット開始済みで、週間レポート未送信または前回送信がbefore以前のユーザーを返す。
func (r *ReminderRepository) FindDueForReport(ctx context.Context, before time.Time, limit int) ([]model.User, error) {
	var users []model.User
	err := r.db.WithContext(ctx).
		Where("phase = ? AND (last_report_at IS NULL OR last_report_at < ?)", model.PhaseChat, before).
		Limit(limit).Find(&users).Error
	return users, err
}

func (r *ReminderRepository) MarkReported(ctx context.Context, id uint, at time.Time) error {
	return r.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", id).Update("last_report_at", at).Error
}
