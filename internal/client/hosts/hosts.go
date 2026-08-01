package hosts

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/onaman/custom_dns/internal/api"
)

const (
	beginPrefix = "# BEGIN CUSTOM-DNS"
	endMarker   = "# END CUSTOM-DNS"
)

var beginRE = regexp.MustCompile(`(?m)^# BEGIN CUSTOM-DNS(?: v=(\d+))?(?: synced=([^\s]+))?\s*$`)

// Status describes the managed section currently present in the hosts file.
type Status struct {
	Version  int64
	SyncedAt time.Time
	Found    bool
}

// ReadStatus inspects the managed section without modifying the file.
func ReadStatus(path string) (Status, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Status{}, err
	}
	return parseStatus(string(data)), nil
}

func parseStatus(content string) Status {
	m := beginRE.FindStringSubmatch(content)
	if m == nil {
		return Status{}
	}
	st := Status{Found: true}
	if m[1] != "" {
		if v, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			st.Version = v
		}
	}
	if m[2] != "" {
		if t, err := time.Parse(time.RFC3339, m[2]); err == nil {
			st.SyncedAt = t
		}
	}
	return st
}

// Apply writes the managed CUSTOM-DNS section into path, preserving other content.
func Apply(path string, version int64, entries []api.Entry, syncedAt time.Time) error {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	content := ""
	if err == nil {
		content = string(data)
	}
	updated := replaceSection(content, version, entries, syncedAt)
	return os.WriteFile(path, []byte(updated), 0o644)
}

func replaceSection(content string, version int64, entries []api.Entry, syncedAt time.Time) string {
	section := buildSection(version, entries, syncedAt)

	beginIdx := strings.Index(content, beginPrefix)
	endIdx := strings.Index(content, endMarker)

	if beginIdx >= 0 && endIdx > beginIdx {
		endIdx += len(endMarker)
		// Consume a trailing newline after END if present.
		if endIdx < len(content) && content[endIdx] == '\n' {
			endIdx++
		}
		before := strings.TrimRight(content[:beginIdx], "\n")
		after := strings.TrimLeft(content[endIdx:], "\n")
		parts := []string{}
		if before != "" {
			parts = append(parts, before)
		}
		parts = append(parts, strings.TrimSuffix(section, "\n"))
		if after != "" {
			parts = append(parts, after)
		}
		return strings.Join(parts, "\n") + "\n"
	}

	trimmed := strings.TrimRight(content, "\n")
	if trimmed == "" {
		return section
	}
	return trimmed + "\n\n" + section
}

func buildSection(version int64, entries []api.Entry, syncedAt time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s v=%d synced=%s\n", beginPrefix, version, syncedAt.UTC().Format(time.RFC3339))
	for _, e := range entries {
		fmt.Fprintf(&b, "%s %s\n", e.IP, e.Hostname)
	}
	b.WriteString(endMarker + "\n")
	return b.String()
}
