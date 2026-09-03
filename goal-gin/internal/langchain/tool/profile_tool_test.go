package tool

import (
	"context"
	"testing"
)

type fakeProfileChanger struct {
	gotGoal, gotOshi, gotTone *string
}

func (f *fakeProfileChanger) ChangeProfile(_ context.Context, _ string, goal, oshi, tone *string) (string, string, string, error) {
	f.gotGoal, f.gotOshi, f.gotTone = goal, oshi, tone
	newGoal, newOshi, newTone := "元の目標", "元の推し", "元の口調"
	if goal != nil {
		newGoal = *goal
	}
	if oshi != nil {
		newOshi = *oshi
	}
	if tone != nil {
		newTone = *tone
	}
	return newGoal, newOshi, newTone, nil
}

func TestUpdateProfileToolOnlyChangesProvidedFields(t *testing.T) {
	changer := &fakeProfileChanger{}
	var notifiedGoal, notifiedOshi, notifiedTone string
	tool := NewUpdateProfileTool(changer, "line-user", func(_ context.Context, goal, oshi, tone string) {
		notifiedGoal, notifiedOshi, notifiedTone = goal, oshi, tone
	})

	result, err := tool.Call(context.Background(), `{"goal":"TOEIC900点","oshi":""}`)
	if err != nil {
		t.Fatal(err)
	}
	if changer.gotGoal == nil || *changer.gotGoal != "TOEIC900点" || changer.gotOshi != nil || changer.gotTone != nil {
		t.Fatalf("unexpected change request: goal=%v oshi=%v tone=%v", changer.gotGoal, changer.gotOshi, changer.gotTone)
	}
	if notifiedGoal != "TOEIC900点" || notifiedOshi != "元の推し" || notifiedTone != "元の口調" || result == "" {
		t.Fatalf("unexpected callback/result: goal=%q oshi=%q tone=%q result=%q", notifiedGoal, notifiedOshi, notifiedTone, result)
	}
}

// ツールはerrorを返すとlangchaingoのagents.Executorが会話全体を中断してしまうため、
// 入力不備はerrorではなくAIが読んで言い直せる文章として返す。
func TestUpdateProfileToolRequiresAtLeastOneField(t *testing.T) {
	tool := NewUpdateProfileTool(&fakeProfileChanger{}, "line-user", nil)
	result, err := tool.Call(context.Background(), `{"goal":"","oshi":""}`)
	if err != nil {
		t.Fatalf("expected a textual observation, not a Go error: %v", err)
	}
	if result == "" {
		t.Fatal("expected guidance text when no field is specified")
	}
}

func TestUpdateProfileToolHandlesNonJSONInputWithoutError(t *testing.T) {
	tool := NewUpdateProfileTool(&fakeProfileChanger{}, "line-user", nil)
	result, err := tool.Call(context.Background(), "推しはミクちゃんにしたよ")
	if err != nil {
		t.Fatalf("expected a textual observation, not a Go error: %v", err)
	}
	if result == "" {
		t.Fatal("expected guidance text for non-JSON input")
	}
}
