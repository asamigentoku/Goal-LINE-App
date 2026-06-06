package service

import (
	"context"
	"fmt"
	"sync"

	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/tmc/langchaingo/chains"

	"example.com/my-gin-app/internal/client"
	lc "example.com/my-gin-app/internal/langchain"
	"example.com/my-gin-app/internal/model"
)

type LineService struct {
	geminiKey string
	ytbClient *client.YoutubeClient

	mu         sync.Mutex
	userStates map[string]*model.UserState

	imagesMu   sync.Mutex
	oshiImages map[string][]byte
}

func NewLineService(geminiKey string, ytbClient *client.YoutubeClient) *LineService {
	return &LineService{
		geminiKey:  geminiKey,
		ytbClient:  ytbClient,
		userStates: make(map[string]*model.UserState),
		oshiImages: make(map[string][]byte),
	}
}

func (s *LineService) ProcessText(ctx context.Context, userID, text string) (string, error) {
	s.mu.Lock()
	state, ok := s.userStates[userID]
	if !ok {
		state = &model.UserState{Phase: model.PhaseAskGoal}
		s.userStates[userID] = state
		s.mu.Unlock()
		return "こんにちは！目標達成サポートBotです。\nまず、あなたの目標を教えてください！", nil
	}
	s.mu.Unlock()

	switch state.Phase {
	case model.PhaseAskGoal:
		state.Goal = text
		state.Phase = model.PhaseAskOshi
		return fmt.Sprintf("「%s」という目標ですね！\n次に、あなたの推しを教えてください。\n（好きなキャラクター・アイドル・俳優など）", state.Goal), nil

	case model.PhaseAskOshi:
		state.Oshi = text
		executor, err := lc.NewExecutor(ctx, s.geminiKey, s.ytbClient, state.Goal, state.Oshi)
		if err != nil {
			return "", fmt.Errorf("エージェントの作成に失敗: %w", err)
		}
		state.Executor = executor
		state.Phase = model.PhaseAskImage
		return fmt.Sprintf("「%s」ですね！\n推しの画像を送ってください。チャット中のアイコンに設定します。", state.Oshi), nil

	case model.PhaseAskImage:
		return "画像を送ってください。テキストではなく画像ファイルをお願いします。", nil

	case model.PhaseChat:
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

func (s *LineService) StoreImage(userID string, imgBytes []byte, baseURL string) (string, error) {
	s.mu.Lock()
	state, ok := s.userStates[userID]
	s.mu.Unlock()

	if !ok || state.Phase != model.PhaseAskImage {
		return "", nil
	}

	s.imagesMu.Lock()
	s.oshiImages[userID] = imgBytes
	s.imagesMu.Unlock()

	if baseURL != "" {
		state.OshiImageURL = baseURL + "/image/" + userID
	}
	state.Phase = model.PhaseChat

	return fmt.Sprintf("画像を設定しました！\n目標: %s\n推し: %s\nさっそく始めましょう。何かお手伝いできることはありますか？", state.Goal, state.Oshi), nil
}

func (s *LineService) GetImage(userID string) ([]byte, bool) {
	s.imagesMu.Lock()
	defer s.imagesMu.Unlock()
	img, ok := s.oshiImages[userID]
	return img, ok
}

func (s *LineService) GetSender(userID string) *messaging.Sender {
	s.mu.Lock()
	state := s.userStates[userID]
	s.mu.Unlock()
	if state == nil || state.OshiImageURL == "" {
		return nil
	}
	return &messaging.Sender{
		Name:    state.Oshi,
		IconUrl: state.OshiImageURL,
	}
}
