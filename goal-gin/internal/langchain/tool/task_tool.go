package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// TaskItem はタスク管理系ツール/サービス間でやり取りする最小限のタスク表現。
type TaskItem struct {
	ID    uint
	Title string
	Done  bool
}

type TaskManager interface {
	AddTask(ctx context.Context, lineUserID, title string) error
	ListTasks(ctx context.Context, lineUserID string) ([]TaskItem, error)
	CompleteTask(ctx context.Context, lineUserID string, taskID uint) (bool, error)
}

type ManageTasksTool struct {
	tasks      TaskManager
	lineUserID string
}

type manageTasksInput struct {
	Action string `json:"action"`
	Title  string `json:"title"`
}

func NewManageTasksTool(tasks TaskManager, lineUserID string) *ManageTasksTool {
	return &ManageTasksTool{tasks: tasks, lineUserID: lineUserID}
}

func (t *ManageTasksTool) Name() string { return "manage_tasks" }

func (t *ManageTasksTool) Description() string {
	return `ロードマップの手順やユーザーがやるべきことをタスクとして保存・一覧表示する時に使う。` +
		`inputはJSONで {"action":"add","title":"英単語を10個覚える"} または {"action":"list"} の形式。` +
		`ロードマップを提示した後にユーザーが「タスクにして」等と言ったら、各ステップごとにaddを呼び出して個別に保存する。`
}

// Call はエラーをほぼ返さない。langchaingoのagents.Executorはtoolがerrorを返すと
// 会話全体を中断しリトライされないため、入力不備はAIが読んで言い直せる文章として返す。
func (t *ManageTasksTool) Call(ctx context.Context, input string) (string, error) {
	jsonInput, ok := extractJSONObject(input)
	if !ok {
		return `inputはJSONのみで返してください。形式: {"action":"add","title":"..."} または {"action":"list"}`, nil
	}
	var request manageTasksInput
	if err := json.Unmarshal([]byte(jsonInput), &request); err != nil {
		return fmt.Sprintf(`inputのJSONが不正です(%s)。形式: {"action":"add","title":"..."} または {"action":"list"}`, err), nil
	}
	switch request.Action {
	case "add":
		title := strings.TrimSpace(request.Title)
		if title == "" {
			return "titleを指定してください。", nil
		}
		if err := t.tasks.AddTask(ctx, t.lineUserID, title); err != nil {
			return fmt.Sprintf("タスクの追加に失敗しました: %s", err), nil
		}
		return fmt.Sprintf("タスク「%s」を追加しました。", title), nil
	case "list":
		items, err := t.tasks.ListTasks(ctx, t.lineUserID)
		if err != nil {
			return fmt.Sprintf("タスク一覧の取得に失敗しました: %s", err), nil
		}
		if len(items) == 0 {
			return "タスクはまだ登録されていません。", nil
		}
		var sb strings.Builder
		for _, item := range items {
			mark := "未完了"
			if item.Done {
				mark = "完了"
			}
			fmt.Fprintf(&sb, "・[%s] %s\n", mark, item.Title)
		}
		return sb.String(), nil
	default:
		return "actionはaddまたはlistを指定してください。", nil
	}
}
