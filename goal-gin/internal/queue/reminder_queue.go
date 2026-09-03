package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azqueue"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azqueue/queueerror"
)

type ReminderJob struct {
	NotificationID uint   `json:"notificationId"`
	LineUserID     string `json:"lineUserId"`
	Oshi           string `json:"oshi"`
	ImageURL       string `json:"imageUrl"`
	Message        string `json:"message"`
}

type Message struct {
	ID         string
	PopReceipt string
	Job        ReminderJob
}

type ReminderQueue interface {
	Enqueue(ctx context.Context, job ReminderJob) error
	Receive(ctx context.Context) (*Message, error)
	Delete(ctx context.Context, message *Message) error
}

type AzureReminderQueue struct {
	client *azqueue.QueueClient
}

func NewAzureReminderQueue(ctx context.Context, connectionString, queueName string) (*AzureReminderQueue, error) {
	client, err := azqueue.NewQueueClientFromConnectionString(connectionString, queueName, nil)
	if err != nil {
		return nil, fmt.Errorf("azure Queueクライアント初期化失敗: %w", err)
	}
	if _, err := client.Create(ctx, nil); err != nil && !queueerror.HasCode(err, queueerror.QueueAlreadyExists) {
		return nil, fmt.Errorf("azure Queue %q 準備失敗: %w", queueName, err)
	}
	return &AzureReminderQueue{client: client}, nil
}

func (q *AzureReminderQueue) Enqueue(ctx context.Context, job ReminderJob) error {
	payload, err := json.Marshal(job)
	if err != nil {
		return err
	}
	_, err = q.client.EnqueueMessage(ctx, string(payload), nil)
	return err
}

func (q *AzureReminderQueue) Receive(ctx context.Context) (*Message, error) {
	visibilityTimeout := int32((2 * time.Minute).Seconds())
	response, err := q.client.DequeueMessage(ctx, &azqueue.DequeueMessageOptions{VisibilityTimeout: &visibilityTimeout})
	if err != nil {
		return nil, err
	}
	if len(response.Messages) == 0 {
		return nil, nil
	}
	raw := response.Messages[0]
	var job ReminderJob
	if err := json.Unmarshal([]byte(pointerValue(raw.MessageText)), &job); err != nil {
		return nil, fmt.Errorf("queueメッセージが不正です: %w", err)
	}
	return &Message{ID: pointerValue(raw.MessageID), PopReceipt: pointerValue(raw.PopReceipt), Job: job}, nil
}

func (q *AzureReminderQueue) Delete(ctx context.Context, message *Message) error {
	_, err := q.client.DeleteMessage(ctx, message.ID, message.PopReceipt, nil)
	return err
}

func pointerValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
