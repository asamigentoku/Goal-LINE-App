package tool

import (
	"context"
	"fmt"
	"strings"

	"example.com/my-gin-app/internal/client"
)

type YouTubeTool struct {
	ytbClient *client.YoutubeClient
}

func NewYouTubeTool(ytbClient *client.YoutubeClient) *YouTubeTool {
	return &YouTubeTool{ytbClient: ytbClient}
}

func (t *YouTubeTool) Name() string { return "youtube_search" }
func (t *YouTubeTool) Description() string {
	return "ユーザーが迷っている・行き詰まっている・学習動画を求めている時にYouTubeで関連動画を検索する。inputに検索キーワードを入力する。"
}
func (t *YouTubeTool) Call(ctx context.Context, input string) (string, error) {
	videos, err := t.ytbClient.Search(ctx, input, 3)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, v := range videos {
		fmt.Fprintf(&sb, "・%s\n%s\n", v.Title, v.URL)
	}
	return sb.String(), nil
}
