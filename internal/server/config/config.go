package config

import (
	"fmt"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

// Environment variable names that override YAML values.
const (
	EnvListen   = "CUSTOM_DNS_LISTEN"
	EnvDatabase = "CUSTOM_DNS_DATABASE"

	EnvAdGuardEnabled             = "CUSTOM_DNS_ADGUARD_ENABLED"
	EnvAdGuardURL                 = "CUSTOM_DNS_ADGUARD_URL"
	EnvAdGuardUsername            = "CUSTOM_DNS_ADGUARD_USERNAME"
	EnvAdGuardPassword            = "CUSTOM_DNS_ADGUARD_PASSWORD"
	EnvAdGuardSyncIntervalSeconds = "CUSTOM_DNS_ADGUARD_SYNC_INTERVAL_SECONDS"
	EnvAdGuardPrune               = "CUSTOM_DNS_ADGUARD_PRUNE"
)

// Config holds server runtime settings.
type Config struct {
	Listen   string  `yaml:"listen"`
	Database string  `yaml:"database"`
	Plugins  Plugins `yaml:"plugins"`
}

// Plugins holds the settings of the optional server plugins.
type Plugins struct {
	AdGuardHome AdGuardHome `yaml:"adguardhome"`
}

// AdGuardHome configures syncing entries to an AdGuard Home instance.
type AdGuardHome struct {
	Enabled             bool   `yaml:"enabled"`
	URL                 string `yaml:"url"`
	Username            string `yaml:"username"`
	Password            string `yaml:"password"`
	SyncIntervalSeconds int    `yaml:"sync_interval_seconds"`
	// Prune also removes rewrites that CustomDNS never managed.
	Prune bool `yaml:"prune"`
}

// Default returns a Config with sensible defaults.
func Default() Config {
	return Config{
		Listen:   ":8080",
		Database: "postgres://customdns:customdns@localhost:5432/customdns?sslmode=disable",
		Plugins:  Plugins{AdGuardHome: AdGuardHome{SyncIntervalSeconds: 60}},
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
	if err := applyEnv(&cfg); err != nil {
		return cfg, err
	}
	if cfg.Listen == "" {
		cfg.Listen = ":8080"
	}
	if cfg.Database == "" {
		return cfg, fmt.Errorf("database connection string is required")
	}
	return cfg, nil
}

func applyEnv(cfg *Config) error {
	agh := &cfg.Plugins.AdGuardHome
	for name, dst := range map[string]*string{
		EnvListen:          &cfg.Listen,
		EnvDatabase:        &cfg.Database,
		EnvAdGuardURL:      &agh.URL,
		EnvAdGuardUsername: &agh.Username,
		EnvAdGuardPassword: &agh.Password,
	} {
		if v := os.Getenv(name); v != "" {
			*dst = v
		}
	}
	for name, dst := range map[string]*bool{
		EnvAdGuardEnabled: &agh.Enabled,
		EnvAdGuardPrune:   &agh.Prune,
	} {
		if v := os.Getenv(name); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("%s: %q is not a boolean", name, v)
			}
			*dst = b
		}
	}
	if v := os.Getenv(EnvAdGuardSyncIntervalSeconds); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("%s: %q is not a number", EnvAdGuardSyncIntervalSeconds, v)
		}
		agh.SyncIntervalSeconds = n
	}
	return nil
}
