package handler

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/url"
	"strconv"
	"strings"

	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"

	"example.com/my-gin-app/internal/lineui"
	"example.com/my-gin-app/internal/service"
)

const lineMaxChars = 4500

type LineHandler struct {
	bot            *messaging.MessagingApiAPI
	blobClient     *messaging.MessagingApiBlobAPI
	baseURL        string
	svc            *service.LineService
	richMenuIDMain string
}

func NewLineHandler(
	bot *messaging.MessagingApiAPI,
	blobClient *messaging.MessagingApiBlobAPI,
	baseURL string,
	svc *service.LineService,
	richMenuIDMain string,
) *LineHandler {
	return &LineHandler{
		bot:            bot,
		blobClient:     blobClient,
		baseURL:        baseURL,
		svc:            svc,
		richMenuIDMain: richMenuIDMain,
	}
}

func (h *LineHandler) HandleTextMessage(ctx context.Context, userID, text string) (string, error) {
	return h.svc.ProcessText(ctx, userID, text)
}

func (h *LineHandler) HandleImageMessage(ctx context.Context, userID, messageID string) (*service.ImageResult, error) {
	resp, err := h.blobClient.GetMessageContent(messageID)
	if err != nil {
		return nil, fmt.Errorf("画像の取得に失敗: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	imgBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("画像の読み込みに失敗: %w", err)
	}

	return h.svc.ProcessImage(ctx, userID, imgBytes, h.baseURL)
}

// ReplyImageResult はHandleImageMessageの結果種別に応じた返信を組み立てて送信する。
// オンボーディング画像の場合はテキスト返信に加え、Rich Menuをメインメニューへ切り替える。
// 進捗写真の場合はコメント+連続日数カードを返し、マイルストーン達成時はお祝いスタンプを添える。
func (h *LineHandler) ReplyImageResult(replyToken, userID string, result *service.ImageResult) {
	sender := h.svc.GetSender(userID)
	switch result.Kind {
	case "onboarding":
		h.Reply(replyToken, result.Text, sender)
		if h.richMenuIDMain != "" {
			if _, err := h.bot.LinkRichMenuIdToUser(userID, h.richMenuIDMain); err != nil {
				log.Printf("Rich Menuの切り替えに失敗: %v", err)
			}
		}
	case "photo":
		streakMessage := lineui.StreakFlexMessage(result.Streak, sender)
		streakMessage.QuickReply = contextualQuickReply("さっそく始めましょう")
		messages := []messaging.MessageInterface{
			messaging.TextMessage{Text: result.Text, Sender: sender},
			streakMessage,
		}
		if result.Milestone {
			messages = append(messages, lineui.CelebrationStickerMessage(sender))
		}
		h.ReplyMulti(replyToken, messages)
	}
}

func (h *LineHandler) HandlePostback(ctx context.Context, userID, data string) ([]messaging.MessageInterface, error) {
	values, err := url.ParseQuery(data)
	if err != nil {
		return nil, fmt.Errorf("postbackデータの解析に失敗: %w", err)
	}
	sender := h.svc.GetSender(userID)

	switch values.Get("action") {
	case "checkin":
		streak, milestone, err := h.svc.RecordCheckIn(ctx, userID)
		if err != nil {
			return nil, err
		}
		streakMessage := lineui.StreakFlexMessage(streak, sender)
		streakMessage.QuickReply = contextualQuickReply("さっそく始めましょう")
		messages := []messaging.MessageInterface{streakMessage}
		if milestone {
			messages = append(messages, lineui.CelebrationStickerMessage(sender))
		}
		return messages, nil

	case "list_tasks":
		tasks, err := h.svc.ListTasks(ctx, userID)
		if err != nil {
			return nil, err
		}
		taskMessage := lineui.TaskCarouselFlexMessage(tasks, sender)
		taskMessage.QuickReply = contextualQuickReply("さっそく始めましょう")
		return []messaging.MessageInterface{taskMessage}, nil

	case "task_done":
		id, convErr := strconv.ParseUint(values.Get("id"), 10, 64)
		if convErr != nil {
			return nil, fmt.Errorf("不正なタスクIDです: %w", convErr)
		}
		ok, err := h.svc.CompleteTask(ctx, userID, uint(id))
		if err != nil {
			return nil, err
		}
		text := "そのタスクは見つかりませんでした。"
		if ok {
			text = "タスクを完了にしました！"
		}
		return []messaging.MessageInterface{messaging.TextMessage{
			Text: text, Sender: sender, QuickReply: contextualQuickReply("さっそく始めましょう"),
		}}, nil

	case "weekly_report":
		report, err := h.svc.WeeklySummary(ctx, userID)
		if err != nil {
			return nil, err
		}
		reportMessage := lineui.WeeklyReportFlexMessage(report, sender)
		reportMessage.QuickReply = contextualQuickReply("さっそく始めましょう")
		return []messaging.MessageInterface{reportMessage}, nil

	default:
		return nil, fmt.Errorf("不明なpostbackアクションです: %q", values.Get("action"))
	}
}

func (h *LineHandler) GetImage(ctx context.Context, userID string) ([]byte, string, error) {
	image, err := h.svc.GetImage(ctx, userID)
	return image.Data, image.ContentType, err
}

func (h *LineHandler) GetSender(userID string) *messaging.Sender {
	return h.svc.GetSender(userID)
}

func (h *LineHandler) Reply(replyToken, replyText string, sender *messaging.Sender) {
	h.ReplyMulti(replyToken, replyMessages(replyText, sender))
}

func (h *LineHandler) ReplyMulti(replyToken string, messages []messaging.MessageInterface) {
	if len(messages) == 0 {
		return
	}
	_, err := h.bot.ReplyMessage(&messaging.ReplyMessageRequest{
		ReplyToken: replyToken,
		Messages:   messages,
	})
	if err != nil {
		log.Printf("返信の送信に失敗: %v", err)
	}
}

func replyMessages(text string, sender *messaging.Sender) []messaging.MessageInterface {
	if strings.HasPrefix(text, "画像を設定しました") || strings.Contains(text, "通知を設定しました") ||
		strings.HasPrefix(text, "プロフィールを更新しました") {
		return []messaging.MessageInterface{summaryFlexMessage(text, sender)}
	}
	messages := splitMessages(text, sender)
	if len(messages) > 0 {
		if quickReply := contextualQuickReply(text); quickReply != nil {
			last := messages[len(messages)-1].(messaging.TextMessage)
			last.QuickReply = quickReply
			messages[len(messages)-1] = last
		}
	}
	return messages
}

// quickReplyChoice はメッセージ送信型とPostback型の両方を統一的に表現する。
type quickReplyChoice struct {
	label string
	kind  string // "message" | "postback"
	value string // kind=messageならメッセージ本文、kind=postbackならpostback data
}

func messageChoices(labels ...string) []quickReplyChoice {
	choices := make([]quickReplyChoice, 0, len(labels))
	for _, label := range labels {
		choices = append(choices, quickReplyChoice{label: label, kind: "message", value: label})
	}
	return choices
}

func contextualQuickReply(text string) *messaging.QuickReply {
	var choices []quickReplyChoice
	switch {
	case strings.Contains(text, "目標を教えて"):
		choices = messageChoices("資格を取る", "運動を続ける", "新しい習慣を作る")
	case strings.Contains(text, "画像を送ってください"):
		// 推しの画像アップロード待ち。自由入力(画像送信)を促すのでボタンは付けない。
		return nil
	default:
		choices = []quickReplyChoice{
			{label: "今日やった✅", kind: "postback", value: "action=checkin"},
			{label: "タスク一覧", kind: "postback", value: "action=list_tasks"},
			{label: "週間レポート", kind: "postback", value: "action=weekly_report"},
			{label: "ロードマップを作って", kind: "message", value: "ロードマップを作って"},
			{label: "おすすめ動画を教えて", kind: "message", value: "おすすめ動画を教えて"},
			{label: "毎日の通知を設定したい", kind: "message", value: "毎日の通知を設定したい"},
			{label: "プロフィールを変更したい", kind: "message", value: "プロフィールを変更したい"},
		}
	}
	items := make([]messaging.QuickReplyItem, 0, len(choices))
	for _, choice := range choices {
		var action messaging.ActionInterface
		if choice.kind == "postback" {
			action = messaging.PostbackAction{Action: messaging.Action{Type: "postback"}, Label: choice.label, Data: choice.value}
		} else {
			action = messaging.MessageAction{Action: messaging.Action{Type: "message"}, Label: choice.label, Text: choice.value}
		}
		items = append(items, messaging.QuickReplyItem{Type: "action", Action: action})
	}
	return &messaging.QuickReply{Items: items}
}

func summaryFlexMessage(text string, sender *messaging.Sender) *messaging.FlexMessage {
	return &messaging.FlexMessage{
		AltText: "目標サポートの設定を更新しました",
		Sender:  sender,
		Contents: messaging.FlexBubble{
			Body: &messaging.FlexBox{
				Layout:  messaging.FlexBoxLAYOUT_VERTICAL,
				Spacing: "md",
				Contents: []messaging.FlexComponentInterface{
					messaging.FlexText{Text: "設定完了", Weight: messaging.FlexTextWEIGHT_BOLD, Size: "xl"},
					messaging.FlexText{Text: text, Wrap: true, Color: "#555555"},
				},
			},
		},
		QuickReply: contextualQuickReply("さっそく始めましょう"),
	}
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
