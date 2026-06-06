package main

import (
	"context"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"

	"example.com/my-gin-app/internal/client"
	"example.com/my-gin-app/internal/config"
	"example.com/my-gin-app/internal/handler"
	"example.com/my-gin-app/internal/service"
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

	ytbClient := client.NewYoutubeClient(cfg.YouTubeAPIKey)
	svc := service.NewLineService(cfg.GeminiAPIKey, ytbClient)
	lineHandler := handler.NewLineHandler(bot, blobClient, cfg.BaseURL, svc)

	r := gin.Default()

	r.GET("/image/:userID", func(c *gin.Context) {
		img, ok := lineHandler.GetImage(c.Param("userID"))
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

		c.JSON(http.StatusOK, gin.H{"status": "ok"})

		go func() {
			ctx := context.Background()
			for _, event := range cb.Events {
				e, ok := event.(webhook.MessageEvent)
				if !ok {
					continue
				}
				userID := userIDFromSource(e.Source)
				if userID == "" {
					continue
				}

				var replyText string
				switch message := e.Message.(type) {
				case webhook.TextMessageContent:
					replyText, err = lineHandler.HandleTextMessage(ctx, userID, message.Text)
					if err != nil {
						log.Printf("handleTextMessage エラー: %v", err)
						replyText = "エラーが発生しました。もう一度お試しください。"
					}
				case webhook.ImageMessageContent:
					replyText, err = lineHandler.HandleImageMessage(ctx, userID, message.Id)
					if err != nil {
						log.Printf("handleImageMessage エラー: %v", err)
						replyText = "画像の処理に失敗しました。もう一度お試しください。"
					}
				}

				if replyText == "" {
					continue
				}

				lineHandler.Reply(e.ReplyToken, replyText, lineHandler.GetSender(userID))
			}
		}()
	})

	r.Run(":" + cfg.Port)
}
