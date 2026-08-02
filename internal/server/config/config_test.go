package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/onaman/custom_dns/internal/server/config"
)

func TestLoadEnvOverridesYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	if err := os.WriteFile(path, []byte("listen: \":9000\"\ndatabase: \"postgres://from-file\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv(config.EnvListen, ":9090")
	t.Setenv(config.EnvDatabase, "postgres://from-env")

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != ":9090" {
		t.Fatalf("listen = %q, want :9090", cfg.Listen)
	}
	if cfg.Database != "postgres://from-env" {
		t.Fatalf("database = %q, want postgres://from-env", cfg.Database)
	}
}
