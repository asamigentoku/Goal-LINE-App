package main

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"

	"example.com/my-gin-app/internal/client"
	"example.com/my-gin-app/internal/config"
	"example.com/my-gin-app/internal/database"
	"example.com/my-gin-app/internal/handler"
	"example.com/my-gin-app/internal/repository"
	"example.com/my-gin-app/internal/service"
	"example.com/my-gin-app/internal/storage"
)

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

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("設定の読み込みに失敗: %v", err)
	}
	if err := cfg.ValidateAPI(); err != nil {
		log.Fatalf("設定が不正です: %v", err)
	}
	bot, err := messaging.NewMessagingApiAPI(cfg.LineChannelAccessToken)
	if err != nil {
		log.Fatalf("LINE API クライアントの初期化に失敗: %v", err)
	}
	blobClient, err := messaging.NewMessagingApiBlobAPI(cfg.LineChannelAccessToken)
	if err != nil {
		log.Fatalf("LINE Blob API クライアントの初期化に失敗: %v", err)
	}

	ytbClient := client.NewYoutubeClient(cfg.YouTubeAPIKey)
	db, err := database.NewSQLServerClient(cfg)
	if err != nil {
		log.Fatalf("SQL Serverへの接続に失敗: %v", err)
	}
	if err := database.Migrate(db); err != nil {
		log.Fatalf("DBマイグレーションに失敗: %v", err)
	}
	reminderRepository := repository.NewReminderRepository(db)
	checkInRepository := repository.NewCheckInRepository(db)
	taskRepository := repository.NewTaskRepository(db)
	reminderService := service.NewReminderService(reminderRepository, cfg.Timezone)
	checkInService := service.NewCheckInService(checkInRepository, reminderRepository, cfg.Timezone)
	taskService := service.NewTaskService(taskRepository, reminderRepository, cfg.Timezone)
	reportService := service.NewReportService(checkInRepository, taskRepository, reminderRepository, cfg.Timezone)
	imageStore, err := storage.NewAzureBlobImageStore(context.Background(), cfg.AzureStorageConnection, cfg.AzureBlobContainer)
	if err != nil {
		log.Fatalf("画像ストレージの初期化に失敗: %v", err)
	}
	svc := service.NewLineService(cfg.GeminiAPIKey, ytbClient, imageStore, reminderService, taskService, checkInService, reportService)
	lineHandler := handler.NewLineHandler(bot, blobClient, cfg.BaseURL, svc, cfg.RichMenuIDMain)

	r := gin.Default()

	r.GET("/image/:userID", func(c *gin.Context) {
		img, contentType, err := lineHandler.GetImage(c.Request.Context(), c.Param("userID"))
		if err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				c.Status(http.StatusNotFound)
			} else {
				log.Printf("画像の取得に失敗: %v", err)
				c.Status(http.StatusInternalServerError)
			}
			return
		}
		c.Data(http.StatusOK, contentType, img)
	})

	r.POST("/callback", func(c *gin.Context) {
		cb, err := webhook.ParseRequest(cfg.LineChannelSecret, c.Request)
		if err != nil {
			if errors.Is(err, webhook.ErrInvalidSignature) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid signature"})
			} else {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Internal server error"})
			}
			return
		}

		c.JSON(http.StatusOK, gin.H{"status": "ok"})

		go func() {
			ctx := context.Background()
			for _, event := range cb.Events {
				switch e := event.(type) {
				case webhook.MessageEvent:
					userID := userIDFromSource(e.Source)
					if userID == "" {
						continue
					}
					switch message := e.Message.(type) {
					case webhook.TextMessageContent:
						replyText, handleErr := lineHandler.HandleTextMessage(ctx, userID, message.Text)
						if handleErr != nil {
							log.Printf("handleTextMessage エラー: %v", handleErr)
							replyText = "エラーが発生しました。もう一度お試しください。"
						}
						if replyText != "" {
							lineHandler.Reply(e.ReplyToken, replyText, lineHandler.GetSender(userID))
						}
					case webhook.ImageMessageContent:
						result, handleErr := lineHandler.HandleImageMessage(ctx, userID, message.Id)
						if handleErr != nil {
							log.Printf("handleImageMessage エラー: %v", handleErr)
							lineHandler.Reply(e.ReplyToken, "画像の処理に失敗しました。もう一度お試しください。", lineHandler.GetSender(userID))
							continue
						}
						lineHandler.ReplyImageResult(e.ReplyToken, userID, result)
					}
				case webhook.PostbackEvent:
					userID := userIDFromSource(e.Source)
					if userID == "" {
						continue
					}
					messages, handleErr := lineHandler.HandlePostback(ctx, userID, e.Postback.Data)
					if handleErr != nil {
						log.Printf("handlePostback エラー: %v", handleErr)
						lineHandler.Reply(e.ReplyToken, "処理に失敗しました。もう一度お試しください。", lineHandler.GetSender(userID))
						continue
					}
					lineHandler.ReplyMulti(e.ReplyToken, messages)
				}
			}
		}()
	})

	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("HTTPサーバーが終了しました: %v", err)
	}
}
