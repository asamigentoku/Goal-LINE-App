package repository

import (
	"context"

	"example.com/my-gin-app/internal/model"
	"gorm.io/gorm"
)

type TaskRepository struct {
	db *gorm.DB
}

func NewTaskRepository(db *gorm.DB) *TaskRepository {
	return &TaskRepository{db: db}
}

func (r *TaskRepository) Create(ctx context.Context, task *model.Task) error {
	return r.db.WithContext(ctx).Create(task).Error
}

func (r *TaskRepository) ListByUser(ctx context.Context, userID uint) ([]model.Task, error) {
	var tasks []model.Task
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Order("position, id").Find(&tasks).Error
	return tasks, err
}

func (r *TaskRepository) MarkDone(ctx context.Context, userID, taskID uint) (bool, error) {
	tx := r.db.WithContext(ctx).Model(&model.Task{}).
		Where("id = ? AND user_id = ?", taskID, userID).
		Update("done", true)
	return tx.RowsAffected > 0, tx.Error
}
