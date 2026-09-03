package service

import (
	"context"
	"time"

	"example.com/my-gin-app/internal/model"
	"example.com/my-gin-app/internal/repository"
)

// EngagementService は一定期間チャットがないユーザーを再エンゲージメント通知の対象として抽出する。
type EngagementService struct {
	users *repository.ReminderRepository
}

func NewEngagementService(users *repository.ReminderRepository) *EngagementService {
	return &EngagementService{users: users}
}

func (s *EngagementService) FindInactive(ctx context.Context, threshold time.Duration, limit int) ([]model.User, error) {
	return s.users.FindInactiveUsers(ctx, time.Now().UTC().Add(-threshold), limit)
}

func (s *EngagementService) MarkNudged(ctx context.Context, userID uint, at time.Time) error {
	return s.users.MarkNudged(ctx, userID, at)
}
