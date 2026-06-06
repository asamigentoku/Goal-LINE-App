package config

import (
	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

type Config struct {
	Env                    string
	Port                   string
	PostgresUrl            string
	LineChannelSecret      string
	LineChannelAccessToken string
	GeminiAPIKey           string
	YouTubeAPIKey          string
	BaseURL                string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	viper.SetDefault("ENV", "development")
	viper.SetDefault("PORT", "8080")
	viper.AutomaticEnv()

	return &Config{
		Env:                    viper.GetString("ENV"),
		Port:                   viper.GetString("PORT"),
		PostgresUrl:            viper.GetString("POSTGRES_URL"),
		LineChannelSecret:      viper.GetString("LINE_CHANNEL_SECRET"),
		LineChannelAccessToken: viper.GetString("LINE_CHANNEL_ACCESS_TOKEN"),
		GeminiAPIKey:           viper.GetString("GEMINI_API_KEY"),
		YouTubeAPIKey:          viper.GetString("YOUTUBE_API_KEY"),
		BaseURL:                viper.GetString("BASE_URL"),
	}, nil
}
