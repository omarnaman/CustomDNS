// Package plugin runs optional server-side integrations that react to changes
// in the DNS entry list.
package plugin

import (
	"context"
	"log"
	"sync"
)

// Plugin is a server-side integration that follows the entry list.
type Plugin interface {
	// Name identifies the plugin in logs.
	Name() string
	// Run does the plugin's work until ctx is cancelled.
	Run(ctx context.Context)
	// Notify signals that the entry list changed. It must not block.
	Notify(version int64)
}

// Manager starts plugins and fans list changes out to them.
type Manager struct {
	plugins []Plugin
	wg      sync.WaitGroup
}

// NewManager creates a Manager for the given plugins.
func NewManager(plugins ...Plugin) *Manager {
	return &Manager{plugins: plugins}
}

// Start runs every plugin in its own goroutine until ctx is cancelled.
func (m *Manager) Start(ctx context.Context) {
	for _, p := range m.plugins {
		log.Printf("plugin %s: started", p.Name())
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			p.Run(ctx)
		}()
	}
}

// Wait blocks until every started plugin has returned.
func (m *Manager) Wait() {
	m.wg.Wait()
}

// Notify tells every plugin that the entry list is now at version.
func (m *Manager) Notify(version int64) {
	for _, p := range m.plugins {
		p.Notify(version)
	}
}
