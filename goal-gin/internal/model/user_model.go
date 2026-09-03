package model

import (
	"time"

	"github.com/tmc/langchaingo/agents"
	"github.com/tmc/langchaingo/llms"
	"gorm.io/gorm"
)

const (
	// PhaseOnboarding: 目標・推しをまだ両方は把握しておらず、AIとの自然な会話とFunction Calling
	// (update_profile)で聞き出している段階。
	PhaseOnboarding = "onboarding"
	PhaseAskImage   = "ask_image"
	PhaseChat       = "chat"
)

// UserState はリクエスト間のインメモリランタイム状態。Executor/LLMはDB保存不可。
type UserState struct {
	Phase        string
	Goal         string
	Oshi         string
	Tone         string
	OshiImageURL string
	Executor     *agents.Executor
	LLM          llms.Model
}

// User はGORMでDBに永続化するモデル。
type User struct {
	gorm.Model
	LineUserID   string `gorm:"size:64;uniqueIndex;not null"`
	Phase        string `gorm:"not null;default:'onboarding'"`
	Goal         string
	Oshi         string
	OshiImageURL string
	Tone         string `gorm:"size:64"`
	Timezone     string `gorm:"not null;default:'Asia/Tokyo'"`
	LastActiveAt time.Time
	LastNudgedAt *time.Time
	LastReportAt *time.Time
}

// CheckIn はユーザーの1日1回の達成報告。UserID+Dateで日次の重複を防ぐ。
type CheckIn struct {
	gorm.Model
	UserID uint   `gorm:"not null;uniqueIndex:uidx_user_checkin_date"`
	Date   string `gorm:"size:10;not null;uniqueIndex:uidx_user_checkin_date"` // ユーザーTZでのYYYY-MM-DD
	Source string `gorm:"size:16;not null;default:'postback'"`                 // postback | photo
	User   User   `gorm:"constraint:OnDelete:CASCADE"`
}

// Task はロードマップ等から作られるサブタスク。
type Task struct {
	gorm.Model
	UserID   uint   `gorm:"not null;index"`
	Title    string `gorm:"size:255;not null"`
	Done     bool   `gorm:"not null;default:false;index"`
	Position int    `gorm:"not null;default:0"`
	User     User   `gorm:"constraint:OnDelete:CASCADE"`
}

type ReminderSchedule struct {
	gorm.Model
	UserID    uint   `gorm:"not null;uniqueIndex:uidx_user_schedule"`
	Name      string `gorm:"size:128;not null;uniqueIndex:uidx_user_schedule"`
	TimeOfDay string `gorm:"size:5;not null"`
	Timezone  string `gorm:"not null"`
	Message   string
	Enabled   bool      `gorm:"not null;default:true;index"`
	NextRunAt time.Time `gorm:"not null;index"`
	User      User      `gorm:"constraint:OnDelete:CASCADE"`
}

type Notification struct {
	gorm.Model
	ScheduleID  uint      `gorm:"not null;index"`
	UserID      uint      `gorm:"not null;index"`
	DedupKey    string    `gorm:"size:191;not null;uniqueIndex"`
	ScheduledAt time.Time `gorm:"not null"`
	Status      string    `gorm:"not null;index"`
	SentAt      *time.Time
	LastError   string
}

const (
	NotificationPending = "pending"
	NotificationQueued  = "queued"
	NotificationSent    = "sent"
	NotificationFailed  = "failed"
)
