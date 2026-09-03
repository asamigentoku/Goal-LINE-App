package config

import "testing"

func TestValidate(t *testing.T) {
	cfg := Config{
		LineChannelSecret:      "secret",
		LineChannelAccessToken: "token",
		GeminiAPIKey:           "gemini",
		YouTubeAPIKey:          "youtube",
		DatabaseDSN:            "sqlserver://localhost",
		AzureStorageConnection: "connection-string",
		AzureBlobContainer:     "images",
	}
	if err := cfg.ValidateAPI(); err != nil {
		t.Fatalf("expected valid config, got %v", err)
	}

	cfg.AzureBlobContainer = ""
	if err := cfg.ValidateAPI(); err == nil {
		t.Fatal("expected missing AZURE_BLOB_CONTAINER to fail validation")
	}
}
