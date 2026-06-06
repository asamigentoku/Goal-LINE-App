package tool

import (
	"context"
	"fmt"

	"github.com/tmc/langchaingo/llms"
)

type RoadmapTool struct {
	LLM llms.Model
}

func NewRoadmapTool(llm llms.Model) *RoadmapTool {
	return &RoadmapTool{LLM: llm}
}

func (t *RoadmapTool) Name() string { return "roadmap_creator" }
func (t *RoadmapTool) Description() string {
	return "ユーザーが目標達成の具体的な手順を知りたい時に、ロードマップを作成する。inputに目標を入力する。"
}
func (t *RoadmapTool) Call(ctx context.Context, input string) (string, error) {
	prompt := fmt.Sprintf(
		"以下の目標を達成するための具体的なロードマップを5〜7ステップで作成してください。\n目標: %s\n\n各ステップを番号付きで簡潔に記述してください。",
		input,
	)
	return llms.GenerateFromSinglePrompt(ctx, t.LLM, prompt)
}
