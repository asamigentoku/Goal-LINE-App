package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"example.com/my-gin-app/internal/lineui"
	"example.com/my-gin-app/internal/service"
	"github.com/google/uuid"
	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

// dispatchReports は前回送信からinterval以上経過した(または未送信の)ユーザーへ週間レポートを送る。
func dispatchReports(ctx context.Context, reports *service.ReportService, line *messaging.MessagingApiAPI, interval time.Duration) {
	users, err := reports.DueUsers(ctx, time.Now().UTC().Add(-interval), 100)
	if err != nil {
		log.Printf("週間レポート対象の取得に失敗: %v", err)
		return
	}
	for i := range users {
		user := &users[i]
		summary, err := reports.WeeklySummary(ctx, user.LineUserID)
		if err != nil {
			log.Printf("週間レポート集計に失敗 user=%d: %v", user.ID, err)
			continue
		}
		var sender *messaging.Sender
		if user.Oshi != "" && user.OshiImageURL != "" {
			sender = &messaging.Sender{Name: user.Oshi, IconUrl: user.OshiImageURL}
		}
		idempotencyKey := uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf("report:%d:%s", user.ID, time.Now().UTC().Format("2006-01-02")))).String()
		if _, err := line.PushMessage(&messaging.PushMessageRequest{
			To:       user.LineUserID,
			Messages: []messaging.MessageInterface{lineui.WeeklyReportFlexMessage(summary, sender)},
		}, idempotencyKey); err != nil {
			log.Printf("週間レポートPush送信に失敗 user=%d: %v", user.ID, err)
			continue
		}
		if err := reports.MarkReported(ctx, user.ID, time.Now().UTC()); err != nil {
			log.Printf("週間レポート送信済み記録に失敗 user=%d: %v", user.ID, err)
		}
	}
}
