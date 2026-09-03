package service

import (
	"context"
	"fmt"

	"example.com/my-gin-app/internal/model"
	"example.com/my-gin-app/internal/queue"
	"example.com/my-gin-app/internal/repository"
	"github.com/google/uuid"
	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

type ReminderWorker struct {
	repository *repository.ReminderRepository
	queue      queue.ReminderQueue
	line       *messaging.MessagingApiAPI
}

func NewReminderWorker(repository *repository.ReminderRepository, reminderQueue queue.ReminderQueue, line *messaging.MessagingApiAPI) *ReminderWorker {
	return &ReminderWorker{repository: repository, queue: reminderQueue, line: line}
}

func (w *ReminderWorker) RunOnce(ctx context.Context) (bool, error) {
	message, err := w.queue.Receive(ctx)
	if err != nil || message == nil {
		return false, err
	}
	status, err := w.repository.NotificationStatus(ctx, message.Job.NotificationID)
	if err != nil {
		return true, err
	}
	if status == model.NotificationSent {
		return true, w.queue.Delete(ctx, message)
	}

	var sender *messaging.Sender
	if message.Job.Oshi != "" && message.Job.ImageURL != "" {
		sender = &messaging.Sender{Name: message.Job.Oshi, IconUrl: message.Job.ImageURL}
	}
	_, err = w.line.PushMessage(&messaging.PushMessageRequest{
		To: message.Job.LineUserID,
		Messages: []messaging.MessageInterface{messaging.TextMessage{
			Text: message.Job.Message, Sender: sender,
		}},
	}, uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprint(message.Job.NotificationID))).String())
	if err != nil {
		_ = w.repository.UpdateNotification(ctx, message.Job.NotificationID, model.NotificationFailed, err.Error())
		return true, fmt.Errorf("LINE Push送信に失敗: %w", err)
	}
	if err := w.repository.UpdateNotification(ctx, message.Job.NotificationID, model.NotificationSent, ""); err != nil {
		return true, err
	}
	return true, w.queue.Delete(ctx, message)
}
