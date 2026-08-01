package config

import (
	"fmt"
	"os"
	"runtime"
	"time"

	"gopkg.in/yaml.v3"
)

// Config holds client runtime settings.
type Config struct {
	ServerURL           string `yaml:"server_url"`
	HostsFile           string `yaml:"hosts_file"`
	PollIntervalSeconds int    `yaml:"poll_interval_seconds"`
}

// Default returns a Config with sensible defaults.
func Default() Config {
	return Config{
		ServerURL:           "http://localhost:8080",
		HostsFile:           DefaultHostsPath(),
		PollIntervalSeconds: 60,
	}
}

// DefaultHostsPath returns the OS default hosts file location.
func DefaultHostsPath() string {
	if runtime.GOOS == "windows" {
		return `C:\Windows\System32\drivers\etc\hosts`
	}
	return "/etc/hosts"
}

// PollInterval returns the fallback poll duration.
func (c Config) PollInterval() time.Duration {
	if c.PollIntervalSeconds <= 0 {
		return 60 * time.Second
	}
	return time.Duration(c.PollIntervalSeconds) * time.Second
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
	if cfg.ServerURL == "" {
		cfg.ServerURL = "http://localhost:8080"
	}
	if cfg.HostsFile == "" {
		cfg.HostsFile = DefaultHostsPath()
	}
	return cfg, nil
}
