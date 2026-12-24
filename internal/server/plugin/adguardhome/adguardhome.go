// Package adguardhome mirrors the CustomDNS entry list into the DNS rewrites of
// an AdGuard Home instance. The sync is one-way: CustomDNS is the source of
// truth, and drift in AdGuard Home is overwritten.
package adguardhome

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/onaman/custom_dns/internal/api"
	"github.com/onaman/custom_dns/internal/server/config"
)

const (
	initialBackoff = 2 * time.Second
	// authBackoff stays well clear of AdGuard Home's failed-login lockout.
	authBackoff = 5 * time.Minute
)

// Store supplies the entry list and remembers which hostnames this plugin has
// put into an AdGuard Home instance.
type Store interface {
	List(ctx context.Context) (int64, []api.Entry, error)
	AdGuardManaged(ctx context.Context, instance string) ([]string, error)
	SetAdGuardManaged(ctx context.Context, instance string, hostnames []string) error
}

// Plugin syncs entries to one AdGuard Home instance.
type Plugin struct {
	store    Store
	client   *client
	instance string
	interval time.Duration
	prune    bool
	wake     chan struct{}
}

// New validates cfg and builds the plugin. It does not contact AdGuard Home.
func New(cfg config.AdGuardHome, st Store) (*Plugin, error) {
	c, err := newClient(cfg.URL, cfg.Username, cfg.Password)
	if err != nil {
		return nil, err
	}
	if cfg.SyncIntervalSeconds <= 0 {
		return nil, errors.New("sync_interval_seconds must be positive")
	}
	return &Plugin{
		store:    st,
		client:   c,
		instance: c.base.String(),
		interval: time.Duration(cfg.SyncIntervalSeconds) * time.Second,
		prune:    cfg.Prune,
		wake:     make(chan struct{}, 1),
	}, nil
}

// Name implements plugin.Plugin.
func (p *Plugin) Name() string { return "adguardhome" }

// Notify implements plugin.Plugin. Bursts collapse into a single sync.
func (p *Plugin) Notify(int64) {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Run implements plugin.Plugin. It syncs on start, on every Notify, and every
// interval to correct changes made directly in AdGuard Home.
func (p *Plugin) Run(ctx context.Context) {
	backoff := initialBackoff
	for {
		delay, wake := p.interval, p.wake
		if err := p.sync(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			if errors.Is(err, errAuth) {
				// More attempts would only prolong a lockout, so ignore
				// notifications until the delay is over.
				delay, wake = max(authBackoff, p.interval), nil
			} else {
				delay = min(backoff, p.interval)
				backoff = min(backoff*2, p.interval)
			}
			log.Printf("plugin adguardhome: sync failed, retrying in %s: %v", delay, err)
		} else {
			backoff = initialBackoff
		}

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		case <-wake:
			timer.Stop()
		}
	}
}

// sync makes AdGuard Home match the current entry list.
func (p *Plugin) sync(ctx context.Context) error {
	version, entries, err := p.store.List(ctx)
	if err != nil {
		return err
	}
	desired := desiredRewrites(entries)

	names, err := p.store.AdGuardManaged(ctx, p.instance)
	if err != nil {
		return err
	}
	managed := make(map[string]struct{}, len(names))
	for _, name := range names {
		managed[name] = struct{}{}
	}

	current, err := p.client.list(ctx)
	if err != nil {
		return err
	}

	// Record ownership before writing, so that a crash halfway cannot leave
	// behind rewrites that nothing would ever clean up.
	before := len(managed)
	for host := range desired {
		managed[host] = struct{}{}
	}
	if len(managed) != before {
		if err := p.store.SetAdGuardManaged(ctx, p.instance, keys(managed)); err != nil {
			return err
		}
	}

	var added, removed int
	for _, op := range plan(desired, current, managed, p.prune) {
		if op.remove {
			err = p.client.delete(ctx, op.rewrite)
			removed++
		} else {
			err = p.client.add(ctx, op.rewrite)
			added++
		}
		if err != nil {
			return fmt.Errorf("%s -> %s: %w", op.rewrite.Domain, op.rewrite.Answer, err)
		}
	}

	// Everything not desired is gone now, so ownership of it can be dropped.
	if len(managed) != len(desired) {
		if err := p.store.SetAdGuardManaged(ctx, p.instance, keys(desired)); err != nil {
			return err
		}
	}
	if added+removed > 0 {
		log.Printf("plugin adguardhome: synced version %d (%d added, %d removed)", version, added, removed)
	}
	return nil
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
