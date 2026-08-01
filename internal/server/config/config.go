package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config holds server runtime settings.
type Config struct {
	Listen   string `yaml:"listen"`
	Database string `yaml:"database"`
}

// Default returns a Config with sensible defaults.
func Default() Config {
	return Config{
		Listen:   ":8080",
		Database: "postgres://customdns:customdns@localhost:5432/customdns?sslmode=disable",
	}
}

// Load reads YAML from path and merges over defaults.
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Listen == "" {
		cfg.Listen = ":8080"
	}
	if cfg.Database == "" {
		return cfg, fmt.Errorf("database connection string is required")
	}
	return cfg, nil
}
