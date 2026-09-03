package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

type Config struct {
	AppEnv                 string
	Port                   string
	DatabaseDSN            string
	LineChannelSecret      string
	LineChannelAccessToken string
	GeminiAPIKey           string
	YouTubeAPIKey          string
	BaseURL                string
	AzureStorageConnection string
	AzureBlobContainer     string
	AzureQueueName         string
	Timezone               string
	SchedulerInterval      time.Duration
	WorkerPollInterval     time.Duration
	RichMenuIDMain         string
	InactivityThreshold    time.Duration
	EngagementInterval     time.Duration
	ReportInterval         time.Duration
}

func Load() (*Config, error) {
	_ = godotenv.Load()
	appEnv := os.Getenv("APP_ENV")
	if appEnv == "" {
		appEnv = "local"
	}
	_ = godotenv.Overload(".env." + appEnv)

	v := viper.New()
	v.SetDefault("APP_ENV", appEnv)
	v.SetDefault("PORT", "8080")
	v.SetDefault("AZURE_BLOB_CONTAINER", "oshi-images")
	v.SetDefault("AZURE_QUEUE_NAME", "reminder-jobs")
	v.SetDefault("APP_TIMEZONE", "Asia/Tokyo")
	v.SetDefault("SCHEDULER_INTERVAL", "1m")
	v.SetDefault("WORKER_POLL_INTERVAL", "5s")
	v.SetDefault("INACTIVITY_THRESHOLD", "72h")
	v.SetDefault("ENGAGEMENT_INTERVAL", "6h")
	v.SetDefault("REPORT_INTERVAL", "168h")
	v.AutomaticEnv()

	schedulerInterval, err := time.ParseDuration(v.GetString("SCHEDULER_INTERVAL"))
	if err != nil {
		return nil, fmt.Errorf("SCHEDULER_INTERVALが不正です: %w", err)
	}
	workerPollInterval, err := time.ParseDuration(v.GetString("WORKER_POLL_INTERVAL"))
	if err != nil {
		return nil, fmt.Errorf("WORKER_POLL_INTERVALが不正です: %w", err)
	}
	inactivityThreshold, err := time.ParseDuration(v.GetString("INACTIVITY_THRESHOLD"))
	if err != nil {
		return nil, fmt.Errorf("INACTIVITY_THRESHOLDが不正です: %w", err)
	}
	engagementInterval, err := time.ParseDuration(v.GetString("ENGAGEMENT_INTERVAL"))
	if err != nil {
		return nil, fmt.Errorf("ENGAGEMENT_INTERVALが不正です: %w", err)
	}
	reportInterval, err := time.ParseDuration(v.GetString("REPORT_INTERVAL"))
	if err != nil {
		return nil, fmt.Errorf("REPORT_INTERVALが不正です: %w", err)
	}

	cfg := &Config{
		AppEnv:                 v.GetString("APP_ENV"),
		Port:                   v.GetString("PORT"),
		DatabaseDSN:            v.GetString("SQLSERVER_DSN"),
		LineChannelSecret:      v.GetString("LINE_CHANNEL_SECRET"),
		LineChannelAccessToken: v.GetString("LINE_CHANNEL_ACCESS_TOKEN"),
		GeminiAPIKey:           v.GetString("GEMINI_API_KEY"),
		YouTubeAPIKey:          v.GetString("YOUTUBE_API_KEY"),
		BaseURL:                strings.TrimRight(v.GetString("BASE_URL"), "/"),
		AzureStorageConnection: v.GetString("AZURE_STORAGE_CONNECTION_STRING"),
		AzureBlobContainer:     v.GetString("AZURE_BLOB_CONTAINER"),
		AzureQueueName:         v.GetString("AZURE_QUEUE_NAME"),
		Timezone:               v.GetString("APP_TIMEZONE"),
		SchedulerInterval:      schedulerInterval,
		WorkerPollInterval:     workerPollInterval,
		RichMenuIDMain:         v.GetString("RICH_MENU_ID_MAIN"),
		InactivityThreshold:    inactivityThreshold,
		EngagementInterval:     engagementInterval,
		ReportInterval:         reportInterval,
	}
	return cfg, nil
}

func (c *Config) ValidateAPI() error {
	required := map[string]string{
		"LINE_CHANNEL_SECRET":             c.LineChannelSecret,
		"LINE_CHANNEL_ACCESS_TOKEN":       c.LineChannelAccessToken,
		"GEMINI_API_KEY":                  c.GeminiAPIKey,
		"YOUTUBE_API_KEY":                 c.YouTubeAPIKey,
		"SQLSERVER_DSN":                   c.DatabaseDSN,
		"AZURE_STORAGE_CONNECTION_STRING": c.AzureStorageConnection,
		"AZURE_BLOB_CONTAINER":            c.AzureBlobContainer,
	}
	return validateRequired(required)
}

func (c *Config) ValidateScheduler() error {
	return validateRequired(map[string]string{
		"SQLSERVER_DSN":                   c.DatabaseDSN,
		"AZURE_STORAGE_CONNECTION_STRING": c.AzureStorageConnection,
		"AZURE_QUEUE_NAME":                c.AzureQueueName,
		"APP_TIMEZONE":                    c.Timezone,
		"LINE_CHANNEL_ACCESS_TOKEN":       c.LineChannelAccessToken,
	})
}

func (c *Config) ValidateWorker() error {
	return validateRequired(map[string]string{
		"LINE_CHANNEL_ACCESS_TOKEN":       c.LineChannelAccessToken,
		"SQLSERVER_DSN":                   c.DatabaseDSN,
		"AZURE_STORAGE_CONNECTION_STRING": c.AzureStorageConnection,
		"AZURE_QUEUE_NAME":                c.AzureQueueName,
	})
}

func (c *Config) ValidateRichMenu() error {
	return validateRequired(map[string]string{
		"LINE_CHANNEL_ACCESS_TOKEN": c.LineChannelAccessToken,
	})
}

func validateRequired(required map[string]string) error {
	for name, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s を設定してください", name)
		}
	}
	return nil
}
