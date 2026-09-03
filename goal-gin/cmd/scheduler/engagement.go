package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"example.com/my-gin-app/internal/service"
	"github.com/google/uuid"
	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

// dispatchEngagement はthreshold以上チャットが途絶えているユーザーへ推しからの再エンゲージメント
// メッセージを送る。Multicastではなくユーザーごとに個別Pushするのは、推しごとのSender(アイコン/名前)を
// 保ったまま送りたいため。
func dispatchEngagement(ctx context.Context, engagement *service.EngagementService, line *messaging.MessagingApiAPI, threshold time.Duration) {
	users, err := engagement.FindInactive(ctx, threshold, 100)
	if err != nil {
		log.Printf("再エンゲージメント対象の取得に失敗: %v", err)
		return
	}
	for i := range users {
		user := &users[i]
		oshi := user.Oshi
		if oshi == "" {
			oshi = "推し"
		}
		var sender *messaging.Sender
		if user.Oshi != "" && user.OshiImageURL != "" {
			sender = &messaging.Sender{Name: user.Oshi, IconUrl: user.OshiImageURL}
		}
		message := fmt.Sprintf("%sだよ。最近どうしてる？また一緒に頑張ろうね！", oshi)
		idempotencyKey := uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf("nudge:%d:%s", user.ID, time.Now().UTC().Format("2006-01-02")))).String()
		if _, err := line.PushMessage(&messaging.PushMessageRequest{
			To:       user.LineUserID,
			Messages: []messaging.MessageInterface{messaging.TextMessage{Text: message, Sender: sender}},
		}, idempotencyKey); err != nil {
			log.Printf("再エンゲージメントPush送信に失敗 user=%d: %v", user.ID, err)
			continue
		}
		if err := engagement.MarkNudged(ctx, user.ID, time.Now().UTC()); err != nil {
			log.Printf("再エンゲージメント既読記録に失敗 user=%d: %v", user.ID, err)
		}
	}
}
