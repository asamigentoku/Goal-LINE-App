package database

import (
	"fmt"

	"example.com/my-gin-app/internal/config"
	"example.com/my-gin-app/internal/model"
	"gorm.io/driver/sqlserver"
	"gorm.io/gorm"
)

func NewSQLServerClient(cfg *config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(sqlserver.Open(cfg.DatabaseDSN), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("failed to connect database: %w", err)
	}
	return db, nil
}

func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&model.User{},
		&model.ReminderSchedule{},
		&model.Notification{},
		&model.CheckIn{},
		&model.Task{},
	)
}
