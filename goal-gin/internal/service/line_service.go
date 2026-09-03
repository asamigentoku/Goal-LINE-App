package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"
	"sync"

	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/tmc/langchaingo/chains"
	"github.com/tmc/langchaingo/llms"

	"example.com/my-gin-app/internal/client"
	lc "example.com/my-gin-app/internal/langchain"
	lctool "example.com/my-gin-app/internal/langchain/tool"
	"example.com/my-gin-app/internal/model"
	"example.com/my-gin-app/internal/storage"
)

type LineService struct {
	geminiKey string
	ytbClient *client.YoutubeClient
	images    storage.ImageStore
	reminders ReminderManager
	tasks     lctool.TaskManager
	checkins  CheckInManager
	reports   WeeklyReporter

	mu         sync.RWMutex
	userStates map[string]*userSession
}

type ReminderManager interface {
	EnsureDefault(ctx context.Context, lineUserID string) error
	UpdateProfile(ctx context.Context, lineUserID, goal, oshi string) error
	UpdateTone(ctx context.Context, lineUserID, tone string) error
	UpdateLastActive(ctx context.Context, lineUserID string) error
	lctool.AgentReminders
}

type userSession struct {
	mu    sync.Mutex
	state model.UserState
}

// ImageResult はProcessImageの結果。KindはonboardingでOshi画像の初回設定、photoでチャット中の進捗写真。
type ImageResult struct {
	Text      string
	Kind      string
	Streak    int
	Milestone bool
}

func NewLineService(
	geminiKey string,
	ytbClient *client.YoutubeClient,
	images storage.ImageStore,
	reminders ReminderManager,
	tasks lctool.TaskManager,
	checkins CheckInManager,
	reports WeeklyReporter,
) *LineService {
	return &LineService{
		geminiKey:  geminiKey,
		ytbClient:  ytbClient,
		images:     images,
		reminders:  reminders,
		tasks:      tasks,
		checkins:   checkins,
		reports:    reports,
		userStates: make(map[string]*userSession),
	}
}

