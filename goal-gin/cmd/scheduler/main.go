package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"
	"time"

	"example.com/my-gin-app/internal/config"
	"example.com/my-gin-app/internal/database"
	"example.com/my-gin-app/internal/queue"
	"example.com/my-gin-app/internal/repository"
	"example.com/my-gin-app/internal/service"
	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("設定の読み込みに失敗: %v", err)
	}
	if err := cfg.ValidateScheduler(); err != nil {
		log.Fatalf("設定が不正です: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := database.NewSQLServerClient(cfg)
	if err != nil {
		log.Fatalf("SQL Serverへの接続に失敗: %v", err)
	}
	if err := database.Migrate(db); err != nil {
		log.Fatalf("DBマイグレーションに失敗: %v", err)
	}
	repo := repository.NewReminderRepository(db)
	checkInRepo := repository.NewCheckInRepository(db)
	taskRepo := repository.NewTaskRepository(db)
	reminderQueue, err := queue.NewAzureReminderQueue(ctx, cfg.AzureStorageConnection, cfg.AzureQueueName)
	if err != nil {
		log.Fatalf("Queueの初期化に失敗: %v", err)
	}
	line, err := messaging.NewMessagingApiAPI(cfg.LineChannelAccessToken)
	if err != nil {
		log.Fatalf("LINE APIクライアントの初期化に失敗: %v", err)
	}

	scheduler := service.NewScheduler(repo, reminderQueue)
	reports := service.NewReportService(checkInRepo, taskRepo, repo, cfg.Timezone)
	engagement := service.NewEngagementService(repo)

	reminderTicker := time.NewTicker(cfg.SchedulerInterval)
	defer reminderTicker.Stop()
	reportTicker := time.NewTicker(cfg.ReportInterval)
	defer reportTicker.Stop()
	engagementTicker := time.NewTicker(cfg.EngagementInterval)
	defer engagementTicker.Stop()

	for {
		count, err := scheduler.DispatchDue(ctx, time.Now())
		if err != nil && ctx.Err() == nil {
			log.Printf("通知スケジュール処理に失敗: %v", err)
		} else if count > 0 {
			log.Printf("%d件の通知をQueueへ登録しました", count)
		}
		select {
		case <-ctx.Done():
			return
		case <-reminderTicker.C:
		case <-reportTicker.C:
			if quotaHeadroomOK(line) {
				dispatchReports(ctx, reports, line, cfg.ReportInterval)
			}
		case <-engagementTicker.C:
			if quotaHeadroomOK(line) {
				dispatchEngagement(ctx, engagement, line, cfg.InactivityThreshold)
			}
		}
	}
}
