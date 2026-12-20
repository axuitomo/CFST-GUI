package probecore

import (
	"context"
	"net"
	"slices"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func buildPreviewEntriesPreservingCIDR(tokens []string, limit int) ([]string, int, bool) {
	if limit <= 0 {
		return nil, 0, len(tokens) > 0
	}
	entries := make([]string, 0, min(len(tokens), limit))
	seen := make(map[string]struct{}, min(len(tokens), limit))
	duplicates := 0
	for _, token := range tokens {
		key := candidateNetworkKey(token)
		if _, exists := seen[key]; exists {
			duplicates++
			continue
		}
		if len(entries) >= limit {
			return entries, duplicates, true
		}
		seen[key] = struct{}{}
		entries = append(entries, token)
	}
	return entries, duplicates, false
}

func sortedStringKeys(values map[string]struct{}) []string {
	if len(values) == 0 {
		return nil
	}
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	slices.Sort(result)
	return result
}

func BuildTraverseEntries(tokens []string, limit int) ([]string, bool) {
	entries, _, truncated, _ := buildTraverseEntriesContext(context.Background(), tokens, limit)
	return entries, truncated
}

func buildTraverseEntriesContext(ctx context.Context, tokens []string, limit int) ([]string, int, bool, error) {
	entries := make([]string, 0, limit)
	seen := make(map[string]struct{}, limit)
	duplicates := 0

	for _, token := range tokens {
		if err := ctx.Err(); err != nil {
			return nil, 0, false, err
		}
		// 池已满且还有 token 未展开：确实有候选被丢弃。
		if len(entries) >= limit {
			return entries, duplicates, true, nil
		}

		expanded, tokenTruncated, err := expandTraverseTokenContext(ctx, token, limit-len(entries))
		if err != nil {
			return nil, 0, false, err
		}
		for _, entry := range expanded {
			key := candidateNetworkKey(entry)
			if _, exists := seen[key]; exists {
				duplicates++
				continue
			}
			if len(entries) >= limit {
				return entries, duplicates, true, nil
			}
			seen[key] = struct{}{}
			entries = append(entries, entry)
		}
		// CIDR 展开被当前剩余容量截断：段内仍有未枚举的地址。
		if tokenTruncated {
			return entries, duplicates, true, nil
		}
	}
	return entries, duplicates, false, nil
}

// candidateNetworkKey 把 IPv6 候选归一到 /64：同一 /64 只保留首个候选，
// 因此细于 /64 的输入（如 2001:db8::9/64）最终只贡献该 /64 的网络地址。
func candidateNetworkKey(value string) string {
	ip := net.ParseIP(strings.TrimSpace(value))
	if ip == nil || ip.To4() != nil {
		return value
	}
	ip = ip.To16()
	network := make(net.IP, net.IPv6len)
	copy(network[:8], ip[:8])
	return network.String() + "/64"
}

func ExpandTraverseToken(token string, limit int) ([]string, bool) {
	entries, truncated, _ := expandTraverseTokenContext(context.Background(), token, limit)
	return entries, truncated
}

func expandTraverseTokenContext(ctx context.Context, token string, limit int) ([]string, bool, error) {
	if limit <= 0 {
		return nil, true, nil
	}
	if !strings.Contains(token, "/") {
		return []string{token}, false, nil
	}

	_, ipNet, err := net.ParseCIDR(token)
	if err != nil {
		return nil, false, nil
	}

	return enumerateCIDRIPsContext(ctx, ipNet, limit)
}

func ColoModeLabel(mode string) string {
	if task.NormalizeColoFilterMode(mode) == task.ColoFilterModeDeny {
		return i18n.Text("黑名单", "Blacklist")
	}
	return i18n.Text("白名单", "Whitelist")
}

func DedupeStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
