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

func TestLoadAdGuardHome(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.yaml")
	yaml := "plugins:\n  adguardhome:\n    enabled: true\n    url: http://file\n    username: admin\n"
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(config.EnvAdGuardPassword, "secret")
	t.Setenv(config.EnvAdGuardURL, "http://env")

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := config.AdGuardHome{
		Enabled: true, URL: "http://env", Username: "admin", Password: "secret", SyncIntervalSeconds: 60,
	}
	if cfg.Plugins.AdGuardHome != want {
		t.Fatalf("adguardhome = %+v, want %+v", cfg.Plugins.AdGuardHome, want)
	}

	t.Setenv(config.EnvAdGuardPrune, "maybe")
	if _, err := config.Load(path); err == nil {
		t.Fatal("invalid boolean accepted")
	}
}
