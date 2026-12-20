package sourceparse

import (
	"context"
	"net"
	"strings"
	"time"
	"unicode"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func NormalizeDomain(domain string) (string, bool) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	domain = strings.TrimSuffix(domain, ".")
	if domain == "" || len(domain) > 253 || !strings.Contains(domain, ".") {
		return "", false
	}
	for _, r := range domain {
		if r > unicode.MaxASCII {
			return "", false
		}
	}

	labels := strings.Split(domain, ".")
	for _, label := range labels {
		if !validDomainLabel(label) {
			return "", false
		}
	}
	if isAllDigits(labels[len(labels)-1]) {
		return "", false
	}
	return domain, true
}

func validDomainLabel(label string) bool {
	if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
		return false
	}
	for _, r := range label {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			continue
		}
		return false
	}
	return true
}

func isAllDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (state *parseState) addInvalid(token string) []string {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}
	if _, exists := state.invalidSeen[token]; exists {
		return nil
	}
	state.invalidSeen[token] = struct{}{}
	return []string{token}
}

func (state *parseState) limitReached(result Result) bool {
	return state.limitReachedWith(result, 0)
}

func (state *parseState) limitReachedWith(result Result, pending int) bool {
	return state.opts.Limit > 0 && len(result.Valid)+pending >= state.opts.Limit
}

func (state *parseState) resolveDomain(domain string) []string {
	if cached, ok := state.domainCache[domain]; ok {
		return cached
	}
	if !state.allowDomainLookup() {
		return nil
	}
	resolver := state.opts.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	timeout := state.opts.LookupTimeout
	if timeout <= 0 {
		timeout = DefaultLookupTimeout
	}

	parentCtx := state.opts.Context
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	addrs, err := resolver.LookupIPAddr(ctx, domain)
	if err != nil {
		state.domainCache[domain] = nil
		return nil
	}

	seen := make(map[string]struct{}, len(addrs))
	ips := make([]string, 0, len(addrs))
	for _, addr := range addrs {
		if addr.IP == nil {
			continue
		}
		ip := addr.IP.String()
		if _, exists := seen[ip]; exists {
			continue
		}
		seen[ip] = struct{}{}
		ips = append(ips, ip)
	}
	state.domainCache[domain] = ips
	return ips
}

// resolveDomainLookupBudget 把候选上限换算成域名查询次数预算。
// 解析失败不占用 Limit，因此必须单独限次，否则失效域名列表可以无限循环。
func resolveDomainLookupBudget(opts Options) int {
	if opts.MaxDomainLookups > 0 {
		return opts.MaxDomainLookups
	}
	budget := opts.Limit * 4
	if budget < minDomainLookupBudget {
		budget = minDomainLookupBudget
	}
	if budget > maxDomainLookupBudget {
		budget = maxDomainLookupBudget
	}
	return budget
}

func (state *parseState) resolveDuration() time.Duration {
	if state.opts.MaxResolveDuration > 0 {
		return state.opts.MaxResolveDuration
	}
	return DefaultResolveDuration
}

func (state *parseState) now() time.Time {
	if state.opts.Now != nil {
		return state.opts.Now()
	}
	return time.Now()
}

// allowDomainLookup 在次数或累计耗时预算耗尽后拒绝继续解析域名，
// 调用方把该域名计入无效候选，解析流程本身继续处理 IP/CIDR。
func (state *parseState) allowDomainLookup() bool {
	if state.domainLookups >= state.domainLookupBudget {
		state.lookupBudgetExceeded = true
		return false
	}
	now := state.now()
	if state.resolveDeadline.IsZero() {
		state.resolveDeadline = now.Add(state.resolveDuration())
	}
	if !now.Before(state.resolveDeadline) {
		state.resolveBudgetExceeded = true
		return false
	}
	state.domainLookups++
	return true
}

func (state *parseState) resolveBudgetWarnings() []string {
	warnings := make([]string, 0, 2)
	if state.lookupBudgetExceeded {
		warnings = append(warnings, i18n.Textf("输入源域名解析次数达到上限 %d，剩余域名已跳过。", "Source domain resolution reached the limit of %d; remaining domains were skipped.", state.domainLookupBudget))
	}
	if state.resolveBudgetExceeded {
		warnings = append(warnings, i18n.Textf("输入源域名解析累计耗时超过 %s 上限，剩余域名已跳过。", "Source domain resolution exceeded the total time budget of %s; remaining domains were skipped.", state.resolveDuration()))
	}
	return warnings
}
