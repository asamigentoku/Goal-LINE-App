package langchain

import (
	"context"
	"fmt"

	"example.com/my-gin-app/internal/client"
	"example.com/my-gin-app/internal/langchain/tool"
	"github.com/tmc/langchaingo/agents"
	"github.com/tmc/langchaingo/llms/googleai"
	lcmemory "github.com/tmc/langchaingo/memory"
	lctools "github.com/tmc/langchaingo/tools"
)

func NewExecutor(ctx context.Context, geminiAPIKey string, ytbClient *client.YoutubeClient, goal, oshi string) (*agents.Executor, error) {
	llm, err := googleai.New(ctx,
		googleai.WithAPIKey(geminiAPIKey),
		googleai.WithDefaultModel("gemini-2.0-flash-lite"),
	)
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf(
		"あなたはユーザーの目標達成を助けるフレンドリーなアシスタントです。\n"+
			"ユーザーの目標: %s\n"+
			"ユーザーの推し: %s\n"+
			"推しのキャラクターや雰囲気を参考にしながら、目標達成に向けてサポートしてください。\n"+
			"通常の返答は3文以内で簡潔にしてください。ただし、ロードマップや動画一覧を提示する場合は省略せず完全に表示してください。\n"+
			"状況に応じて以下のツールを使ってください:\n"+
			"- youtube_search: 学習方法が分からない・具体的なやり方を知りたい時\n"+
			"- music_search: 落ち込んでいる・もっと頑張りたいと言っている時\n"+
			"- roadmap_creator: 何から始めればいいか分からない・全体の流れを知りたい時",
		goal, oshi,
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
	}
	executor := agents.NewExecutor(
		agents.NewConversationalAgent(llm, agentTools, agentOpts...),
		agentOpts...,
	)
	return executor, nil
}
