package service

import (
	"context"
	"fmt"

	lctool "example.com/my-gin-app/internal/langchain/tool"
	"example.com/my-gin-app/internal/model"
	"example.com/my-gin-app/internal/repository"
)

type TaskService struct {
	repo     *repository.TaskRepository
	users    *repository.ReminderRepository
	timezone string
}

func NewTaskService(repo *repository.TaskRepository, users *repository.ReminderRepository, timezone string) *TaskService {
	return &TaskService{repo: repo, users: users, timezone: timezone}
}

func (s *TaskService) AddTask(ctx context.Context, lineUserID, title string) error {
	user, err := s.users.GetOrCreateUser(ctx, lineUserID, s.timezone)
	if err != nil {
		return fmt.Errorf("ユーザー取得に失敗: %w", err)
	}
	return s.repo.Create(ctx, &model.Task{UserID: user.ID, Title: title})
}

func (s *TaskService) ListTasks(ctx context.Context, lineUserID string) ([]lctool.TaskItem, error) {
	user, err := s.users.GetOrCreateUser(ctx, lineUserID, s.timezone)
	if err != nil {
		return nil, fmt.Errorf("ユーザー取得に失敗: %w", err)
	}
	tasks, err := s.repo.ListByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	items := make([]lctool.TaskItem, 0, len(tasks))
	for _, task := range tasks {
		items = append(items, lctool.TaskItem{ID: task.ID, Title: task.Title, Done: task.Done})
	}
	return items, nil
}

func (s *TaskService) CompleteTask(ctx context.Context, lineUserID string, taskID uint) (bool, error) {
	user, err := s.users.GetOrCreateUser(ctx, lineUserID, s.timezone)
	if err != nil {
		return false, fmt.Errorf("ユーザー取得に失敗: %w", err)
	}
	return s.repo.MarkDone(ctx, user.ID, taskID)
}
