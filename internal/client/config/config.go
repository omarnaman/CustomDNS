package config

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
)

// Environment variable names that override YAML values.
const (
	EnvServerURL           = "CUSTOM_DNS_SERVER_URL"
	EnvHostsFile           = "CUSTOM_DNS_HOSTS_FILE"
	EnvPollIntervalSeconds = "CUSTOM_DNS_POLL_INTERVAL_SECONDS"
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
	if cfg.ServerURL == "" {
		cfg.ServerURL = "http://localhost:8080"
	}
	if cfg.HostsFile == "" {
		cfg.HostsFile = DefaultHostsPath()
	}
	return cfg, nil
}

func applyEnv(cfg *Config) error {
	if v, ok := os.LookupEnv(EnvServerURL); ok && v != "" {
		cfg.ServerURL = v
	}
	if v, ok := os.LookupEnv(EnvHostsFile); ok && v != "" {
		cfg.HostsFile = v
	}
	if v, ok := os.LookupEnv(EnvPollIntervalSeconds); ok && v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("parse %s: %w", EnvPollIntervalSeconds, err)
		}
		cfg.PollIntervalSeconds = n
	}
	return nil
}
