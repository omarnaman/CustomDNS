package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Environment variable names that override YAML values.
const (
	EnvListen   = "CUSTOM_DNS_LISTEN"
	EnvDatabase = "CUSTOM_DNS_DATABASE"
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

// Load reads YAML from path, then applies environment variable overrides.
// Precedence: defaults < YAML file < environment variables.
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	applyEnv(&cfg)
	if cfg.Listen == "" {
		cfg.Listen = ":8080"
	}
	if cfg.Database == "" {
		return cfg, fmt.Errorf("database connection string is required")
	}
	return cfg, nil
}

func applyEnv(cfg *Config) {
	if v, ok := os.LookupEnv(EnvListen); ok && v != "" {
		cfg.Listen = v
	}
	if v, ok := os.LookupEnv(EnvDatabase); ok && v != "" {
		cfg.Database = v
	}
}
