package service

import (
	"context"
	"fmt"
	"time"

	"example.com/my-gin-app/internal/model"
	"example.com/my-gin-app/internal/queue"
	"example.com/my-gin-app/internal/repository"
)

type Scheduler struct {
	repository *repository.ReminderRepository
	queue      queue.ReminderQueue
}

func NewScheduler(repository *repository.ReminderRepository, reminderQueue queue.ReminderQueue) *Scheduler {
	return &Scheduler{repository: repository, queue: reminderQueue}
}

func (s *Scheduler) DispatchDue(ctx context.Context, now time.Time) (int, error) {
	schedules, err := s.repository.FindDue(ctx, now.UTC(), 100)
	if err != nil {
		return 0, err
	}
	dispatched := 0
	for i := range schedules {
		schedule := &schedules[i]
		dedupKey := fmt.Sprintf("%d:%s", schedule.ID, schedule.NextRunAt.UTC().Format(time.RFC3339))
		notification := &model.Notification{
			ScheduleID: schedule.ID, UserID: schedule.UserID, DedupKey: dedupKey,
			ScheduledAt: schedule.NextRunAt, Status: model.NotificationPending,
		}
		created, err := s.repository.CreateNotification(ctx, notification)
		if err != nil {
			return dispatched, err
		}
		if !created {
			notification, err = s.repository.FindNotificationByDedupKey(ctx, dedupKey)
			if err != nil {
				return dispatched, err
			}
		}

		message := schedule.Message
		if message == "" {
			message = "今日も目標に向かって頑張ろう！"
		}
		if schedule.User.Oshi != "" {
			message = schedule.User.Oshi + "からのメッセージ：\n" + message
		}
		job := queue.ReminderJob{
			NotificationID: notification.ID,
			LineUserID:     schedule.User.LineUserID,
			Oshi:           schedule.User.Oshi,
			ImageURL:       schedule.User.OshiImageURL,
			Message:        message,
		}
		if notification.Status != model.NotificationQueued && notification.Status != model.NotificationSent {
			if err := s.queue.Enqueue(ctx, job); err != nil {
				if created {
					_ = s.repository.DeleteNotification(ctx, notification.ID)
				}
				return dispatched, err
			}
			if err := s.repository.UpdateNotification(ctx, notification.ID, model.NotificationQueued, ""); err != nil {
				return dispatched, err
			}
		}
		location, err := time.LoadLocation(schedule.Timezone)
		if err != nil {
			return dispatched, err
		}
		next := nextOccurrence(schedule.NextRunAt.Add(time.Minute), schedule.TimeOfDay, location)
		if err := s.repository.AdvanceSchedule(ctx, schedule.ID, next); err != nil {
			return dispatched, err
		}
		dispatched++
	}
	return dispatched, nil
}
