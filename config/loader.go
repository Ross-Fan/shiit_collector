package config

import (
	"os"

	"gopkg.in/yaml.v3"
)

// Config 应用配置
type Config struct {
	WebSocket WebSocketConfig `yaml:"websocket"`
	Symbols   []string        `yaml:"symbols"`
	Storage   StorageConfig   `yaml:"storage"`
	Logging   LoggingConfig   `yaml:"logging"`
}

// WebSocketConfig WebSocket 配置
type WebSocketConfig struct {
	BaseURL           string `yaml:"base_url"`
	ReconnectInterval int    `yaml:"reconnect_interval"`
	PingInterval      int    `yaml:"ping_interval"`
}

// StorageConfig 存储配置
type StorageConfig struct {
	DataDir       string `yaml:"data_dir"`
	BatchSize     int    `yaml:"batch_size"`
	FlushInterval int    `yaml:"flush_interval"`
}

// LoggingConfig 日志配置
type LoggingConfig struct {
	Level string `yaml:"level"`
}

// Load 从文件加载配置
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	cfg := &Config{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	// 设置默认值
	if cfg.WebSocket.BaseURL == "" {
		cfg.WebSocket.BaseURL = "wss://fstream.binance.com"
	}
	if cfg.WebSocket.ReconnectInterval == 0 {
		cfg.WebSocket.ReconnectInterval = 5
	}
	if cfg.WebSocket.PingInterval == 0 {
		cfg.WebSocket.PingInterval = 30
	}
	if cfg.Storage.DataDir == "" {
		cfg.Storage.DataDir = "./data"
	}
	if cfg.Storage.BatchSize == 0 {
		cfg.Storage.BatchSize = 1000
	}
	if cfg.Storage.FlushInterval == 0 {
		cfg.Storage.FlushInterval = 2
	}

	return cfg, nil
}
