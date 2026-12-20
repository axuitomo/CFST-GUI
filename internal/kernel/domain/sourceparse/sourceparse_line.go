package sourceparse

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func NormalizeIPToken(token string) (string, bool) {
	token = strings.TrimSpace(token)
	token = strings.Trim(token, "[]")
	if token == "" {
		return "", false
	}
	if strings.Contains(token, "/") {
		ip, ipNet, err := net.ParseCIDR(token)
		if err != nil {
			return "", false
		}
		ones, _ := ipNet.Mask.Size()
		return fmt.Sprintf("%s/%d", ip.String(), ones), true
	}
	ip := net.ParseIP(token)
	if ip == nil {
		return "", false
	}
	return ip.String(), true
}

func cleanLine(line string) string {
	line = strings.TrimSpace(line)
	if line == "" {
		return ""
	}
	if hasTerminalHashPort(line) {
		return line
	}
	if idx := strings.IndexByte(line, '#'); idx >= 0 {
		line = line[:idx]
	}
	return strings.TrimSpace(line)
}

func parseLine(line string, state *parseState, result Result) ([]string, []string, map[string]int, map[string]string, []string, int) {
	valid := make([]string, 0)
	invalid := make([]string, 0)
	// ports 只在行内真的带端口时才建：make(map) 一定会分配，平铺 IP 列表下这是每行一次的纯浪费。
	var ports map[string]int
	var domains map[string]string
	warnings := make([]string, 0)
	candidateCount := 0

	line, sourcePort, portWarning := extractLinePort(line)
	if portWarning != "" {
		warnings = append(warnings, portWarning)
	}
	ipCandidates := findIPCandidates(line)
	validIPCount := 0
	invalidIPLike := make(map[string]struct{}, len(ipCandidates))
	for _, candidate := range ipCandidates {
		candidateCount++
		normalized, ok := NormalizeIPToken(candidate)
		if !ok {
			invalid = append(invalid, state.addInvalid(candidate)...)
			invalidIPLike[candidate] = struct{}{}
			continue
		}
		valid = append(valid, normalized)
		if sourcePort > 0 && !strings.Contains(normalized, "/") {
			if ports == nil {
				ports = make(map[string]int, 1)
			}
			ports[normalized] = sourcePort
		}
		validIPCount++
	}
	if validIPCount > 0 {
		return valid, invalid, ports, nil, warnings, candidateCount
	}
	// HTML 页面正文里的标题/脚本文案不应按域名解析或记作非法 IP 噪声。
	if state.isHTML {
		return valid, invalid, ports, nil, warnings, candidateCount
	}

	domainCandidates := domainCandidates(line)
	if len(domainCandidates) == 0 {
		return nil, []string{line}, nil, nil, warnings, 1
	}
	for _, candidate := range domainCandidates {
		if _, exists := invalidIPLike[candidate]; exists {
			continue
		}
		candidateCount++
		domain, ok := NormalizeDomain(candidate)
		if !ok {
			invalid = append(invalid, state.addInvalid(candidate)...)
			continue
		}
		ips := state.resolveDomain(domain)
		if len(ips) == 0 {
			invalid = append(invalid, state.addInvalid(domain)...)
			continue
		}
		for _, ip := range ips {
			if state.limitReachedWith(result, len(valid)) {
				state.truncated = true
				break
			}
			valid = append(valid, ip)
			if domains == nil {
				domains = make(map[string]string, len(ips))
			}
			if _, exists := domains[ip]; !exists {
				domains[ip] = domain
			}
			if sourcePort > 0 {
				if ports == nil {
					ports = make(map[string]int, len(ips))
				}
				ports[ip] = sourcePort
			}
		}
		if state.limitReachedWith(result, len(valid)) {
			state.truncated = true
			break
		}
	}

	return valid, invalid, ports, domains, warnings, candidateCount
}

