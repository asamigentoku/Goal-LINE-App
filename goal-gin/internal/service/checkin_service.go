package service

import (
	"context"
	"fmt"
	"time"

	"example.com/my-gin-app/internal/repository"
)

// streakMilestones はお祝い演出(ステッカー等)を出す連続日数。
var streakMilestones = map[int]bool{7: true, 30: true, 100: true}

type CheckInManager interface {
	RecordCheckIn(ctx context.Context, lineUserID, source string) (streak int, milestone bool, err error)
}

type CheckInService struct {
	repo     *repository.CheckInRepository
	users    *repository.ReminderRepository
	timezone string
}

func NewCheckInService(repo *repository.CheckInRepository, users *repository.ReminderRepository, timezone string) *CheckInService {
	return &CheckInService{repo: repo, users: users, timezone: timezone}
}

// RecordCheckIn は1日1回のチェックインを記録し、連続日数とマイルストーン到達可否を返す。
// 同日に複数回呼ばれても(postbackの連打や写真+postback)エラーにはならず、その日のstreakを返す。
func (s *CheckInService) RecordCheckIn(ctx context.Context, lineUserID, source string) (int, bool, error) {
	user, err := s.users.GetOrCreateUser(ctx, lineUserID, s.timezone)
	if err != nil {
		return 0, false, fmt.Errorf("ユーザー取得に失敗: %w", err)
	}
	location, err := time.LoadLocation(orDefault(user.Timezone, s.timezone))
	if err != nil {
		location = time.UTC
	}
	now := time.Now().In(location)
	today := now.Format(dateLayout)
	if _, err := s.repo.RecordCheckIn(ctx, user.ID, today, source); err != nil {
		return 0, false, fmt.Errorf("チェックインの記録に失敗: %w", err)
	}
	if err := s.users.UpdateLastActive(ctx, lineUserID, time.Now().UTC()); err != nil {
		return 0, false, fmt.Errorf("最終活動日時の更新に失敗: %w", err)
	}
	dates, err := s.repo.RecentDates(ctx, user.ID, 400)
	if err != nil {
		return 0, false, fmt.Errorf("チェックイン履歴の取得に失敗: %w", err)
	}
	streak := computeStreak(dates, now)
	return streak, streakMilestones[streak], nil
}
