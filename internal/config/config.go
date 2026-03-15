package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Symbols  []string       `yaml:"symbols"`
	Binance  BinanceConfig  `yaml:"binance"`
	AI       AIConfig       `yaml:"ai"`
	Goals    []GoalConfig   `yaml:"goals"`
	Telegram TelegramConfig `yaml:"telegram"`
	Schedule ScheduleConfig `yaml:"schedule"`
}

type GoalConfig struct {
	Symbol      string  `yaml:"symbol"`
	TargetQty   float64 `yaml:"target_qty"`
	PortionSize float64 `yaml:"portion_size"`
}

type BinanceConfig struct {
	BaseURL string `yaml:"base_url"`
}

type AIConfig struct {
	Provider string `yaml:"provider"`
	APIKey   string `yaml:"api_key"`
	Model    string `yaml:"model"`
	Language string `yaml:"language"`
}

type TelegramConfig struct {
	BotToken string `yaml:"bot_token"`
	ChatID   string `yaml:"chat_id"`
}

type ScheduleConfig struct {
	Simple    string `yaml:"simple"`
	Detailed  string `yaml:"detailed"`
	Portfolio string `yaml:"portfolio"`
	Goals     string `yaml:"goals"`
}

func Load() (*Config, error) {
	paths := configPaths()
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		cfg := &Config{}
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parsing config %s: %w", p, err)
		}
		expandEnvVars(cfg)
		applyDefaults(cfg)
		return cfg, nil
	}
	// Return defaults if no config file found
	cfg := &Config{}
	applyDefaults(cfg)
	return cfg, nil
}

func expandEnvVars(cfg *Config) {
	cfg.AI.APIKey = os.ExpandEnv(cfg.AI.APIKey)
	cfg.Telegram.BotToken = os.ExpandEnv(cfg.Telegram.BotToken)
	cfg.Telegram.ChatID = os.ExpandEnv(cfg.Telegram.ChatID)
}

func configPaths() []string {
	paths := []string{"config.yaml"}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".config", "crypto-pilot", "config.yaml"))
	}
	return paths
}

func applyDefaults(cfg *Config) {
	if cfg.Binance.BaseURL == "" {
		cfg.Binance.BaseURL = "https://api.binance.com"
	}
	if len(cfg.Symbols) == 0 {
		cfg.Symbols = []string{"ETHUSDT"}
	}
	if cfg.AI.Language == "" {
		cfg.AI.Language = "en"
	}
	if cfg.Schedule.Simple == "" {
		cfg.Schedule.Simple = "0 */6 * * *"
	}
	if cfg.Schedule.Detailed == "" {
		cfg.Schedule.Detailed = "30 8,22 * * *"
	}
	if cfg.Schedule.Portfolio == "" {
		cfg.Schedule.Portfolio = "30 8,22 * * *"
	}
	if cfg.Schedule.Goals == "" {
		cfg.Schedule.Goals = "30 8,22 * * *"
	}
}
