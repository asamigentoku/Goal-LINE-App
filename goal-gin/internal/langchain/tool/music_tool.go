package tool

import (
	"context"
	"fmt"
	"strings"

	"example.com/my-gin-app/internal/client"
)

type MusicSearchTool struct {
	ytbClient *client.YoutubeClient
}

func NewMusicSearchTool(ytbClient *client.YoutubeClient) *MusicSearchTool {
	return &MusicSearchTool{ytbClient: ytbClient}
}

func (t *MusicSearchTool) Name() string { return "music_search" }
func (t *MusicSearchTool) Description() string {
	return "ユーザーを励ましたい・モチベーションを上げたい時に、目標に合った応援ソングやBGMをYouTubeで検索する。inputに「目標 応援ソング」などのキーワードを入力する。"
}
func (t *MusicSearchTool) Call(ctx context.Context, input string) (string, error) {
	videos, err := t.ytbClient.Search(ctx, input+" 応援 BGM モチベーション", 3)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, v := range videos {
		fmt.Fprintf(&sb, "・%s\n%s\n", v.Title, v.URL)
	}
	return sb.String(), nil
}
