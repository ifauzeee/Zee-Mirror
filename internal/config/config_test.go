package config

import (
	"strings"
	"testing"
)

func TestValidate_MissingBotToken(t *testing.T) {
	cfg := &Config{
		OwnerID:                12345,
		MaxConcurrentDownloads: 1,
		RcloneDest:             "gdrive:/test",
	}

	err := cfg.Validate()
	if err == nil {
		t.Error("expected error for missing BotToken")
	}
	if err.Error() != "BOT_TOKEN must be set" {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidate_MissingOwnerID(t *testing.T) {
	cfg := &Config{
		BotToken:   "token1",
		RcloneDest: "gdrive:/test",
	}

	err := cfg.Validate()
	if err == nil {
		t.Error("expected error for missing OwnerID")
	}
	if err.Error() != "OWNER_ID must be set" {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidate_EmptyRcloneDest_Defaults(t *testing.T) {
	cfg := &Config{
		DashboardToken:         "custom-token",
		BotToken:               "token1",
		OwnerID:                12345,
		MaxConcurrentDownloads: 1,
	}

	err := cfg.Validate()
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if cfg.RcloneDest != "gdrive:/MirrorBot" {
		t.Errorf("expected default rclone dest, got %s", cfg.RcloneDest)
	}
}

func TestValidate_AllFieldsPresent(t *testing.T) {
	cfg := &Config{
		DashboardToken:         "custom-token",
		BotToken:               "token1",
		OwnerID:                12345,
		MaxConcurrentDownloads: 1,
		RcloneDest:             "gdrive:/MyFolder",
	}

	err := cfg.Validate()
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if cfg.RcloneDest != "gdrive:/MyFolder" {
		t.Errorf("RcloneDest should not be overridden, got %s", cfg.RcloneDest)
	}
}

func TestValidate_ProductionDefaultDashboardToken(t *testing.T) {
	cfg := &Config{
		BotToken:               "token1",
		OwnerID:                12345,
		MaxConcurrentDownloads: 1,
		AppEnv:                 "production",
		DashboardToken:         "zee-mirror-secret",
	}

	err := cfg.Validate()
	if err == nil {
		t.Error("expected error for default WEB_DASHBOARD_TOKEN in production")
	}
}

func TestValidate_ProductionEmptyDashboardToken(t *testing.T) {
	cfg := &Config{
		BotToken:               "token1",
		OwnerID:                12345,
		MaxConcurrentDownloads: 1,
		AppEnv:                 "production",
		DashboardToken:         "",
	}

	err := cfg.Validate()
	if err == nil {
		t.Error("expected error for empty WEB_DASHBOARD_TOKEN in production")
	}
}

func TestValidate_ProductionCustomDashboardToken(t *testing.T) {
	cfg := &Config{
		BotToken:               "token1",
		OwnerID:                12345,
		MaxConcurrentDownloads: 1,
		AppEnv:                 "production",
		DashboardToken:         "my-super-secret-token",
	}

	err := cfg.Validate()
	if err != nil {
		t.Errorf("custom token should be valid in production: %v", err)
	}
}

func TestValidate_DefaultTokenRejectedInEveryEnv(t *testing.T) {
	for _, env := range []string{"", "development", "production"} {
		cfg := &Config{
			BotToken:               "token1",
			OwnerID:                12345,
			MaxConcurrentDownloads: 1,
			AppEnv:                 env,
			DashboardToken:         "zee-mirror-secret",
		}
		if err := cfg.Validate(); err == nil {
			t.Errorf("default token must be rejected when APP_ENV=%q", env)
		}
		cfg.DashboardToken = ""
		if err := cfg.Validate(); err == nil {
			t.Errorf("empty token must be rejected when APP_ENV=%q", env)
		}
	}
}

func TestValidate_WebhookRequiresSecret(t *testing.T) {
	cfg := &Config{
		DashboardToken:         "custom-token",
		BotToken:               "token1",
		OwnerID:                12345,
		MaxConcurrentDownloads: 1,
		UseWebhook:             true,
		WebhookURL:             "https://example.com/hook",
		RcloneDest:             "gdrive:/test",
	}
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "WEBHOOK_SECRET") {
		t.Errorf("expected WEBHOOK_SECRET error, got: %v", err)
	}
	cfg.WebhookSecret = "s3cret"
	if err := cfg.Validate(); err != nil {
		t.Errorf("unexpected error with secret set: %v", err)
	}
}

func TestLoadConfig_EmptyValuesUseDefaults(t *testing.T) {
	for _, key := range []string{"DOWNLOAD_DIR", "DB_DRIVER", "MAX_RETRIES"} {
		t.Setenv(key, "")
	}
	cfg := LoadConfig()
	if cfg.DownloadDir != "/app/downloads" || cfg.DBDriver != "sqlite" || cfg.MaxRetries != 3 {
		t.Errorf("DownloadDir=%q DBDriver=%q MaxRetries=%d", cfg.DownloadDir, cfg.DBDriver, cfg.MaxRetries)
	}
}

func TestLoadConfig_RefusesValuesItCannotUse(t *testing.T) {
	key := strings.Repeat("ab", 32)
	for name, bad := range map[string]map[string]string{
		"no downloads":  {"MAX_CONCURRENT_DOWNLOADS": "0"},
		"bandwidth":     {"DEFAULT_MAX_DAILY_BANDWIDTH": "lots"},
		"no key":        {"BOT_TOKEN": "enc:abcd"},
		"broken secret": {"USER_SESSION_STRING": "enc:abcd", "ENCRYPTION_KEY": key},
	} {
		t.Run(name, func(t *testing.T) {
			for k, v := range map[string]string{"BOT_TOKEN": "t", "OWNER_ID": "1", "WEB_DASHBOARD_TOKEN": "x", "USER_SESSION_STRING": "", "ENCRYPTION_KEY": "", "USE_WEBHOOK": "", "MAX_CONCURRENT_DOWNLOADS": "", "DEFAULT_MAX_DAILY_BANDWIDTH": ""} {
				t.Setenv(k, v)
			}
			if err := LoadConfig().Validate(); err != nil {
				t.Fatal(err)
			}
			for k, v := range bad {
				t.Setenv(k, v)
			}
			if LoadConfig().Validate() == nil {
				t.Error("the bot must not start")
			}
		})
	}
}
