package adguardhome

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const requestTimeout = 10 * time.Second

// errAuth is returned when AdGuard Home rejects the configured credentials.
var errAuth = errors.New("authentication rejected")

// rewrite is a DNS rewrite as exposed by the AdGuard Home API.
type rewrite struct {
	Domain string `json:"domain"`
	Answer string `json:"answer"`
	// Enabled is nil on AdGuard Home versions that cannot disable single
	// rewrites; there, every rewrite is active.
	Enabled *bool `json:"enabled,omitempty"`
}

func (r rewrite) active() bool {
	return r.Enabled == nil || *r.Enabled
}

// client talks to the AdGuard Home control API.
type client struct {
	base     *url.URL
	username string
	password string
	http     *http.Client
}

func newClient(rawURL, username, password string) (*client, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("parse url: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("url must look like http://host:port")
	}
	if u.User != nil {
		return nil, errors.New("url must not contain credentials; use username and password")
	}
	u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/control")
	u.RawQuery, u.Fragment = "", ""

	return &client{
		base:     u,
		username: username,
		password: password,
		http: &http.Client{
			Timeout: requestTimeout,
			// Following a redirect would turn a POST into a GET, so report it
			// instead.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (c *client) list(ctx context.Context) ([]rewrite, error) {
	var out []rewrite
	if err := c.do(ctx, http.MethodGet, "list", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *client) add(ctx context.Context, r rewrite) error {
	return c.do(ctx, http.MethodPost, "add", r, nil)
}

// delete removes every rewrite with exactly this domain and answer.
func (c *client) delete(ctx context.Context, r rewrite) error {
	return c.do(ctx, http.MethodPost, "delete", r, nil)
}

func (c *client) do(ctx context.Context, method, action string, in, out any) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("rewrite %s: encode request: %w", action, err)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base.JoinPath("control", "rewrite", action).String(), body)
	if err != nil {
		return fmt.Errorf("rewrite %s: %w", action, err)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.username != "" {
		req.SetBasicAuth(c.username, c.password)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("rewrite %s: %w", action, err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusUnauthorized,
		resp.StatusCode == http.StatusForbidden,
		resp.StatusCode == http.StatusTooManyRequests:
		return fmt.Errorf("rewrite %s: %w (%s)", action, errAuth, resp.Status)
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return fmt.Errorf("rewrite %s: unexpected redirect to %q; check the configured url",
			action, resp.Header.Get("Location"))
	case resp.StatusCode != http.StatusOK:
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("rewrite %s: %s: %s", action, resp.Status, bytes.TrimSpace(msg))
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("rewrite %s: decode response: %w", action, err)
		}
	}
	return nil
}
