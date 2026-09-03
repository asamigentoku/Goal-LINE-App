package repository

import (
	"context"

	"example.com/my-gin-app/internal/model"
	"gorm.io/gorm"
)

type CheckInRepository struct {
	db *gorm.DB
}

func NewCheckInRepository(db *gorm.DB) *CheckInRepository {
	return &CheckInRepository{db: db}
}

// RecordCheckIn は同じ(user_id, date)の重複登録を防ぎつつチェックインを記録する。
// UpsertSchedule等と同じ理由でOnConflictではなくWhere+Attrs+FirstOrCreateを使う
// (gorm.io/driver/sqlserverは新規行のMERGEを生成しないため)。
func (r *CheckInRepository) RecordCheckIn(ctx context.Context, userID uint, date, source string) (created bool, err error) {
	checkIn := model.CheckIn{UserID: userID, Date: date}
	tx := r.db.WithContext(ctx).
		Where(model.CheckIn{UserID: userID, Date: date}).
		Attrs(model.CheckIn{Source: source}).
		FirstOrCreate(&checkIn)
	return tx.RowsAffected == 1, tx.Error
}

// RecentDates はユーザーの直近のチェックイン日付(YYYY-MM-DD)を新しい順に返す。
func (r *CheckInRepository) RecentDates(ctx context.Context, userID uint, limit int) ([]string, error) {
	var dates []string
	err := r.db.WithContext(ctx).Model(&model.CheckIn{}).
		Where("user_id = ?", userID).
		Order("date DESC").Limit(limit).Pluck("date", &dates).Error
	return dates, err
}
