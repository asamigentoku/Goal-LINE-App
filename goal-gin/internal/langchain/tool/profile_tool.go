package tool

import (
	"context"
	"encoding/json"
	"fmt"
)

type ProfileChanger interface {
	ChangeProfile(ctx context.Context, lineUserID string, goal, oshi, tone *string) (newGoal, newOshi, newTone string, err error)
}

// AgentReminders はGeminiエージェントが呼び出すリマインド・プロフィール系ツールが必要とする依存をまとめたもの。
type AgentReminders interface {
	ReminderScheduler
	ProfileChanger
}

type UpdateProfileTool struct {
	changer    ProfileChanger
	lineUserID string
	onChanged  func(ctx context.Context, goal, oshi, tone string)
}

type updateProfileInput struct {
	Goal string `json:"goal"`
	Oshi string `json:"oshi"`
	Tone string `json:"tone"`
}

func NewUpdateProfileTool(changer ProfileChanger, lineUserID string, onChanged func(ctx context.Context, goal, oshi, tone string)) *UpdateProfileTool {
	return &UpdateProfileTool{changer: changer, lineUserID: lineUserID, onChanged: onChanged}
}

func (t *UpdateProfileTool) Name() string { return "update_profile" }

func (t *UpdateProfileTool) Description() string {
	return `ユーザーが目標・推し(名前)・推しの口調イメージを変更・新規判明した時に使う。` +
		`inputはJSONで {"goal":"新しい目標","oshi":"新しい推し","tone":"新しい口調イメージ"} の形式。変更しない項目は空文字("")のままにする。`
}

// Call はエラーをほぼ返さない。理由はschedule_tool.goのCallのコメントを参照。
func (t *UpdateProfileTool) Call(ctx context.Context, input string) (string, error) {
	jsonInput, ok := extractJSONObject(input)
	if !ok {
		return `inputはJSONのみで返してください。形式: {"goal":"...","oshi":"...","tone":"..."} (変更しない項目は空文字)`, nil
	}
	var request updateProfileInput
	if err := json.Unmarshal([]byte(jsonInput), &request); err != nil {
		return fmt.Sprintf(`inputのJSONが不正です(%s)。形式: {"goal":"...","oshi":"...","tone":"..."} (変更しない項目は空文字)`, err), nil
	}
	var goalPtr, oshiPtr, tonePtr *string
	if request.Goal != "" {
		goalPtr = &request.Goal
	}
	if request.Oshi != "" {
		oshiPtr = &request.Oshi
	}
	if request.Tone != "" {
		tonePtr = &request.Tone
	}
	if goalPtr == nil && oshiPtr == nil && tonePtr == nil {
		return "goal・oshi・toneのいずれかを指定してください。", nil
	}

	newGoal, newOshi, newTone, err := t.changer.ChangeProfile(ctx, t.lineUserID, goalPtr, oshiPtr, tonePtr)
	if err != nil {
		return fmt.Sprintf("プロフィールの更新に失敗しました: %s", err), nil
	}
	if t.onChanged != nil {
		t.onChanged(ctx, newGoal, newOshi, newTone)
	}
	return fmt.Sprintf("プロフィールを更新しました。\n目標: %s\n推し: %s", newGoal, newOshi), nil
}
