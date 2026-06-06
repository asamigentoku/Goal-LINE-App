package client

import "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"

type LineBotClient struct {
	Api  *messaging_api.MessagingApiAPI
	Blob *messaging_api.MessagingApiBlobAPI
}

func NewLineBotClient(LineChannelAccessToken string) (*LineBotClient, error) {
	api, err := messaging_api.NewMessagingApiAPI(LineChannelAccessToken)
	if err != nil {
		return nil, err
	}
	blob, err := messaging_api.NewMessagingApiBlobAPI(LineChannelAccessToken)
	if err != nil {
		return nil, err
	}

	return &LineBotClient{
		Api:  api,
		Blob: blob,
	}, nil
}