func (s *LineService) ProcessText(ctx context.Context, userID, text string) (string, error) {
	session, created := s.session(userID)
	if created {
		if err := s.reminders.EnsureDefault(ctx, userID); err != nil {
			return "", err
		}
		session.mu.Lock()
		defer session.mu.Unlock()
		state := &session.state
		if err := s.attachExecutor(ctx, userID, state); err != nil {
			return "", err
		}
		return "こんにちは！目標達成サポートBotです。\nまずは、達成したい目標を教えてください。あわせて応援してほしい推し（好きなキャラクター・アイドル・俳優など）も教えてもらえると嬉しいです！", nil
	}

	session.mu.Lock()
	defer session.mu.Unlock()
	state := &session.state

	if state.Phase == model.PhaseAskImage {
		return "画像を送ってください。テキストではなく画像ファイルをお願いします。", nil
	}

	if err := s.reminders.UpdateLastActive(ctx, userID); err != nil {
		return "", err
	}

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

// attachExecutor はGeminiエージェントを生成しstateへ紐付ける。目標・推しは会話とFunction Calling
// (update_profile)によって埋まっていき、両方判明した時点でAskImageへ遷移する。
// その遷移時、口調イメージが未設定なら推しの名前から自動で推定して保存する。
func (s *LineService) attachExecutor(ctx context.Context, userID string, state *model.UserState) error {
	executor, llm, err := lc.NewExecutor(ctx, s.geminiKey, s.ytbClient, s.reminders, s.tasks, userID, state.Goal, state.Oshi, state.Tone, func(cbCtx context.Context, goal, oshi, tone string) {
		state.Goal = goal
		state.Oshi = oshi
		if tone != "" {
			state.Tone = tone
		}
		if state.Phase == model.PhaseOnboarding && state.Goal != "" && state.Oshi != "" {
			if state.Tone == "" {
				if inferred, ierr := lc.InferTone(cbCtx, state.LLM, state.Oshi); ierr == nil && inferred != "" {
					state.Tone = inferred
					_ = s.reminders.UpdateTone(cbCtx, userID, inferred)
				}
			}
			state.Phase = model.PhaseAskImage
		}
	})
	if err != nil {
		return fmt.Errorf("エージェントの作成に失敗: %w", err)
	}
	state.Executor = executor
	state.LLM = llm
	return nil
}

func (s *LineService) session(userID string) (*userSession, bool) {
	s.mu.RLock()
	session, ok := s.userStates[userID]
	s.mu.RUnlock()
	if ok {
		return session, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if session, ok = s.userStates[userID]; ok {
		return session, false
	}
	session = &userSession{state: model.UserState{Phase: model.PhaseOnboarding}}
	s.userStates[userID] = session
	return session, true
}

// ProcessImage は画像メッセージをフェーズに応じて処理する。
// PhaseAskImage: オンボーディング中の推し画像として保存する。
// PhaseChat: 進捗写真として扱い、Gemini Visionで推しからのコメントを生成しつつチェックインを記録する。
func (s *LineService) ProcessImage(ctx context.Context, userID string, imgBytes []byte, baseURL string) (*ImageResult, error) {
	s.mu.RLock()
	session, ok := s.userStates[userID]
	s.mu.RUnlock()
	if !ok {
		return &ImageResult{}, nil
	}

	session.mu.Lock()
	defer session.mu.Unlock()
	state := &session.state

	switch state.Phase {
	case model.PhaseAskImage:
		text, err := s.storeImageLocked(ctx, userID, imgBytes, baseURL, state)
		if err != nil {
			return nil, err
		}
		return &ImageResult{Text: text, Kind: "onboarding"}, nil
	case model.PhaseChat:
		comment, streak, milestone, err := s.analyzePhotoLocked(ctx, userID, imgBytes, state)
		if err != nil {
			return nil, err
		}
		return &ImageResult{Text: comment, Kind: "photo", Streak: streak, Milestone: milestone}, nil
	default:
		return &ImageResult{}, nil
	}
}

// StoreImage は後方互換のため残す(オンボーディング画像アップロード専用)。
func (s *LineService) StoreImage(ctx context.Context, userID string, imgBytes []byte, baseURL string) (string, error) {
	s.mu.RLock()
	session, ok := s.userStates[userID]
	s.mu.RUnlock()
	if !ok {
		return "", nil
	}

	session.mu.Lock()
	defer session.mu.Unlock()
	state := &session.state
	if state.Phase != model.PhaseAskImage {
		return "", nil
	}
	return s.storeImageLocked(ctx, userID, imgBytes, baseURL, state)
}

func (s *LineService) storeImageLocked(ctx context.Context, userID string, imgBytes []byte, baseURL string, state *model.UserState) (string, error) {
	if err := s.images.Put(ctx, imageKey(userID), storage.Image{
		Data:        imgBytes,
		ContentType: http.DetectContentType(imgBytes),
	}); err != nil {
		return "", err
	}

	if baseURL != "" {
		state.OshiImageURL = baseURL + "/image/" + userID
	}
	state.Phase = model.PhaseChat

	return fmt.Sprintf("画像を設定しました！\n目標: %s\n推し: %s\nさっそく始めましょう。何かお手伝いできることはありますか？", state.Goal, state.Oshi), nil
}

func (s *LineService) analyzePhotoLocked(ctx context.Context, userID string, imgBytes []byte, state *model.UserState) (comment string, streak int, milestone bool, err error) {
	if state.LLM == nil {
		return "", 0, false, fmt.Errorf("LLMが初期化されていません")
	}
	contentType := http.DetectContentType(imgBytes)
	prompt := fmt.Sprintf(
		"あなたは推し「%s」（口調イメージ: %s）です。ユーザーの目標「%s」に関する進捗写真が送られてきました。"+
			"写真の内容を踏まえて、推しらしく2文以内で励ましてください。",
		orDefault(state.Oshi, "推し"), orDefault(state.Tone, "フレンドリー"), orDefault(state.Goal, "目標"),
	)
	resp, genErr := state.LLM.GenerateContent(ctx, []llms.MessageContent{
		{
			Role: llms.ChatMessageTypeHuman,
			Parts: []llms.ContentPart{
				llms.BinaryPart(contentType, imgBytes),
				llms.TextPart(prompt),
			},
		},
	})
	if genErr != nil || len(resp.Choices) == 0 {
		return "", 0, false, fmt.Errorf("画像の分析に失敗: %w", genErr)
	}
	comment = strings.TrimSpace(resp.Choices[0].Content)

	streak, milestone, err = s.checkins.RecordCheckIn(ctx, userID, "photo")
	if err != nil {
		return "", 0, false, err
	}
	return comment, streak, milestone, nil
}

func (s *LineService) GetImage(ctx context.Context, userID string) (storage.Image, error) {
	return s.images.Get(ctx, imageKey(userID))
}

func imageKey(userID string) string {
	return fmt.Sprintf("users/%x/oshi-image", sha256.Sum256([]byte(userID)))
}

func (s *LineService) GetSender(userID string) *messaging.Sender {
	s.mu.RLock()
	session := s.userStates[userID]
	s.mu.RUnlock()
	if session == nil {
		return nil
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	if session.state.OshiImageURL == "" {
		return nil
	}
	return &messaging.Sender{
		Name:    session.state.Oshi,
		IconUrl: session.state.OshiImageURL,
	}
}

// RecordCheckIn はPostback「今日やった」から呼ばれるチェックイン記録の入口。
func (s *LineService) RecordCheckIn(ctx context.Context, userID string) (streak int, milestone bool, err error) {
	return s.checkins.RecordCheckIn(ctx, userID, "postback")
}

func (s *LineService) ListTasks(ctx context.Context, userID string) ([]lctool.TaskItem, error) {
	return s.tasks.ListTasks(ctx, userID)
}

func (s *LineService) CompleteTask(ctx context.Context, userID string, taskID uint) (bool, error) {
	return s.tasks.CompleteTask(ctx, userID, taskID)
}

func (s *LineService) WeeklySummary(ctx context.Context, userID string) (*WeeklyReport, error) {
	return s.reports.WeeklySummary(ctx, userID)
}
