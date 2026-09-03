package tool

import (
	"context"
	"testing"
)

type fakeScheduler struct {
	name, time, message string
}

func (f *fakeScheduler) SetDailyReminder(_ context.Context, _ string, name, timeOfDay, message string) error {
	f.name, f.time, f.message = name, timeOfDay, message
	return nil
}

func TestScheduleReminderTool(t *testing.T) {
	scheduler := &fakeScheduler{}
	tool := NewScheduleReminderTool(scheduler, "line-user")
	result, err := tool.Call(context.Background(), `{"name":"筋トレ","time":"19:30","message":"頑張ろう"}`)
	if err != nil {
		t.Fatal(err)
	}
	if scheduler.name != "筋トレ" || scheduler.time != "19:30" || result == "" {
		t.Fatalf("unexpected schedule: %#v result=%q", scheduler, result)
	}
}

func TestScheduleReminderToolTolerantOfSurroundingText(t *testing.T) {
	scheduler := &fakeScheduler{}
	tool := NewScheduleReminderTool(scheduler, "line-user")
	input := "```json\n{\"name\":\"筋トレ\",\"time\":\"19:30\",\"message\":\"頑張ろう\"}\n``` : 設定しました"
	if _, err := tool.Call(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	if scheduler.name != "筋トレ" || scheduler.time != "19:30" {
		t.Fatalf("unexpected schedule: %#v", scheduler)
	}
}

// ツールがerrorを返すとlangchaingoのagents.Executorが会話全体を中断してしまいリトライされない
// ため、JSONとして解釈できない入力(自由文など)でもerrorではなく言い直しを促す文章を返すこと。
func TestScheduleReminderToolHandlesNonJSONInputWithoutError(t *testing.T) {
	scheduler := &fakeScheduler{}
	tool := NewScheduleReminderTool(scheduler, "line-user")
	result, err := tool.Call(context.Background(), "毎日19時半に筋トレを通知してほしい")
	if err != nil {
		t.Fatalf("expected a textual observation, not a Go error: %v", err)
	}
	if result == "" {
		t.Fatal("expected guidance text for non-JSON input")
	}
}
