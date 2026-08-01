package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/onaman/custom_dns/internal/api"
	"github.com/onaman/custom_dns/internal/client/hosts"
)

// Status is the last known sync state kept in memory by the daemon.
type Status struct {
	Version    int64     `json:"version"`
	SyncedAt   time.Time `json:"synced_at"`
	ServerURL  string    `json:"server_url"`
	HostsFile  string    `json:"hosts_file"`
	LastError  string    `json:"last_error,omitempty"`
	Connected  bool      `json:"connected"`
}

// Service polls / listens for list updates and writes the hosts file.
type Service struct {
	serverURL    string
	hostsFile    string
	pollInterval time.Duration
	httpClient   *http.Client

	mu     sync.RWMutex
	status Status
}

// New creates a sync Service.
func New(serverURL, hostsFile string, pollInterval time.Duration) *Service {
	s := &Service{
		serverURL:    strings.TrimRight(serverURL, "/"),
		hostsFile:    hostsFile,
		pollInterval: pollInterval,
		httpClient:   &http.Client{Timeout: 30 * time.Second},
	}
	s.status = Status{
		ServerURL: s.serverURL,
		HostsFile: hostsFile,
	}
	if st, err := hosts.ReadStatus(hostsFile); err == nil && st.Found {
		s.status.Version = st.Version
		s.status.SyncedAt = st.SyncedAt
	}
	return s
}

// Status returns a copy of the current sync status.
func (s *Service) Status() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

// SyncNow fetches the remote list and updates the hosts file if needed (or forced).
func (s *Service) SyncNow(ctx context.Context, force bool) error {
	remoteVersion, err := s.fetchVersion(ctx)
	if err != nil {
		s.setError(err)
		return err
	}

	s.mu.RLock()
	localVersion := s.status.Version
	s.mu.RUnlock()

	if !force && remoteVersion <= localVersion && localVersion > 0 {
		return nil
	}

	version, entries, err := s.fetchEntries(ctx)
	if err != nil {
		s.setError(err)
		return err
	}

	now := time.Now().UTC()
	if err := hosts.Apply(s.hostsFile, version, entries, now); err != nil {
		s.setError(err)
		return fmt.Errorf("write hosts file: %w", err)
	}

	s.mu.Lock()
	s.status.Version = version
	s.status.SyncedAt = now
	s.status.LastError = ""
	s.mu.Unlock()
	log.Printf("synced hosts to version %d (%d entries)", version, len(entries))
	return nil
}

// Run connects to the WebSocket and keeps the hosts file in sync until ctx is cancelled.
func (s *Service) Run(ctx context.Context) {
	// Initial sync on start.
	if err := s.SyncNow(ctx, true); err != nil {
		log.Printf("initial sync failed: %v", err)
	}

	for {
		if ctx.Err() != nil {
			return
		}
		if err := s.runWS(ctx); err != nil && ctx.Err() == nil {
			log.Printf("websocket session ended: %v", err)
			s.setConnected(false)
		}
		if ctx.Err() != nil {
			return
		}
		// Fallback poll while reconnecting.
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.pollInterval):
			if err := s.SyncNow(ctx, false); err != nil {
				log.Printf("poll sync failed: %v", err)
			}
		}
	}
}

func (s *Service) runWS(ctx context.Context) error {
	wsURL, err := toWSURL(s.serverURL)
	if err != nil {
		return err
	}

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, _, err := dialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return fmt.Errorf("dial websocket: %w", err)
	}
	defer conn.Close()
	s.setConnected(true)
	log.Printf("websocket connected to %s", wsURL)

	errCh := make(chan error, 1)
	go func() {
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				errCh <- err
				return
			}
			var ev api.VersionEvent
			if err := json.Unmarshal(data, &ev); err != nil {
				log.Printf("bad version event: %v", err)
				continue
			}
			if err := s.SyncNow(ctx, false); err != nil {
				log.Printf("sync after notify failed: %v", err)
			}
		}
	}()

	select {
	case <-ctx.Done():
		_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
		return ctx.Err()
	case err := <-errCh:
		return err
	}
}

func (s *Service) fetchVersion(ctx context.Context) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.serverURL+"/api/v1/version", nil)
	if err != nil {
		return 0, err
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return 0, fmt.Errorf("version: status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out api.VersionResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return 0, err
	}
	return out.Version, nil
}

func (s *Service) fetchEntries(ctx context.Context) (int64, []api.Entry, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.serverURL+"/api/v1/entries", nil)
	if err != nil {
		return 0, nil, err
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return 0, nil, fmt.Errorf("entries: status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out api.EntriesResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return 0, nil, err
	}
	return out.Version, out.Entries, nil
}

func (s *Service) setError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status.LastError = err.Error()
}

func (s *Service) setConnected(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status.Connected = v
}

func toWSURL(httpURL string) (string, error) {
	u, err := url.Parse(httpURL)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	default:
		u.Scheme = "ws"
	}
	u.Path = "/ws"
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}
