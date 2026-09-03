package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"example.com/my-gin-app/internal/client"
	lctool "example.com/my-gin-app/internal/langchain/tool"
	"example.com/my-gin-app/internal/model"
	"example.com/my-gin-app/internal/storage"
)

type fakeImageStore struct {
	images map[string]storage.Image
}

type fakeReminderManager struct{}

func (fakeReminderManager) EnsureDefault(context.Context, string) error                 { return nil }
func (fakeReminderManager) UpdateProfile(context.Context, string, string, string) error { return nil }
func (fakeReminderManager) UpdateTone(context.Context, string, string) error            { return nil }
func (fakeReminderManager) UpdateLastActive(context.Context, string) error              { return nil }
func (fakeReminderManager) SetDailyReminder(context.Context, string, string, string, string) error {
	return nil
}
func (fakeReminderManager) ChangeProfile(_ context.Context, _ string, goal, oshi, tone *string) (string, string, string, error) {
	var newGoal, newOshi, newTone string
	if goal != nil {
		newGoal = *goal
	}
	if oshi != nil {
		newOshi = *oshi
	}
	if tone != nil {
		newTone = *tone
	}
	return newGoal, newOshi, newTone, nil
}

type fakeTaskManager struct{}

func (fakeTaskManager) AddTask(context.Context, string, string) error { return nil }
func (fakeTaskManager) ListTasks(context.Context, string) ([]lctool.TaskItem, error) {
	return nil, nil
}
func (fakeTaskManager) CompleteTask(context.Context, string, uint) (bool, error) { return false, nil }

type fakeCheckInManager struct{}

func (fakeCheckInManager) RecordCheckIn(context.Context, string, string) (int, bool, error) {
	return 0, false, nil
}

type fakeWeeklyReporter struct{}

func (fakeWeeklyReporter) WeeklySummary(context.Context, string) (*WeeklyReport, error) {
	return &WeeklyReport{}, nil
}

func newTestLineService(images storage.ImageStore, reminders ReminderManager) *LineService {
	return NewLineService("gemini-key", client.NewYoutubeClient("youtube-key"), images, reminders, fakeTaskManager{}, fakeCheckInManager{}, fakeWeeklyReporter{})
}

func (f *fakeImageStore) Put(_ context.Context, key string, image storage.Image) error {
	f.images[key] = image
	return nil
}

func (f *fakeImageStore) Get(_ context.Context, key string) (storage.Image, error) {
	image, ok := f.images[key]
	if !ok {
		return storage.Image{}, storage.ErrNotFound
	}
	return image, nil
}

// 目標・推しの聞き出し自体はGeminiエージェント(chains.Call)が行うため、実APIキーなしでは
// 2通目以降の応答内容までは検証できない。ここでは初回メッセージでのセットアップ
// (EnsureDefault呼び出し・Onboardingフェーズへの遷移・Executorの生成)のみを検証する。
func TestProcessTextStartsOnboardingAndAttachesExecutor(t *testing.T) {
	svc := newTestLineService(&fakeImageStore{images: map[string]storage.Image{}}, fakeReminderManager{})

	reply, err := svc.ProcessText(context.Background(), "user-1", "最初のメッセージ")
	if err != nil || !strings.Contains(reply, "目標を教えて") {
		t.Fatalf("unexpected first reply: reply=%q err=%v", reply, err)
	}

	session, ok := svc.userStates["user-1"]
	if !ok {
		t.Fatal("expected a session to be created")
	}
	if session.state.Phase != model.PhaseOnboarding {
		t.Fatalf("expected onboarding phase, got %q", session.state.Phase)
	}
	if session.state.Executor == nil {
		t.Fatal("expected an executor to be attached on the first message")
	}
}

func TestProcessTextAsksForImageWhileWaiting(t *testing.T) {
	svc := newTestLineService(&fakeImageStore{images: map[string]storage.Image{}}, fakeReminderManager{})
	svc.userStates["user-1"] = &userSession{state: model.UserState{
		Phase: model.PhaseAskImage,
		Goal:  "Goを学ぶ",
		Oshi:  "ゴーファー",
	}}

	reply, err := svc.ProcessText(context.Background(), "user-1", "テキストです")
	if err != nil || !strings.Contains(reply, "画像を送ってください") {
		t.Fatalf("unexpected reply while waiting for image: reply=%q err=%v", reply, err)
	}
}

func TestStoreAndGetImage(t *testing.T) {
	images := &fakeImageStore{images: map[string]storage.Image{}}
	svc := newTestLineService(images, fakeReminderManager{})
	svc.userStates["user-1"] = &userSession{state: model.UserState{
		Phase: model.PhaseAskImage,
		Goal:  "Goを学ぶ",
		Oshi:  "ゴーファー",
	}}

	reply, err := svc.StoreImage(context.Background(), "user-1", []byte("image-data"), "https://example.com")
	if err != nil || !strings.Contains(reply, "画像を設定しました") {
		t.Fatalf("unexpected store result: reply=%q err=%v", reply, err)
	}
	image, err := svc.GetImage(context.Background(), "user-1")
	if err != nil || string(image.Data) != "image-data" {
		t.Fatalf("unexpected stored image: image=%q err=%v", image.Data, err)
	}
	sender := svc.GetSender("user-1")
	if sender == nil || sender.Name != "ゴーファー" || sender.IconUrl != "https://example.com/image/user-1" {
		t.Fatalf("unexpected sender: %#v", sender)
	}
}

func TestGetMissingImage(t *testing.T) {
	svc := newTestLineService(&fakeImageStore{images: map[string]storage.Image{}}, fakeReminderManager{})
	_, err := svc.GetImage(context.Background(), "missing")
	if !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
