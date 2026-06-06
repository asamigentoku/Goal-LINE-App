package model

import (
	"github.com/tmc/langchaingo/agents"
	"gorm.io/gorm"
)

const (
	PhaseAskGoal  = "ask_goal"
	PhaseAskOshi  = "ask_oshi"
	PhaseAskImage = "ask_image"
	PhaseChat     = "chat"
)

// UserState はリクエスト間のインメモリランタイム状態。ExecutorはDB保存不可。
type UserState struct {
	Phase        string
	Goal         string
	Oshi         string
	OshiImageURL string
	Executor     *agents.Executor
}

// User はGORMでDBに永続化するモデル。
type User struct {
	gorm.Model
	LineUserID   string `gorm:"uniqueIndex;not null"`
	Phase        string `gorm:"not null;default:'ask_goal'"`
	Goal         string
	Oshi         string
	OshiImageURL string
}