func extractLinePort(line string) (string, int, string) {
	value := strings.TrimSpace(line)
	if value == "" {
		return line, 0, ""
	}
	if strings.Contains(value, "://") {
		parsed, err := url.Parse(value)
		if err == nil {
			port, ok := parsePort(parsed.Port())
			if ok {
				parsed.Host = parsed.Hostname()
				return parsed.String(), port, ""
			}
		}
		return line, 0, ""
	}
	if normalized, ok := stripCIDRPort(value); ok {
		return normalized, 0, i18n.Text("CIDR 输入暂不支持携带端口，已回退全局测速端口。", "CIDR inputs do not support per-entry ports; fell back to the global test port.")
	}
	if normalized, port, ok := stripHashPort(value); ok {
		if cidrValue, matched := stripCIDRHashPort(normalized, port); matched {
			return cidrValue, 0, i18n.Text("CIDR 输入暂不支持携带端口，已回退全局测速端口。", "CIDR inputs do not support per-entry ports; fell back to the global test port.")
		}
		return normalized, port, ""
	}
	if strings.HasPrefix(value, "[") {
		host, portText, err := net.SplitHostPort(value)
		if err == nil {
			port, ok := parsePort(portText)
			if ok {
				return strings.Trim(host, "[]"), port, ""
			}
		}
		return line, 0, ""
	}
	// 没有冒号就不可能是 host:port：先判一次，省掉每个纯 IP 行一次必然失败的 SplitHostPort 错误分配。
	if strings.IndexByte(value, ':') >= 0 {
		host, portText, err := net.SplitHostPort(value)
		if err == nil {
			port, ok := parsePort(portText)
			if ok {
				return host, port, ""
			}
		}
	}
	lastColon := strings.LastIndex(value, ":")
	if lastColon > 0 && strings.Count(value, ":") == 1 {
		port, ok := parsePort(value[lastColon+1:])
		if ok {
			return value[:lastColon], port, ""
		}
	}
	return line, 0, ""
}

func hasTerminalHashPort(value string) bool {
	_, _, ok := stripHashPort(strings.TrimSpace(value))
	return ok
}

func stripHashPort(value string) (string, int, bool) {
	matches := hashPortPattern.FindStringSubmatch(strings.TrimSpace(value))
	if len(matches) != 3 {
		return "", 0, false
	}
	port, ok := parsePort(matches[2])
	if !ok {
		return "", 0, false
	}
	host := strings.TrimSpace(matches[1])
	if host == "" || strings.Contains(host, "#") || hasExplicitPortPrefix(host) {
		return "", 0, false
	}
	return host, port, true
}

func hasExplicitPortPrefix(host string) bool {
	if _, portText, err := net.SplitHostPort(host); err == nil {
		_, ok := parsePort(portText)
		return ok
	}
	lastColon := strings.LastIndex(host, ":")
	if lastColon > 0 && strings.Count(host, ":") == 1 {
		_, ok := parsePort(host[lastColon+1:])
		return ok
	}
	return false
}

func stripCIDRHashPort(value string, port int) (string, bool) {
	if port <= 0 {
		return "", false
	}
	candidate := strings.Trim(strings.TrimSpace(value), "[]")
	if _, ok := NormalizeIPToken(candidate); !ok || !strings.Contains(candidate, "/") {
		return "", false
	}
	return candidate, true
}

func stripCIDRPort(value string) (string, bool) {
	matches := cidrPortPattern.FindStringSubmatch(strings.TrimSpace(value))
	if len(matches) != 3 {
		return "", false
	}
	if _, ok := parsePort(matches[2]); !ok {
		return "", false
	}
	candidate := strings.Trim(matches[1], "[]")
	if _, ok := NormalizeIPToken(candidate); !ok || !strings.Contains(candidate, "/") {
		return "", false
	}
	return candidate, true
}

func parsePort(value string) (int, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	port, err := strconv.Atoi(value)
	if err != nil {
		return 0, false
	}
	return port, port > 0 && port <= 65535
}

func findIPCandidates(line string) []string {
	matches := ipCandidatePattern.FindAllStringIndex(line, -1)
	if len(matches) == 0 {
		return nil
	}

	candidates := make([]string, 0, len(matches))
	for _, match := range matches {
		if !hasIPCandidateBoundary(line, match[0], match[1]) {
			continue
		}
		candidates = append(candidates, line[match[0]:match[1]])
	}
	return candidates
}

func hasIPCandidateBoundary(line string, start, end int) bool {
	if start > 0 && isIPTokenChar(line[start-1]) {
		return false
	}
	if end < len(line) && isIPTokenChar(line[end]) {
		return false
	}
	return true
}

func isIPTokenChar(b byte) bool {
	return (b >= '0' && b <= '9') ||
		(b >= 'a' && b <= 'z') ||
		(b >= 'A' && b <= 'Z') ||
		b == '_' ||
		b == '-'
}

func domainCandidates(line string) []string {
	urlMatches := urlCandidatePattern.FindAllString(line, -1)
	if len(urlMatches) > 0 {
		candidates := make([]string, 0, len(urlMatches))
		for _, rawURL := range urlMatches {
			parsed, err := url.Parse(rawURL)
			if err != nil {
				continue
			}
			host := strings.TrimSpace(parsed.Hostname())
			if host != "" {
				candidates = append(candidates, host)
			}
		}
		if len(candidates) > 0 {
			return candidates
		}
	}
	return domainCandidatePattern.FindAllString(line, -1)
}
