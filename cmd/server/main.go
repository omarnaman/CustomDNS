package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/onaman/custom_dns/internal/server/config"
	"github.com/onaman/custom_dns/internal/server/httpapi"
	"github.com/onaman/custom_dns/internal/server/plugin"
	"github.com/onaman/custom_dns/internal/server/plugin/adguardhome"
	"github.com/onaman/custom_dns/internal/server/store"
	"github.com/onaman/custom_dns/internal/server/ws"
)

func main() {
	configPath := flag.String("config", "configs/server.yaml", "path to server config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	st, err := store.New(ctx, cfg.Database)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	defer st.Close()

	plugins, err := loadPlugins(ctx, cfg.Plugins, st)
	if err != nil {
		log.Fatalf("plugins: %v", err)
	}
	manager := plugin.NewManager(plugins...)
	manager.Start(ctx)

	hub := ws.NewHub()
	apiServer := httpapi.New(st, hub, manager)

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           apiServer.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("custom-dns server listening on %s", cfg.Listen)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
	manager.Wait()
}

// loadPlugins builds the plugins enabled in the config.
func loadPlugins(ctx context.Context, cfg config.Plugins, st *store.Store) ([]plugin.Plugin, error) {
	var plugins []plugin.Plugin
	if cfg.AdGuardHome.Enabled {
		p, err := adguardhome.New(cfg.AdGuardHome, st)
		if err != nil {
			return nil, fmt.Errorf("adguardhome: %w", err)
		}
		if err := st.EnsureAdGuardSchema(ctx); err != nil {
			return nil, fmt.Errorf("adguardhome: %w", err)
		}
		plugins = append(plugins, p)
	}
	return plugins, nil
}
