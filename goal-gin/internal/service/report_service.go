package service

import (
	"context"
	"fmt"
	"time"

	"example.com/my-gin-app/internal/model"
	"example.com/my-gin-app/internal/repository"
)

// WeeklyReport は直近7日間の達成状況サマリー。
type WeeklyReport struct {
	Goal        string
	Oshi        string
	CheckInDays [7]bool // [0]=6日前 ... [6]=今日
	Streak      int
	TasksDone   int
	TasksTotal  int
}

type WeeklyReporter interface {
	WeeklySummary(ctx context.Context, lineUserID string) (*WeeklyReport, error)
}

type ReportService struct {
	checkins *repository.CheckInRepository
	tasks    *repository.TaskRepository
	users    *repository.ReminderRepository
	timezone string
}

func NewReportService(checkins *repository.CheckInRepository, tasks *repository.TaskRepository, users *repository.ReminderRepository, timezone string) *ReportService {
	return &ReportService{checkins: checkins, tasks: tasks, users: users, timezone: timezone}
}

func (s *ReportService) WeeklySummary(ctx context.Context, lineUserID string) (*WeeklyReport, error) {
	user, err := s.users.GetOrCreateUser(ctx, lineUserID, s.timezone)
	if err != nil {
		return nil, fmt.Errorf("ユーザー取得に失敗: %w", err)
	}
	location, err := time.LoadLocation(orDefault(user.Timezone, s.timezone))
	if err != nil {
		location = time.UTC
	}
	dates, err := s.checkins.RecentDates(ctx, user.ID, 400)
	if err != nil {
		return nil, fmt.Errorf("チェックイン履歴の取得に失敗: %w", err)
	}
	dateSet := make(map[string]bool, len(dates))
	for _, d := range dates {
		dateSet[d] = true
	}

	today := time.Now().In(location)
	report := &WeeklyReport{Goal: user.Goal, Oshi: user.Oshi, Streak: computeStreakFromSet(dateSet, today)}
	for i := 0; i < 7; i++ {
		day := today.AddDate(0, 0, -(6 - i))
		report.CheckInDays[i] = dateSet[day.Format(dateLayout)]
	}

	tasks, err := s.tasks.ListByUser(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("タスク一覧の取得に失敗: %w", err)
	}
	for _, task := range tasks {
		report.TasksTotal++
		if task.Done {
			report.TasksDone++
		}
	}
	return report, nil
}

// DueUsers は前回の週間レポート送信からbefore以前(または未送信)のユーザーを返す。
func (s *ReportService) DueUsers(ctx context.Context, before time.Time, limit int) ([]model.User, error) {
	return s.users.FindDueForReport(ctx, before, limit)
}

func (s *ReportService) MarkReported(ctx context.Context, userID uint, at time.Time) error {
	return s.users.MarkReported(ctx, userID, at)
}
