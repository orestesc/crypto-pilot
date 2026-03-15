package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExpandEnvVars(t *testing.T) {
	// Create a temp config file with env var placeholders
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	content := `
ai:
  provider: "anthropic"
  api_key: "${TEST_API_KEY}"
telegram:
  bot_token: "${TEST_BOT_TOKEN}"
  chat_id: "${TEST_CHAT_ID}"
`
	if err := os.WriteFile(cfgPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	// Set env vars
	t.Setenv("TEST_API_KEY", "sk-test-12345")
	t.Setenv("TEST_BOT_TOKEN", "bot-token-abc")
	t.Setenv("TEST_CHAT_ID", "123456789")

	// Load from the temp dir by temporarily changing working directory
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.AI.APIKey != "sk-test-12345" {
		t.Errorf("AI.APIKey = %q, want %q", cfg.AI.APIKey, "sk-test-12345")
	}
	if cfg.Telegram.BotToken != "bot-token-abc" {
		t.Errorf("Telegram.BotToken = %q, want %q", cfg.Telegram.BotToken, "bot-token-abc")
	}
	if cfg.Telegram.ChatID != "123456789" {
		t.Errorf("Telegram.ChatID = %q, want %q", cfg.Telegram.ChatID, "123456789")
	}
}

func TestExpandEnvVars_UnsetVarsExpandToEmpty(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	content := `
ai:
  api_key: "${UNSET_VAR_FOR_TEST}"
`
	if err := os.WriteFile(cfgPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	os.Unsetenv("UNSET_VAR_FOR_TEST")

	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.AI.APIKey != "" {
		t.Errorf("AI.APIKey = %q, want empty string for unset var", cfg.AI.APIKey)
	}
}

func TestExpandEnvVars_LiteralValuesUnchanged(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	content := `
ai:
  api_key: "sk-literal-key-no-envvar"
`
	if err := os.WriteFile(cfgPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.AI.APIKey != "sk-literal-key-no-envvar" {
		t.Errorf("AI.APIKey = %q, want %q", cfg.AI.APIKey, "sk-literal-key-no-envvar")
	}
}
