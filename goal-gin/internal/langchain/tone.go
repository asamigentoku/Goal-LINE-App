package langchain

import (
	"context"
	"fmt"
	"strings"

	"github.com/tmc/langchaingo/llms"
)

const maxToneRunes = 40

// InferTone は推しの名前から口調・性格イメージを一言で推定する。
// メッセージの語り口やリマインド文面に反映するための補助情報で、失敗しても致命的ではない。
func InferTone(ctx context.Context, llm llms.Model, oshi string) (string, error) {
	if llm == nil || strings.TrimSpace(oshi) == "" {
		return "", fmt.Errorf("推しの名前またはLLMが未設定です")
	}
	prompt := fmt.Sprintf(
		"次のキャラクター・アイドル・俳優「%s」の口調や性格イメージを、10文字程度の単語やフレーズだけで表してください。"+
			"説明文や記号、前置きは不要です。例: 元気で前向き / クールで的確 / 優しく寄り添う",
		oshi,
	)
	text, err := llms.GenerateFromSinglePrompt(ctx, llm, prompt)
	if err != nil {
		return "", err
	}
	tone := strings.TrimSpace(text)
	runes := []rune(tone)
	if len(runes) > maxToneRunes {
		tone = string(runes[:maxToneRunes])
	}
	return tone, nil
}
