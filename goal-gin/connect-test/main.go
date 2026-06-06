package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
	"github.com/spf13/viper"
	"github.com/tmc/langchaingo/agents"
	"github.com/tmc/langchaingo/chains"
	"github.com/tmc/langchaingo/llms"
	"github.com/tmc/langchaingo/llms/googleai"
	lcmemory "github.com/tmc/langchaingo/memory"
	"github.com/tmc/langchaingo/tools"
)

type Config struct {
	LineChannelSecret      string
	LineChannelAccessToken string
	GeminiAPIKey           string
	YouTubeAPIKey          string
	BaseURL                string
	Port                   string
}

const (
	phaseAskGoal  = "ask_goal"
	phaseAskOshi  = "ask_oshi"
	phaseAskImage = "ask_image"
	phaseChat     = "chat"
)

type UserState struct {
	Phase        string
	Goal         string
	Oshi         string
	OshiImageURL string
	Executor     *agents.Executor
}

var (
	userStates = make(map[string]*UserState)
	mu         sync.Mutex

	oshiImages = make(map[string][]byte)
	imagesMu   sync.Mutex
)

func loadConfig() (*Config, error) {
	_, srcFile, _, _ := runtime.Caller(0)
	envPath := filepath.Join(filepath.Dir(srcFile), ".env")
	if err := godotenv.Load(envPath); err != nil {
		log.Printf("[debug] godotenv.Load エラー: %v", err)
	}
	viper.SetDefault("PORT", "8080")
	viper.AutomaticEnv()
	return &Config{
		LineChannelSecret:      viper.GetString("LINE_CHANNEL_SECRET"),
		LineChannelAccessToken: viper.GetString("LINE_CHANNEL_ACCESS_TOKEN"),
		GeminiAPIKey:           viper.GetString("GEMINI_API_KEY"),
		YouTubeAPIKey:          viper.GetString("YOUTUBE_API_KEY"),
		BaseURL:                viper.GetString("BASE_URL"),
		Port:                   viper.GetString("PORT"),
	}, nil
}

func userIDFromSource(source webhook.SourceInterface) string {
	switch s := source.(type) {
	case webhook.UserSource:
		return s.UserId
	case webhook.GroupSource:
		return s.UserId
	case webhook.RoomSource:
		return s.UserId
	}
	return ""
}

// YouTubeTool は学習・解説動画を検索するツール。
type YouTubeTool struct {
	APIKey string
}

func (t *YouTubeTool) Name() string { return "youtube_search" }
func (t *YouTubeTool) Description() string {
	return "ユーザーが迷っている・行き詰まっている・学習動画を求めている時にYouTubeで関連動画を検索する。inputに検索キーワードを入力する。"
}
func (t *YouTubeTool) Call(ctx context.Context, input string) (string, error) {
	return youtubeSearchResult(ctx, t.APIKey, input)
}

// MusicSearchTool はモチベーション向上のための応援ソング・BGM を検索するツール。
type MusicSearchTool struct {
	APIKey string
}

func (t *MusicSearchTool) Name() string { return "music_search" }
func (t *MusicSearchTool) Description() string {
	return "ユーザーを励ましたい・モチベーションを上げたい時に、目標に合った応援ソングやBGMをYouTubeで検索する。inputに「目標 応援ソング」などのキーワードを入力する。"
}
func (t *MusicSearchTool) Call(ctx context.Context, input string) (string, error) {
	return youtubeSearchResult(ctx, t.APIKey, input+" 応援 BGM モチベーション")
}

