package adguardhome

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/onaman/custom_dns/internal/api"
	"github.com/onaman/custom_dns/internal/server/config"
)

type fakeStore struct {
	entries []api.Entry
	managed []string
}

func (s *fakeStore) List(context.Context) (int64, []api.Entry, error) { return 1, s.entries, nil }

func (s *fakeStore) AdGuardManaged(context.Context, string) ([]string, error) {
	return s.managed, nil
}

func (s *fakeStore) SetAdGuardManaged(_ context.Context, _ string, hostnames []string) error {
	s.managed = slices.Sorted(slices.Values(hostnames))
	return nil
}

// fakeAdGuard mimics the rewrite endpoints: add appends without checking for
// duplicates, and delete removes every exact match.
type fakeAdGuard struct {
	rewrites   []rewrite
	writes     int
	failDelete bool
}

func (f *fakeAdGuard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if user, pass, _ := r.BasicAuth(); user != "admin" || pass != "secret" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var in rewrite
	if r.Method == http.MethodPost {
		f.writes++
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /control/rewrite/list":
		_ = json.NewEncoder(w).Encode(f.rewrites)
	case "POST /control/rewrite/add":
		f.rewrites = append(f.rewrites, in)
	case "POST /control/rewrite/delete":
		if f.failDelete {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		f.rewrites = slices.DeleteFunc(f.rewrites, func(r rewrite) bool {
			return r.Domain == in.Domain && r.Answer == in.Answer
		})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newTestPlugin(t *testing.T, st Store, agh http.Handler, edit func(*config.AdGuardHome)) *Plugin {
	t.Helper()
	srv := httptest.NewServer(agh)
	t.Cleanup(srv.Close)
	cfg := config.AdGuardHome{URL: srv.URL + "/", Username: "admin", Password: "secret", SyncIntervalSeconds: 60}
	if edit != nil {
		edit(&cfg)
	}
	p, err := New(cfg, st)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSync(t *testing.T) {
	off := false
	tests := []struct {
		name    string
		entries []api.Entry
		managed []string
		current []rewrite
		prune   bool
		want    []rewrite
	}{
		{
			name:    "adds missing and keeps unrelated",
			entries: []api.Entry{{Hostname: "a.lan", IP: "10.0.0.1"}},
			current: []rewrite{{Domain: "other.lan", Answer: "10.9.9.9"}},
			want:    []rewrite{{Domain: "other.lan", Answer: "10.9.9.9"}, {Domain: "a.lan", Answer: "10.0.0.1"}},
		},
		{
			name:    "replaces conflicting answers",
			entries: []api.Entry{{Hostname: "a.lan", IP: "10.0.0.2"}},
			current: []rewrite{{Domain: "a.lan", Answer: "10.0.0.1"}, {Domain: "a.lan", Answer: "cname.lan"}},
			want:    []rewrite{{Domain: "a.lan", Answer: "10.0.0.2"}},
		},
		{
			name:    "removes managed but deleted",
			managed: []string{"gone.lan"},
			current: []rewrite{{Domain: "gone.lan", Answer: "10.0.0.1"}, {Domain: "other.lan", Answer: "10.9.9.9"}},
			want:    []rewrite{{Domain: "other.lan", Answer: "10.9.9.9"}},
		},
		{
			name:    "prune removes unrelated",
			entries: []api.Entry{{Hostname: "a.lan", IP: "10.0.0.1"}},
			current: []rewrite{{Domain: "other.lan", Answer: "10.9.9.9"}},
			prune:   true,
			want:    []rewrite{{Domain: "a.lan", Answer: "10.0.0.1"}},
		},
		{
			name:    "collapses duplicates",
			entries: []api.Entry{{Hostname: "a.lan", IP: "10.0.0.1"}},
			current: []rewrite{{Domain: "a.lan", Answer: "10.0.0.1"}, {Domain: "a.lan", Answer: "10.0.0.1"}},
			want:    []rewrite{{Domain: "a.lan", Answer: "10.0.0.1"}},
		},
		{
			name:    "re-enables disabled",
			entries: []api.Entry{{Hostname: "a.lan", IP: "10.0.0.1"}},
			current: []rewrite{{Domain: "a.lan", Answer: "10.0.0.1", Enabled: &off}},
			want:    []rewrite{{Domain: "a.lan", Answer: "10.0.0.1"}},
		},
		{
			name:    "equivalent spellings are not drift",
			entries: []api.Entry{{Hostname: "a.lan.", IP: "2001:DB8:0::1"}},
			current: []rewrite{{Domain: "a.lan", Answer: "2001:db8::1"}},
			want:    []rewrite{{Domain: "a.lan", Answer: "2001:db8::1"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &fakeStore{entries: tt.entries, managed: tt.managed}
			agh := &fakeAdGuard{rewrites: tt.current}
			p := newTestPlugin(t, st, agh, func(c *config.AdGuardHome) { c.Prune = tt.prune })

			if err := p.sync(t.Context()); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(agh.rewrites, tt.want) {
				t.Fatalf("rewrites = %+v, want %+v", agh.rewrites, tt.want)
			}
			if len(st.managed) != len(tt.entries) {
				t.Fatalf("managed = %v, want one per entry", st.managed)
			}

			writes := agh.writes
			if err := p.sync(t.Context()); err != nil {
				t.Fatal(err)
			}
			if agh.writes != writes {
				t.Fatal("second sync wrote to AdGuard Home; want no-op")
			}
		})
	}
}

func TestFailedDeleteKeepsOwnership(t *testing.T) {
	st := &fakeStore{managed: []string{"gone.lan"}}
	agh := &fakeAdGuard{rewrites: []rewrite{{Domain: "gone.lan", Answer: "10.0.0.1"}}, failDelete: true}
	p := newTestPlugin(t, st, agh, nil)

	if err := p.sync(t.Context()); err == nil {
		t.Fatal("want error")
	}
	if !slices.Equal(st.managed, []string{"gone.lan"}) {
		t.Fatalf("managed = %v, want gone.lan kept", st.managed)
	}

	agh.failDelete = false
	if err := p.sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(agh.rewrites) != 0 || len(st.managed) != 0 {
		t.Fatalf("rewrites = %v, managed = %v, want both empty", agh.rewrites, st.managed)
	}
}

func TestBadCredentials(t *testing.T) {
	p := newTestPlugin(t, &fakeStore{}, &fakeAdGuard{}, func(c *config.AdGuardHome) { c.Password = "wrong" })
	if err := p.sync(t.Context()); !errors.Is(err, errAuth) {
		t.Fatalf("err = %v, want errAuth", err)
	}
}

func TestRedirectIsAnError(t *testing.T) {
	p := newTestPlugin(t, &fakeStore{}, http.RedirectHandler("/install.html", http.StatusFound), nil)
	if err := p.sync(t.Context()); err == nil {
		t.Fatal("want error")
	}
}

// signalStore reports each List call.
type signalStore struct {
	fakeStore
	listed chan struct{}
}

func (s *signalStore) List(ctx context.Context) (int64, []api.Entry, error) {
	s.listed <- struct{}{}
	return s.fakeStore.List(ctx)
}

func TestRunSyncsOnStartAndNotify(t *testing.T) {
	st := &signalStore{listed: make(chan struct{})}
	p := newTestPlugin(t, st, &fakeAdGuard{}, nil)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()

	wait := func(ch <-chan struct{}, what string) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for %s", what)
		}
	}
	wait(st.listed, "initial sync")
	p.Notify(2)
	wait(st.listed, "sync after Notify")
	cancel()
	wait(done, "Run to return")
}

func TestNewRejectsBadConfig(t *testing.T) {
	for _, cfg := range []config.AdGuardHome{
		{SyncIntervalSeconds: 60},
		{URL: "adguard.lan:3000", SyncIntervalSeconds: 60},
		{URL: "http://admin:secret@adguard.lan", SyncIntervalSeconds: 60},
		{URL: "http://adguard.lan"},
	} {
		if _, err := New(cfg, &fakeStore{}); err == nil {
			t.Errorf("New(%+v) succeeded, want error", cfg)
		}
	}
}
