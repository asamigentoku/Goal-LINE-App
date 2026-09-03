package main

import (
	"log"

	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

// quotaWarnThreshold を超えたら、必須ではないバッチ送信(週間レポート・再エンゲージメント)をスキップする。
// 通知(reminder)本体はユーザーが明示的に設定したものなので対象外。
const quotaWarnThreshold = 0.9

func quotaHeadroomOK(line *messaging.MessagingApiAPI) bool {
	quota, err := line.GetMessageQuota()
	if err != nil {
		log.Printf("メッセージクォータ取得に失敗（送信は続行します）: %v", err)
		return true
	}
	if quota.Value <= 0 {
		// type=noneなど上限が定義されていない場合はチェック不要。
		return true
	}
	consumption, err := line.GetMessageQuotaConsumption()
	if err != nil {
		log.Printf("メッセージクォータ消費量取得に失敗（送信は続行します）: %v", err)
		return true
	}
	ratio := float64(consumption.TotalUsage) / float64(quota.Value)
	if ratio >= quotaWarnThreshold {
		log.Printf("月間メッセージクォータが逼迫しています(%.0f%%使用) — 今回のバッチ送信をスキップします", ratio*100)
		return false
	}
	return true
}
