// Package lineui は複数のエントリポイント(cmd/api経由のhandlerとcmd/scheduler)から
// 共通で使うFlex Message/Stickerメッセージの組み立てを担う。
package lineui

import (
	"fmt"

	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"

	lctool "example.com/my-gin-app/internal/langchain/tool"
	"example.com/my-gin-app/internal/service"
)

// celebrationPackageID/celebrationStickerID はLINEが提供する無料スタンプ(パッケージ11537)から
// お祝い演出用に選んだもの。差し替えたい場合はここだけ変更すればよい。
const (
	celebrationPackageID = "11537"
	celebrationStickerID = "52002735"
)

func StreakFlexMessage(streak int, sender *messaging.Sender) *messaging.FlexMessage {
	return &messaging.FlexMessage{
		AltText: fmt.Sprintf("連続%d日達成中！", streak),
		Sender:  sender,
		Contents: messaging.FlexBubble{
			Body: &messaging.FlexBox{
				Layout:  messaging.FlexBoxLAYOUT_VERTICAL,
				Spacing: "md",
				Contents: []messaging.FlexComponentInterface{
					messaging.FlexText{Text: "今日もチェックイン！", Weight: messaging.FlexTextWEIGHT_BOLD, Size: "xl"},
					messaging.FlexText{
						Text: fmt.Sprintf("連続 %d 日達成中🔥", streak), Wrap: true,
						Weight: messaging.FlexTextWEIGHT_BOLD, Size: "lg", Color: "#FF6B6B",
					},
				},
			},
		},
	}
}

func CelebrationStickerMessage(sender *messaging.Sender) messaging.StickerMessage {
	return messaging.StickerMessage{
		PackageId: celebrationPackageID,
		StickerId: celebrationStickerID,
		Sender:    sender,
	}
}

func TaskCarouselFlexMessage(tasks []lctool.TaskItem, sender *messaging.Sender) *messaging.FlexMessage {
	bubbles := make([]messaging.FlexBubble, 0, len(tasks))
	for _, task := range tasks {
		status, color := "未完了", "#FF6B6B"
		var footer *messaging.FlexBox
		if task.Done {
			status, color = "完了", "#06C755"
		} else {
			footer = &messaging.FlexBox{
				Layout: messaging.FlexBoxLAYOUT_VERTICAL,
				Contents: []messaging.FlexComponentInterface{
					messaging.FlexButton{
						Style: messaging.FlexButtonSTYLE_PRIMARY,
						Action: messaging.PostbackAction{
							Action: messaging.Action{Type: "postback"},
							Label:  "完了",
							Data:   fmt.Sprintf("action=task_done&id=%d", task.ID),
						},
					},
				},
			}
		}
		bubbles = append(bubbles, messaging.FlexBubble{
			Body: &messaging.FlexBox{
				Layout:  messaging.FlexBoxLAYOUT_VERTICAL,
				Spacing: "sm",
				Contents: []messaging.FlexComponentInterface{
					messaging.FlexText{Text: status, Color: color, Size: "sm", Weight: messaging.FlexTextWEIGHT_BOLD},
					messaging.FlexText{Text: task.Title, Wrap: true, Weight: messaging.FlexTextWEIGHT_BOLD},
				},
			},
			Footer: footer,
		})
	}
	if len(bubbles) == 0 {
		bubbles = append(bubbles, messaging.FlexBubble{
			Body: &messaging.FlexBox{
				Layout: messaging.FlexBoxLAYOUT_VERTICAL,
				Contents: []messaging.FlexComponentInterface{
					messaging.FlexText{Text: "タスクはまだありません", Wrap: true},
				},
			},
		})
	}
	return &messaging.FlexMessage{
		AltText:  "タスク一覧",
		Sender:   sender,
		Contents: messaging.FlexCarousel{Contents: bubbles},
	}
}

func WeeklyReportFlexMessage(report *service.WeeklyReport, sender *messaging.Sender) *messaging.FlexMessage {
	bars := make([]messaging.FlexComponentInterface, 0, len(report.CheckInDays))
	for _, done := range report.CheckInDays {
		color := "#E0E0E0"
		if done {
			color = "#06C755"
		}
		bars = append(bars, messaging.FlexBox{
			Layout:          messaging.FlexBoxLAYOUT_VERTICAL,
			BackgroundColor: color,
			CornerRadius:    "4px",
			Height:          "24px",
			Flex:            1,
		})
	}
	return &messaging.FlexMessage{
		AltText: "週間レポート",
		Sender:  sender,
		Contents: messaging.FlexBubble{
			Body: &messaging.FlexBox{
				Layout:  messaging.FlexBoxLAYOUT_VERTICAL,
				Spacing: "md",
				Contents: []messaging.FlexComponentInterface{
					messaging.FlexText{Text: "今週のレポート", Weight: messaging.FlexTextWEIGHT_BOLD, Size: "xl"},
					messaging.FlexText{Text: fmt.Sprintf("目標: %s", report.Goal), Wrap: true, Size: "sm", Color: "#555555"},
					messaging.FlexBox{Layout: messaging.FlexBoxLAYOUT_HORIZONTAL, Spacing: "xs", Margin: "md", Contents: bars},
					messaging.FlexText{
						Text:   fmt.Sprintf("連続 %d 日 / タスク %d件中%d件完了", report.Streak, report.TasksTotal, report.TasksDone),
						Wrap:   true,
						Weight: messaging.FlexTextWEIGHT_BOLD,
						Margin: "md",
					},
				},
			},
		},
	}
}
