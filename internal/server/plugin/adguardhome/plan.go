package adguardhome

import (
	"maps"
	"net/netip"
	"slices"
	"strings"

	"github.com/onaman/custom_dns/internal/api"
)

// operation is a single change to make in AdGuard Home.
type operation struct {
	remove  bool
	rewrite rewrite
}

// desiredRewrites maps each hostname to the one answer it must have.
func desiredRewrites(entries []api.Entry) map[string]string {
	desired := make(map[string]string, len(entries))
	for _, e := range entries {
		host := canonicalHost(e.Hostname)
		// "app.local" and "app.local." are the same name to AdGuard Home; the
		// first one wins.
		if _, ok := desired[host]; !ok {
			desired[host] = canonicalAnswer(e.IP)
		}
	}
	return desired
}

// plan returns the operations that bring current in line with desired.
//
// Every desired hostname ends up with exactly one active rewrite. Rewrites for
// other hostnames are removed only if they are in managed, or if prune is set.
func plan(desired map[string]string, current []rewrite, managed map[string]struct{}, prune bool) []operation {
	byHost := make(map[string][]rewrite)
	for _, r := range current {
		host := canonicalHost(r.Domain)
		byHost[host] = append(byHost[host], r)
	}

	var ops []operation
	for _, host := range slices.Sorted(maps.Keys(desired)) {
		want := rewrite{Domain: host, Answer: desired[host]}
		var matching, stale []rewrite
		for _, r := range byHost[host] {
			if canonicalAnswer(r.Answer) == want.Answer {
				matching = append(matching, r)
			} else {
				stale = append(stale, r)
			}
		}
		if len(matching) != 1 || !matching[0].active() {
			// Deleting removes all identical rewrites at once, so duplicates
			// and disabled rewrites are cleared before adding a fresh one.
			ops = append(ops, removals(matching)...)
			ops = append(ops, operation{rewrite: want})
		}
		// Stale answers go last so the hostname never stops resolving.
		ops = append(ops, removals(stale)...)
	}

	for _, host := range slices.Sorted(maps.Keys(byHost)) {
		if _, ok := desired[host]; ok {
			continue
		}
		if _, ok := managed[host]; ok || prune {
			ops = append(ops, removals(byHost[host])...)
		}
	}
	return ops
}

// removals returns one delete per distinct domain and answer. The strings are
// passed back untouched because AdGuard Home matches them exactly.
func removals(rewrites []rewrite) []operation {
	var ops []operation
	seen := make(map[[2]string]struct{})
	for _, r := range rewrites {
		key := [2]string{r.Domain, r.Answer}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		ops = append(ops, operation{remove: true, rewrite: rewrite{Domain: r.Domain, Answer: r.Answer}})
	}
	return ops
}

func canonicalHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

// canonicalAnswer normalizes IP addresses and leaves other answers alone.
func canonicalAnswer(answer string) string {
	addr, err := netip.ParseAddr(answer)
	if err != nil {
		return answer
	}
	return addr.Unmap().String()
}
