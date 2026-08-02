package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/onaman/custom_dns/internal/client/config"
)

func TestLoadEnvOverridesYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "client.yaml")
	content := "server_url: \"http://file:8080\"\nhosts_file: \"/tmp/hosts-file\"\npoll_interval_seconds: 30\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv(config.EnvServerURL, "http://env:8080")
	t.Setenv(config.EnvHostsFile, "/tmp/hosts-env")
	t.Setenv(config.EnvPollIntervalSeconds, "120")

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ServerURL != "http://env:8080" {
		t.Fatalf("server_url = %q", cfg.ServerURL)
	}
	if cfg.HostsFile != "/tmp/hosts-env" {
		t.Fatalf("hosts_file = %q", cfg.HostsFile)
	}
	if cfg.PollIntervalSeconds != 120 {
		t.Fatalf("poll_interval_seconds = %d", cfg.PollIntervalSeconds)
	}
}