// RoadmapTool は目標達成のステップを生成するツール。
type RoadmapTool struct {
	LLM llms.Model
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

func youtubeSearchResult(ctx context.Context, apiKey, query string) (string, error) {
	videos, err := searchYouTube(ctx, apiKey, query, 3)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, v := range videos {
		fmt.Fprintf(&sb, "・%s\n%s\n", v.Title, v.URL)
	}
	return sb.String(), nil
}

type youTubeVideo struct {
	Title string
	URL   string
}

type youTubeSearchResponse struct {
	Items []struct {
		ID struct {
			VideoID string `json:"videoId"`
		} `json:"id"`
		Snippet struct {
			Title string `json:"title"`
		} `json:"snippet"`
	} `json:"items"`
}

func searchYouTube(ctx context.Context, apiKey, query string, maxResults int) ([]youTubeVideo, error) {
	params := url.Values{}
	params.Set("part", "snippet")
	params.Set("q", query)
	params.Set("type", "video")
	params.Set("maxResults", fmt.Sprintf("%d", maxResults))
	params.Set("key", apiKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://www.googleapis.com/youtube/v3/search?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result youTubeSearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	videos := make([]youTubeVideo, 0, len(result.Items))
	for _, item := range result.Items {
		if item.ID.VideoID == "" {
			continue
		}
		videos = append(videos, youTubeVideo{
			Title: item.Snippet.Title,
			URL:   "https://www.youtube.com/watch?v=" + item.ID.VideoID,
		})
	}
	return videos, nil
}

func newExecutor(ctx context.Context, geminiAPIKey, youtubeAPIKey, goal, oshi string) (*agents.Executor, error) {
	llm, err := googleai.New(ctx,
		googleai.WithAPIKey(geminiAPIKey),
		googleai.WithDefaultModel("gemini-3.1-flash-lite"),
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
	agentTools := []tools.Tool{
		&YouTubeTool{APIKey: youtubeAPIKey},
		&MusicSearchTool{APIKey: youtubeAPIKey},
		&RoadmapTool{LLM: llm},
	}
	executor := agents.NewExecutor(
		agents.NewConversationalAgent(llm, agentTools, agentOpts...),
		agentOpts...,
	)

	return executor, nil
}

func handleTextMessage(ctx context.Context, geminiAPIKey, youtubeAPIKey, userID, text string) (string, error) {
	mu.Lock()
	state, ok := userStates[userID]
	if !ok {
		state = &UserState{Phase: phaseAskGoal}
		userStates[userID] = state
		mu.Unlock()
		return "こんにちは！目標達成サポートBotです。\nまず、あなたの目標を教えてください！", nil
	}
	mu.Unlock()

	switch state.Phase {
	case phaseAskGoal:
		state.Goal = text
		state.Phase = phaseAskOshi
		return fmt.Sprintf("「%s」という目標ですね！\n次に、あなたの推しを教えてください。\n（好きなキャラクター・アイドル・俳優など）", state.Goal), nil

	case phaseAskOshi:
		state.Oshi = text
		executor, err := newExecutor(ctx, geminiAPIKey, youtubeAPIKey, state.Goal, state.Oshi)
		if err != nil {
			return "", fmt.Errorf("エージェントの作成に失敗: %w", err)
		}
		state.Executor = executor
		state.Phase = phaseAskImage
		return fmt.Sprintf("「%s」ですね！\n推しの画像を送ってください。チャット中のアイコンに設定します。", state.Oshi), nil

	case phaseAskImage:
		return "画像を送ってください。テキストではなく画像ファイルをお願いします。", nil

	case phaseChat:
		result, err := chains.Call(ctx, state.Executor, map[string]any{"input": text})
		if err != nil {
			return "", fmt.Errorf("AI応答の生成に失敗: %w", err)
		}
		reply, ok := result["output"].(string)
		if !ok || reply == "" {
			return "返答を生成できませんでした", nil
		}
		return reply, nil
	}

	return "", nil
}

func handleImageMessage(_ context.Context, blobClient *messaging.MessagingApiBlobAPI, baseURL, userID, messageID string) (string, error) {
	mu.Lock()
	state, ok := userStates[userID]
	mu.Unlock()

	if !ok || state.Phase != phaseAskImage {
		return "", nil
	}

	resp, err := blobClient.GetMessageContent(messageID)
	if err != nil {
		return "", fmt.Errorf("画像の取得に失敗: %w", err)
	}
	defer resp.Body.Close()

	imgBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("画像の読み込みに失敗: %w", err)
	}

	imagesMu.Lock()
	oshiImages[userID] = imgBytes
	imagesMu.Unlock()

	if baseURL != "" {
		state.OshiImageURL = baseURL + "/image/" + userID
	}
	state.Phase = phaseChat

	return fmt.Sprintf("画像を設定しました！\n目標: %s\n推し: %s\nさっそく始めましょう。何かお手伝いできることはありますか？", state.Goal, state.Oshi), nil
}

const lineMaxChars = 4500

// splitMessages splits text into multiple LINE messages if it exceeds the character limit.
// LINE allows up to 5 messages per reply.
func splitMessages(text string, sender *messaging.Sender) []messaging.MessageInterface {
	runes := []rune(text)
	var msgs []messaging.MessageInterface
	for len(runes) > 0 && len(msgs) < 5 {
		end := len(runes)
		if end > lineMaxChars {
			end = lineMaxChars
			// break at newline if possible
			for i := end; i > lineMaxChars-200; i-- {
				if runes[i-1] == '\n' {
					end = i
					break
				}
			}
		}
		msgs = append(msgs, messaging.TextMessage{
			Text:   string(runes[:end]),
			Sender: sender,
		})
		runes = runes[end:]
	}
	return msgs
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("設定の読み込みに失敗: %v", err)
	}
	if cfg.LineChannelSecret == "" || cfg.LineChannelAccessToken == "" {
		log.Fatal("LINE_CHANNEL_SECRET と LINE_CHANNEL_ACCESS_TOKEN を設定してください")
	}
	if cfg.GeminiAPIKey == "" {
		log.Fatal("GEMINI_API_KEY を設定してください")
	}

	bot, err := messaging.NewMessagingApiAPI(cfg.LineChannelAccessToken)
	if err != nil {
		log.Fatalf("LINE API クライアントの初期化に失敗: %v", err)
	}

	blobClient, err := messaging.NewMessagingApiBlobAPI(cfg.LineChannelAccessToken)
	if err != nil {
		log.Fatalf("LINE Blob API クライアントの初期化に失敗: %v", err)
	}

	r := gin.Default()

	r.GET("/image/:userID", func(c *gin.Context) {
		userID := c.Param("userID")
		imagesMu.Lock()
		img, ok := oshiImages[userID]
		imagesMu.Unlock()
		if !ok {
			c.Status(http.StatusNotFound)
			return
		}
		c.Data(http.StatusOK, http.DetectContentType(img), img)
	})

	r.POST("/callback", func(c *gin.Context) {
		cb, err := webhook.ParseRequest(cfg.LineChannelSecret, c.Request)
		if err != nil {
			if err == webhook.ErrInvalidSignature {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid signature"})
			} else {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Internal server error"})
			}
			return
		}

		// LINE のタイムアウト前に即座に 200 を返す
		c.JSON(http.StatusOK, gin.H{"status": "ok"})

		// AI 処理は HTTP リクエストと切り離した context で非同期実行
		go func() {
			ctx := context.Background()
			for _, event := range cb.Events {
				switch e := event.(type) {
				case webhook.MessageEvent:
					userID := userIDFromSource(e.Source)
					if userID == "" {
						continue
					}

					var replyText string

					switch message := e.Message.(type) {
					case webhook.TextMessageContent:
						replyText, err = handleTextMessage(ctx, cfg.GeminiAPIKey, cfg.YouTubeAPIKey, userID, message.Text)
						if err != nil {
							log.Printf("handleTextMessage エラー: %v", err)
							replyText = "エラーが発生しました。もう一度お試しください。"
						}

					case webhook.ImageMessageContent:
						replyText, err = handleImageMessage(ctx, blobClient, cfg.BaseURL, userID, message.Id)
						if err != nil {
							log.Printf("handleImageMessage エラー: %v", err)
							replyText = "画像の処理に失敗しました。もう一度お試しください。"
						}
					}

					if replyText == "" {
						continue
					}

					mu.Lock()
					state := userStates[userID]
					mu.Unlock()

					var sender *messaging.Sender
					if state != nil && state.OshiImageURL != "" {
						sender = &messaging.Sender{
							Name:    state.Oshi,
							IconUrl: state.OshiImageURL,
						}
					}

					_, err = bot.ReplyMessage(&messaging.ReplyMessageRequest{
						ReplyToken: e.ReplyToken,
						Messages:   splitMessages(replyText, sender),
					})
					if err != nil {
						log.Printf("返信の送信に失敗: %v", err)
					}
				}
			}
		}()
	})

	r.Run(":" + cfg.Port)
}
