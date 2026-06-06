package handler

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"

	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"

	"example.com/my-gin-app/internal/service"
)

const lineMaxChars = 4500

type LineHandler struct {
	bot        *messaging.MessagingApiAPI
	blobClient *messaging.MessagingApiBlobAPI
	baseURL    string
	svc        *service.LineService
}

func NewLineHandler(
	bot *messaging.MessagingApiAPI,
	blobClient *messaging.MessagingApiBlobAPI,
	baseURL string,
	svc *service.LineService,
) *LineHandler {
	return &LineHandler{
		bot:        bot,
		blobClient: blobClient,
		baseURL:    baseURL,
		svc:        svc,
	}
}

func (h *LineHandler) HandleTextMessage(ctx context.Context, userID, text string) (string, error) {
	return h.svc.ProcessText(ctx, userID, text)
}

func (h *LineHandler) HandleImageMessage(ctx context.Context, userID, messageID string) (string, error) {
	resp, err := h.blobClient.GetMessageContent(messageID)
	if err != nil {
		return "", fmt.Errorf("画像の取得に失敗: %w", err)
	}
	defer resp.Body.Close()

	imgBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("画像の読み込みに失敗: %w", err)
	}

	return h.svc.StoreImage(userID, imgBytes, h.baseURL)
}

func (h *LineHandler) GetImage(userID string) ([]byte, bool) {
	return h.svc.GetImage(userID)
}

func (h *LineHandler) GetSender(userID string) *messaging.Sender {
	return h.svc.GetSender(userID)
}

func (h *LineHandler) Reply(replyToken, replyText string, sender *messaging.Sender) {
	_, err := h.bot.ReplyMessage(&messaging.ReplyMessageRequest{
		ReplyToken: replyToken,
		Messages:   splitMessages(replyText, sender),
	})
	if err != nil {
		log.Printf("返信の送信に失敗: %v", err)
	}
}

func (h *LineHandler) ServeImage(userID string, w http.ResponseWriter) {
	img, ok := h.svc.GetImage(userID)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(img))
	w.Write(img)
}

func splitMessages(text string, sender *messaging.Sender) []messaging.MessageInterface {
	runes := []rune(text)
	var msgs []messaging.MessageInterface
	for len(runes) > 0 && len(msgs) < 5 {
		end := len(runes)
		if end > lineMaxChars {
			end = lineMaxChars
			for i := end; i > lineMaxChars-200; i-- {
				if runes[i-1] == '\n' {
					end = i
					break
				}
			}
		}
		msgs = append(msgs, messaging.TextMessage{
			Text:   string(runes[:end]),
			Sender: sender,
		})
		runes = runes[end:]
	}
	return msgs
}
