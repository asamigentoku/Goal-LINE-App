package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type ReminderScheduler interface {
	SetDailyReminder(ctx context.Context, lineUserID, name, timeOfDay, message string) error
}

type ScheduleReminderTool struct {
	scheduler  ReminderScheduler
	lineUserID string
}

type scheduleReminderInput struct {
	Name    string `json:"name"`
	Time    string `json:"time"`
	Message string `json:"message"`
}

func NewScheduleReminderTool(scheduler ReminderScheduler, lineUserID string) *ScheduleReminderTool {
	return &ScheduleReminderTool{scheduler: scheduler, lineUserID: lineUserID}
}

func (t *ScheduleReminderTool) Name() string { return "schedule_daily_reminder" }

func (t *ScheduleReminderTool) Description() string {
	return `ユーザーが毎日の予定や通知時刻を指定した時に使う。inputはJSONで {"name":"筋トレ","time":"19:30","message":"筋トレの時間だよ。頑張ろう！"} の形式。timeは24時間制HH:MM。`
}

// Call はエラーをほぼ返さない。langchaingoのagents.Executorはtoolがerrorを返すと
// 会話全体を中断してしまいリトライされないため、入力不正やSetDailyReminderの検証エラーは
// 文章としてobservationに乗せ、AIが自分で言い直せるようにする。
func (t *ScheduleReminderTool) Call(ctx context.Context, input string) (string, error) {
	jsonInput, ok := extractJSONObject(input)
	if !ok {
		return `inputはJSONのみで返してください。形式: {"name":"筋トレ","time":"19:30","message":"筋トレの時間だよ。頑張ろう！"}`, nil
	}
	var request scheduleReminderInput
	if err := json.Unmarshal([]byte(jsonInput), &request); err != nil {
		return fmt.Sprintf(`inputのJSONが不正です(%s)。形式: {"name":"筋トレ","time":"19:30","message":"筋トレの時間だよ。頑張ろう！"}`, err), nil
	}
	if err := t.scheduler.SetDailyReminder(ctx, t.lineUserID, request.Name, request.Time, request.Message); err != nil {
		return fmt.Sprintf("予定の設定に失敗しました: %s", err), nil
	}
	return fmt.Sprintf("毎日%sに「%s」の通知を設定しました。", request.Time, request.Name), nil
}

// extractJSONObject はLLMが前後に説明文やコードフェンスを付けて返した場合でも、
// 最初の"{"から対応する最後の"}"までを抜き出してJSONオブジェクトとして扱えるようにする。
// "{"/"}"が見つからない場合はfalseを返す。
func extractJSONObject(input string) (string, bool) {
	start := strings.IndexByte(input, '{')
	end := strings.LastIndexByte(input, '}')
	if start == -1 || end == -1 || end < start {
		return "", false
	}
	return input[start : end+1], true
}
