package handler

import (
	"encoding/json"
	"strings"
	"testing"

	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

func TestSplitMessagesHonorsLineLimits(t *testing.T) {
	text := strings.Repeat("あ", lineMaxChars+10)
	messages := splitMessages(text, nil)
	if len(messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(messages))
	}
}

func TestReplyMessagesAddsQuickReply(t *testing.T) {
	messages := replyMessages("まず、あなたの目標を教えてください！", nil)
	text, ok := messages[0].(messaging.TextMessage)
	if !ok || text.QuickReply == nil || len(text.QuickReply.Items) != 3 {
		t.Fatalf("expected quick reply, got %#v", messages[0])
	}
}

func TestReplyMessagesUsesFlexForCompletedSetup(t *testing.T) {
	messages := replyMessages("画像を設定しました！", nil)
	if _, ok := messages[0].(*messaging.FlexMessage); !ok {
		t.Fatalf("expected FlexMessage, got %#v", messages[0])
	}
}

func TestSplitMessagesCapsAtFiveMessages(t *testing.T) {
	text := strings.Repeat("あ", lineMaxChars*6)
	if messages := splitMessages(text, nil); len(messages) != 5 {
		t.Fatalf("expected 5 messages, got %d", len(messages))
	}
}

// LINEのMessagingApi SDKはメッセージ種別を示す"type"フィールドを、ポインタレシーバーの
// カスタムMarshalJSONで補完する。値型のまま[]MessageInterfaceに詰めるとその補完が
// スキップされ、LINE APIに"invalid property /type"として拒否される(本番で実際に発生した)。
// ここでは型アサーションではなく実際のJSON出力を検証し、この種の回帰を検出する。
func TestReplyMessagesProduceValidLineJSON(t *testing.T) {
	cases := []struct {
		name string
		text string
	}{
		{"text", "画像を送ってください。テキストではなく画像ファイルをお願いします。"},
		{"flex-setup", "画像を設定しました！\n目標: goal\n推し: oshi\nさっそく始めましょう。"},
		{"flex-profile", "プロフィールを更新しました。\n目標: 新しい目標\n推し: 新しい推し"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sender := &messaging.Sender{Name: "推し", IconUrl: "https://example.com/x"}
			req := &messaging.ReplyMessageRequest{
				ReplyToken: "dummy",
				Messages:   replyMessages(tc.text, sender),
			}
			raw, err := json.Marshal(req)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}

			var decoded struct {
				Messages []map[string]any `json:"messages"`
			}
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			for i, msg := range decoded.Messages {
				if msg["type"] == "" || msg["type"] == nil {
					t.Fatalf("messages[%d] has empty type: %s", i, raw)
				}
				if contents, ok := msg["contents"].(map[string]any); ok {
					if contents["type"] == "" || contents["type"] == nil {
						t.Fatalf("messages[%d].contents has empty type: %s", i, raw)
					}
				}
			}
		})
	}
}
