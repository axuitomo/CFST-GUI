// Package dnspush implements the provider-agnostic DNS record reconcile loop
// shared by DNS upload backends (Cloudflare, DNSHE, future platforms).
package dnspush

import (
	"net"
	"strings"
)

func NormalizeIPs(raw string) (IPGroups, []string) {
	tokens := strings.FieldsFunc(strings.ReplaceAll(raw, "\r\n", "\n"), func(r rune) bool {
		return r == ',' || r == ';' || r == '\t' || r == ' ' || r == '\n'
	})
	seen := map[string]struct{}{}
	groups := IPGroups{A: make([]string, 0), AAAA: make([]string, 0)}
	ignored := make([]string, 0)
	for _, token := range tokens {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		ip := net.ParseIP(token)
		if ip == nil {
			ignored = append(ignored, token)
			continue
		}
		normalized := ip.String()
		if _, exists := seen[normalized]; exists {
			ignored = append(ignored, token)
			continue
		}
		seen[normalized] = struct{}{}
		if ip.To4() != nil {
			groups.A = append(groups.A, normalized)
		} else {
			groups.AAAA = append(groups.AAAA, normalized)
		}
	}
	return groups, ignored
}

func (groups IPGroups) HasIPs() bool {
	return len(groups.A) > 0 || len(groups.AAAA) > 0
}

func (groups IPGroups) ForType(recordType string) []string {
	if strings.EqualFold(strings.TrimSpace(recordType), RecordTypeAAAA) {
		return groups.AAAA
	}
	return groups.A
}

func SummaryMap(summary Summary) map[string]any {
	return map[string]any{
		"created": summary.Created,
		"deleted": summary.Deleted,
		"ignored": summary.Ignored,
		"updated": summary.Updated,
	}
}
