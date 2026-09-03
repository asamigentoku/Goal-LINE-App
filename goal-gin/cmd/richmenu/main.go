package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"example.com/my-gin-app/internal/config"
	messaging "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		log.Fatal("usage: go run ./cmd/richmenu <2500x843 PNG/JPEG path> [onboarding|main]")
	}
	stage := "onboarding"
	if len(os.Args) == 3 {
		stage = os.Args[2]
	}
	var request *messaging.RichMenuRequest
	switch stage {
	case "onboarding":
		request = onboardingRichMenu()
	case "main":
		request = mainRichMenu()
	default:
		log.Fatalf("stageはonboardingまたはmainを指定してください: %q", stage)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if err := cfg.ValidateRichMenu(); err != nil {
		log.Fatal(err)
	}
	image, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatalf("画像を開けません: %v", err)
	}
	defer func() { _ = image.Close() }()
	info, err := image.Stat()
	if err != nil {
		log.Fatal(err)
	}
	header := make([]byte, 512)
	n, _ := image.Read(header)
	contentType := http.DetectContentType(header[:n])
	if _, err := image.Seek(0, 0); err != nil {
		log.Fatal(err)
	}
	if info.Size() == 0 || (contentType != "image/png" && contentType != "image/jpeg") {
		log.Fatal("Rich Menu画像はPNGまたはJPEGを指定してください")
	}

	api, err := messaging.NewMessagingApiAPI(cfg.LineChannelAccessToken)
	if err != nil {
		log.Fatal(err)
	}
	blob, err := messaging.NewMessagingApiBlobAPI(cfg.LineChannelAccessToken)
	if err != nil {
		log.Fatal(err)
	}
	response, err := api.CreateRichMenu(request)
	if err != nil {
		log.Fatalf("Rich Menu作成に失敗: %v", err)
	}
	if _, err := blob.SetRichMenuImage(response.RichMenuId, contentType, image); err != nil {
		log.Fatalf("Rich Menu画像の設定に失敗: %v", err)
	}

	if stage == "onboarding" {
		if _, err := api.SetDefaultRichMenu(response.RichMenuId); err != nil {
			log.Fatalf("Default Rich Menu設定に失敗: %v", err)
		}
		fmt.Printf("Rich Menu(onboarding)をデフォルトに設定しました: %s\n", response.RichMenuId)
		return
	}
	fmt.Printf("Rich Menu(main)を作成しました: %s\n", response.RichMenuId)
	fmt.Printf("RICH_MENU_ID_MAIN=%s を.env等に設定すると、推し画像の設定完了時に自動で切り替わります。\n", response.RichMenuId)
}

func onboardingRichMenu() *messaging.RichMenuRequest {
	labels := []struct{ label, text string }{
		{"目標サポート", "今日の目標を一緒に整理して"},
		{"通知設定", "毎日の通知を設定したい"},
		{"おすすめ", "目標に合うおすすめ動画を教えて"},
	}
	bounds := []messaging.RichMenuBounds{
		{X: 0, Y: 0, Width: 834, Height: 843},
		{X: 834, Y: 0, Width: 833, Height: 843},
		{X: 1667, Y: 0, Width: 833, Height: 843},
	}
	areas := make([]messaging.RichMenuArea, 0, len(labels))
	for index, item := range labels {
		areas = append(areas, messaging.RichMenuArea{
			Bounds: &bounds[index],
			Action: messaging.MessageAction{
				Action: messaging.Action{Type: "message"}, Label: item.label, Text: item.text,
			},
		})
	}
	return &messaging.RichMenuRequest{
		Size:     &messaging.RichMenuSize{Width: 2500, Height: 843},
		Selected: true, Name: "goal-line-onboarding", ChatBarText: "メニュー",
		Areas: areas,
	}
}

// mainRichMenu はオンボーディング完了後(推し画像設定後)に切り替えるメインメニュー。
// 今日やった✅/タスク一覧/週間レポートはPostbackアクションでLineHandler.HandlePostbackへ渡す。
func mainRichMenu() *messaging.RichMenuRequest {
	items := []struct {
		label      string
		isPostback bool
		value      string
	}{
		{"今日やった✅", true, "action=checkin"},
		{"タスク一覧", true, "action=list_tasks"},
		{"週間レポート", true, "action=weekly_report"},
		{"プロフィール変更", false, "プロフィールを変更したい"},
	}
	bounds := []messaging.RichMenuBounds{
		{X: 0, Y: 0, Width: 625, Height: 843},
		{X: 625, Y: 0, Width: 625, Height: 843},
		{X: 1250, Y: 0, Width: 625, Height: 843},
		{X: 1875, Y: 0, Width: 625, Height: 843},
	}
	areas := make([]messaging.RichMenuArea, 0, len(items))
	for index, item := range items {
		var action messaging.ActionInterface
		if item.isPostback {
			action = messaging.PostbackAction{Action: messaging.Action{Type: "postback"}, Label: item.label, Data: item.value}
		} else {
			action = messaging.MessageAction{Action: messaging.Action{Type: "message"}, Label: item.label, Text: item.value}
		}
		areas = append(areas, messaging.RichMenuArea{Bounds: &bounds[index], Action: action})
	}
	return &messaging.RichMenuRequest{
		Size:     &messaging.RichMenuSize{Width: 2500, Height: 843},
		Selected: false, Name: "goal-line-main", ChatBarText: "メニュー",
		Areas: areas,
	}
}
