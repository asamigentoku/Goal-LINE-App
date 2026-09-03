package langchain

import (
	"context"
	"fmt"
	"strings"

	"example.com/my-gin-app/internal/client"
	"example.com/my-gin-app/internal/langchain/tool"
	"github.com/tmc/langchaingo/agents"
	"github.com/tmc/langchaingo/llms"
	"github.com/tmc/langchaingo/llms/googleai"
	lcmemory "github.com/tmc/langchaingo/memory"
	lctools "github.com/tmc/langchaingo/tools"
)

func NewExecutor(
	ctx context.Context,
	geminiAPIKey string,
	ytbClient *client.YoutubeClient,
	reminders tool.AgentReminders,
	tasks tool.TaskManager,
	lineUserID, goal, oshi, tone string,
	onProfileChanged func(ctx context.Context, goal, oshi, tone string),
) (*agents.Executor, llms.Model, error) {
	llm, err := googleai.New(ctx,
		googleai.WithAPIKey(geminiAPIKey),
		googleai.WithDefaultModel("gemini-3.5-flash-lite"),
	)
	if err != nil {
		return nil, nil, err
	}

	goalDisplay := orDisplayDefault(goal)
	oshiDisplay := orDisplayDefault(oshi)
	toneDisplay := orDisplayDefault(tone)
	prefix := fmt.Sprintf(
		"あなたはユーザーの目標達成を、推し(好きなキャラクター・アイドル・俳優など)と一緒に応援するフレンドリーなアシスタントです。\n"+
			"現在のユーザーの目標: %s\n"+
			"現在のユーザーの推し: %s\n"+
			"推しの口調イメージ: %s\n"+
			"目標または推しが(未設定)の場合は、雑談の中で自然に聞き出し、判明した時点で必ずupdate_profileツールで保存してください。両方判明したら、続けて推しの画像を送ってもらうよう案内してください。\n"+
			"ユーザーが推しの口調イメージ(例: 語尾・一人称など)を教えてくれた場合も、update_profileツールで保存してください。\n"+
			"推しのキャラクターや口調イメージを参考にしながら、目標達成に向けてサポートしてください。\n"+
			"通常の返答は3文以内で簡潔にしてください。ただし、ロードマップや動画一覧を提示する場合は省略せず完全に表示してください。\n"+
			"状況に応じて以下のツールを使ってください:\n"+
			"- youtube_search: 学習方法が分からない・具体的なやり方を知りたい時\n"+
			"- music_search: 落ち込んでいる・もっと頑張りたいと言っている時\n"+
			"- roadmap_creator: 何から始めればいいか分からない・全体の流れを知りたい時\n"+
			"- schedule_daily_reminder: 毎日決まった時刻の予定や応援通知を頼まれた時\n"+
			"- update_profile: 目標・推し(名前)・推しの口調イメージが新しく判明した・変更したいと言われた時\n"+
			"- manage_tasks: ロードマップの手順を個別タスクとして保存したい・タスク一覧を確認したい時",
		goalDisplay, oshiDisplay, toneDisplay,
	)

	memory := lcmemory.NewConversationTokenBuffer(llm, 2000)

	agentOpts := []agents.Option{
		agents.WithMemory(memory),
		agents.WithPromptPrefix(prefix),
		agents.WithMaxIterations(3),
	}
	agentTools := []lctools.Tool{
		tool.NewYouTubeTool(ytbClient),
		tool.NewMusicSearchTool(ytbClient),
		tool.NewRoadmapTool(llm),
		tool.NewScheduleReminderTool(reminders, lineUserID),
		tool.NewUpdateProfileTool(reminders, lineUserID, onProfileChanged),
		tool.NewManageTasksTool(tasks, lineUserID),
	}
	executor := agents.NewExecutor(
		agents.NewConversationalAgent(llm, agentTools, agentOpts...),
		agentOpts...,
	)
	return executor, llm, nil
}

func orDisplayDefault(v string) string {
	if strings.TrimSpace(v) == "" {
		return "(未設定)"
	}
	return v
}
