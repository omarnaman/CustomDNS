package hosts_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/onaman/custom_dns/internal/api"
	"github.com/onaman/custom_dns/internal/client/hosts"
)

func TestApplyAndReadStatus(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hosts")
	if err := os.WriteFile(path, []byte("127.0.0.1 localhost\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	entries := []api.Entry{{Hostname: "app.local", IP: "10.0.0.5"}}
	synced := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	if err := hosts.Apply(path, 3, entries, synced); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "127.0.0.1 localhost") {
		t.Fatalf("lost existing hosts content: %s", content)
	}
	if !strings.Contains(content, "# BEGIN CUSTOM-DNS v=3 synced=2026-08-01T12:00:00Z") {
		t.Fatalf("missing begin marker: %s", content)
	}
	if !strings.Contains(content, "10.0.0.5 app.local") {
		t.Fatalf("missing entry: %s", content)
	}
	if !strings.Contains(content, "# END CUSTOM-DNS") {
		t.Fatalf("missing end marker: %s", content)
	}

	st, err := hosts.ReadStatus(path)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Found || st.Version != 3 {
		t.Fatalf("unexpected status: %+v", st)
	}

	// Re-apply should replace section, not duplicate.
	entries = append(entries, api.Entry{Hostname: "db.local", IP: "10.0.0.6"})
	if err := hosts.Apply(path, 4, entries, synced); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	if strings.Count(string(data), "# BEGIN CUSTOM-DNS") != 1 {
		t.Fatalf("duplicated section: %s", data)
	}
	if !strings.Contains(string(data), "10.0.0.6 db.local") {
		t.Fatalf("missing new entry: %s", data)
	}
}
