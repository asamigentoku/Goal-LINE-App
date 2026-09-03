package tool

import (
	"context"
	"strings"
	"testing"
)

type fakeTaskManager struct {
	added []string
	items []TaskItem
}

func (f *fakeTaskManager) AddTask(_ context.Context, _, title string) error {
	f.added = append(f.added, title)
	return nil
}

func (f *fakeTaskManager) ListTasks(context.Context, string) ([]TaskItem, error) {
	return f.items, nil
}

func (f *fakeTaskManager) CompleteTask(context.Context, string, uint) (bool, error) {
	return true, nil
}

func TestManageTasksToolAddsTask(t *testing.T) {
	tasks := &fakeTaskManager{}
	tool := NewManageTasksTool(tasks, "line-user")

	result, err := tool.Call(context.Background(), `{"action":"add","title":"英単語を10個覚える"}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks.added) != 1 || tasks.added[0] != "英単語を10個覚える" {
		t.Fatalf("unexpected added tasks: %#v", tasks.added)
	}
	if !strings.Contains(result, "英単語を10個覚える") {
		t.Fatalf("unexpected result: %q", result)
	}
}

func TestManageTasksToolListsTasks(t *testing.T) {
	tasks := &fakeTaskManager{items: []TaskItem{
		{ID: 1, Title: "英単語を10個覚える", Done: false},
		{ID: 2, Title: "ロードマップを作る", Done: true},
	}}
	tool := NewManageTasksTool(tasks, "line-user")

	result, err := tool.Call(context.Background(), `{"action":"list"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "英単語を10個覚える") || !strings.Contains(result, "ロードマップを作る") {
		t.Fatalf("unexpected result: %q", result)
	}
}

func TestManageTasksToolListEmptyIsFriendly(t *testing.T) {
	tool := NewManageTasksTool(&fakeTaskManager{}, "line-user")
	result, err := tool.Call(context.Background(), `{"action":"list"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "登録されていません") {
		t.Fatalf("unexpected result for empty task list: %q", result)
	}
}

// ツールはerrorを返すとlangchaingoのagents.Executorが会話全体を中断してしまうため、
// 入力不備はerrorではなくAIが読んで言い直せる文章として返す(profile_tool_test.goと同様)。
func TestManageTasksToolHandlesNonJSONInputWithoutError(t *testing.T) {
	tool := NewManageTasksTool(&fakeTaskManager{}, "line-user")
	result, err := tool.Call(context.Background(), "タスクにして")
	if err != nil {
		t.Fatalf("expected a textual observation, not a Go error: %v", err)
	}
	if result == "" {
		t.Fatal("expected guidance text for non-JSON input")
	}
}

func TestManageTasksToolRequiresTitleForAdd(t *testing.T) {
	tool := NewManageTasksTool(&fakeTaskManager{}, "line-user")
	result, err := tool.Call(context.Background(), `{"action":"add","title":""}`)
	if err != nil {
		t.Fatalf("expected a textual observation, not a Go error: %v", err)
	}
	if !strings.Contains(result, "title") {
		t.Fatalf("expected guidance about missing title, got %q", result)
	}
}
