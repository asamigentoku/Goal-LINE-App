package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"example.com/my-gin-app/internal/model"
)

type UserRepository interface {
	FindByLineUserID(ctx context.Context, lineUserID string) (*model.User, error)
	Save(ctx context.Context, user *model.User) error
}

type userRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) UserRepository {
	return &userRepository{db: db}
}

func (r *userRepository) FindByLineUserID(ctx context.Context, lineUserID string) (*model.User, error) {
	var user model.User
	err := r.db.WithContext(ctx).Where("line_user_id = ?", lineUserID).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) Save(ctx context.Context, user *model.User) error {
	return r.db.WithContext(ctx).Save(user).Error
}
