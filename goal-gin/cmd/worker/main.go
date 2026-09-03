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
	if err := cfg.ValidateWorker(); err != nil {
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
	reminderQueue, err := queue.NewAzureReminderQueue(ctx, cfg.AzureStorageConnection, cfg.AzureQueueName)
	if err != nil {
		log.Fatalf("Queueの初期化に失敗: %v", err)
	}
	line, err := messaging.NewMessagingApiAPI(cfg.LineChannelAccessToken)
	if err != nil {
		log.Fatalf("LINE APIクライアントの初期化に失敗: %v", err)
	}
	worker := service.NewReminderWorker(repo, reminderQueue, line)

	for ctx.Err() == nil {
		processed, err := worker.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			log.Printf("通知処理に失敗: %v", err)
		}
		if !processed || err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(cfg.WorkerPollInterval):
			}
		}
	}
}
