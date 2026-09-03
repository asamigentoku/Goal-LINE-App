package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"example.com/my-gin-app/internal/model"
	"example.com/my-gin-app/internal/repository"
)

const defaultReminderTime = "09:30"

type ReminderService struct {
	repository *repository.ReminderRepository
	timezone   string
}

func NewReminderService(repository *repository.ReminderRepository, timezone string) *ReminderService {
	return &ReminderService{repository: repository, timezone: timezone}
}

func (s *ReminderService) EnsureDefault(ctx context.Context, lineUserID string) error {
	location, err := time.LoadLocation(s.timezone)
	if err != nil {
		return fmt.Errorf("タイムゾーンが不正です: %w", err)
	}
	user, err := s.repository.GetOrCreateUser(ctx, lineUserID, s.timezone)
	if err != nil {
		return fmt.Errorf("ユーザー保存に失敗: %w", err)
	}
	return s.repository.CreateScheduleIfMissing(ctx, &model.ReminderSchedule{
		UserID: user.ID, Name: "default-morning", TimeOfDay: defaultReminderTime,
		Timezone: s.timezone, Message: "今日も目標に向かって頑張ろう！", Enabled: true,
		NextRunAt: nextOccurrence(time.Now(), defaultReminderTime, location),
	})
}

func (s *ReminderService) UpdateProfile(ctx context.Context, lineUserID, goal, oshi string) error {
	return s.repository.UpdateProfile(ctx, lineUserID, goal, oshi)
}

// ChangeProfile はgoal/oshi/toneのうち指定されたものだけを更新する。未指定(nil)の項目は現在値を維持する。
func (s *ReminderService) ChangeProfile(ctx context.Context, lineUserID string, goal, oshi, tone *string) (string, string, string, error) {
	user, err := s.repository.GetOrCreateUser(ctx, lineUserID, s.timezone)
	if err != nil {
		return "", "", "", fmt.Errorf("ユーザー取得に失敗: %w", err)
	}
	newGoal, newOshi, newTone := user.Goal, user.Oshi, user.Tone
	if goal != nil {
		newGoal = strings.TrimSpace(*goal)
	}
	if oshi != nil {
		newOshi = strings.TrimSpace(*oshi)
	}
	if tone != nil {
		newTone = strings.TrimSpace(*tone)
	}
	if err := s.repository.UpdateProfile(ctx, lineUserID, newGoal, newOshi); err != nil {
		return "", "", "", fmt.Errorf("プロフィール更新に失敗: %w", err)
	}
	if tone != nil {
		if err := s.repository.UpdateTone(ctx, lineUserID, newTone); err != nil {
			return "", "", "", fmt.Errorf("口調の更新に失敗: %w", err)
		}
	}
	return newGoal, newOshi, newTone, nil
}

func (s *ReminderService) UpdateTone(ctx context.Context, lineUserID, tone string) error {
	return s.repository.UpdateTone(ctx, lineUserID, tone)
}

func (s *ReminderService) UpdateLastActive(ctx context.Context, lineUserID string) error {
	return s.repository.UpdateLastActive(ctx, lineUserID, time.Now().UTC())
}

func (s *ReminderService) SetDailyReminder(ctx context.Context, lineUserID, name, timeOfDay, message string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("予定名を指定してください")
	}
	location, err := time.LoadLocation(s.timezone)
	if err != nil {
		return fmt.Errorf("タイムゾーンが不正です: %w", err)
	}
	if _, err := time.Parse("15:04", timeOfDay); err != nil {
		return fmt.Errorf("時刻はHH:MM形式で指定してください: %w", err)
	}
	user, err := s.repository.GetOrCreateUser(ctx, lineUserID, s.timezone)
	if err != nil {
		return fmt.Errorf("ユーザー保存に失敗: %w", err)
	}
	schedule := &model.ReminderSchedule{
		UserID:    user.ID,
		Name:      name,
		TimeOfDay: timeOfDay,
		Timezone:  s.timezone,
		Message:   message,
		Enabled:   true,
		NextRunAt: nextOccurrence(time.Now(), timeOfDay, location),
	}
	return s.repository.UpsertSchedule(ctx, schedule)
}

func nextOccurrence(now time.Time, timeOfDay string, location *time.Location) time.Time {
	localNow := now.In(location)
	parsed, _ := time.Parse("15:04", timeOfDay)
	next := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), parsed.Hour(), parsed.Minute(), 0, 0, location)
	if !next.After(localNow) {
		next = next.AddDate(0, 0, 1)
	}
	return next.UTC()
}
