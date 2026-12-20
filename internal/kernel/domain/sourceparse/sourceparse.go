package sourceparse

import (
	"context"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"golang.org/x/net/html"
)

const DefaultLookupTimeout = 3 * time.Second

// DefaultResolveDuration 限制一次解析中所有域名查询的累计耗时。
// 域名解析不受候选数上限约束（解析失败不会占用 Limit），因此必须另设预算，
// 否则一份大量失效域名的输入会让阶段 0 长时间无响应。
const DefaultResolveDuration = 30 * time.Second

const (
	minDomainLookupBudget = 1024
	maxDomainLookupBudget = 20000
)

var (
	ipCandidatePattern     = regexp.MustCompile(`(?i)(?:\b(?:\d{1,3}\.){3}\d{1,3}(?:/\d{1,2})?\b|\[?[0-9a-f]{0,4}(?::[0-9a-f]{0,4}){2,}\]?(?:/\d{1,3})?)`)
	urlCandidatePattern    = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s,;]+`)
	domainCandidatePattern = regexp.MustCompile(`(?i)\b(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.?\b`)
	cidrPortPattern        = regexp.MustCompile(`(?i)^(\[?[0-9a-f:.]+\]?(?:/\d{1,3})):(\d{1,5})$`)
	hashPortPattern        = regexp.MustCompile(`^(.*?)(?:#)(\d{1,5})$`)
)

type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

type Options struct {
	Context       context.Context
	Limit         int
	LookupTimeout time.Duration
	Resolver      Resolver
	// MaxDomainLookups 覆盖域名查询次数预算；<=0 时按 Limit 推导（1024~20000）。
	MaxDomainLookups int
	// MaxResolveDuration 覆盖域名查询累计耗时预算；<=0 时使用 DefaultResolveDuration。
	MaxResolveDuration time.Duration
	// Now 仅用于测试预算判定。
	Now func() time.Time
}

type Result struct {
	CandidateCount int
	Invalid        []string
	Ports          map[string]int
	SourceDomains  map[string]string
	RawLineCount   int
	Valid          []string
	Warnings       []string
	IsHTML         bool
	// Truncated 表示因为 Limit 而跳过了仍在输入的候选，用于上层给出准确的截断提示。
	Truncated bool
}

type parseState struct {
	domainCache map[string][]string
	invalidSeen map[string]struct{}
	opts        Options
	isHTML      bool

	domainLookupBudget    int
	domainLookups         int
	resolveDeadline       time.Time
	lookupBudgetExceeded  bool
	resolveBudgetExceeded bool
	truncated             bool
}

func Parse(raw string, opts Options) Result {
	raw = strings.TrimPrefix(raw, "\ufeff")
	isHTML := looksLikeHTML(raw)
	if isHTML {
		raw = extractHTMLText(raw)
	}
	normalized := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(raw)
	lines := strings.Split(normalized, "\n")
	result := Result{RawLineCount: len(lines), IsHTML: isHTML}
	state := parseState{
		domainCache:        make(map[string][]string),
		invalidSeen:        make(map[string]struct{}),
		opts:               opts,
		isHTML:             isHTML,
		domainLookupBudget: resolveDomainLookupBudget(opts),
	}

	for _, line := range lines {
		if state.contextCanceled() {
			break
		}
		line = cleanLine(line)
		if line == "" {
			continue
		}
		// 先剔除空行/注释行再判断上限：文件末尾的换行不应触发假的截断告警。
		if state.limitReached(result) {
			state.truncated = true
			break
		}

		lineValid, lineInvalid, linePorts, lineDomains, lineWarnings, candidateCount := parseLine(line, &state, result)
		result.CandidateCount += candidateCount
		result.Valid = append(result.Valid, lineValid...)
		result.Invalid = append(result.Invalid, lineInvalid...)
		result.Warnings = append(result.Warnings, lineWarnings...)
		if len(linePorts) > 0 {
			if result.Ports == nil {
				result.Ports = make(map[string]int)
			}
			for token, port := range linePorts {
				result.Ports[token] = port
			}
		}
		if len(lineDomains) > 0 {
			if result.SourceDomains == nil {
				result.SourceDomains = make(map[string]string)
			}
			for ip, domain := range lineDomains {
				if _, exists := result.SourceDomains[ip]; !exists {
					result.SourceDomains[ip] = domain
				}
			}
		}
	}

	result.Truncated = state.truncated
	if isHTML && len(result.Valid) > 0 {
		result.Warnings = append(result.Warnings, i18n.Text("检测到 HTML 网页响应，已自动跳过页面脚本与标签，仅提取其中的 IP/CIDR 候选。", "Detected an HTML page response; skipped scripts and tags and extracted only IP/CIDR candidates."))
	}
	result.Warnings = append(result.Warnings, state.resolveBudgetWarnings()...)
	return result
}

func looksLikeHTML(raw string) bool {
	trimmed := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
	if !strings.HasPrefix(trimmed, "<") {
		return false
	}
	sample := strings.ToLower(trimmed[:min(len(trimmed), 2048)])
	return strings.HasPrefix(sample, "<!doctype html") ||
		strings.HasPrefix(sample, "<html") ||
		strings.Contains(sample, "<html") ||
		strings.Contains(sample, "<head") ||
		strings.Contains(sample, "<body")
}

func extractHTMLText(raw string) string {
	tokenizer := html.NewTokenizer(strings.NewReader(raw))
	var b strings.Builder
	skipDepth := 0
	for {
		tt := tokenizer.Next()
		switch tt {
		case html.ErrorToken:
			return b.String()
		case html.StartTagToken:
			nameBytes, _ := tokenizer.TagName()
			if isIgnoredHTMLContainer(strings.ToLower(string(nameBytes))) {
				skipDepth++
				continue
			}
			b.WriteByte('\n')
		case html.EndTagToken:
			nameBytes, _ := tokenizer.TagName()
			if isIgnoredHTMLContainer(strings.ToLower(string(nameBytes))) {
				if skipDepth > 0 {
					skipDepth--
				}
				continue
			}
			b.WriteByte('\n')
		case html.SelfClosingTagToken:
			if skipDepth == 0 {
				b.WriteByte('\n')
			}
		case html.TextToken:
			if skipDepth == 0 {
				text := strings.TrimSpace(string(tokenizer.Text()))
				if text != "" {
					b.WriteString(text)
					b.WriteByte('\n')
				}
			}
		}
	}
}

func isIgnoredHTMLContainer(tag string) bool {
	switch tag {
	case "head", "script", "style", "noscript", "template", "svg":
		return true
	default:
		return false
	}
}

func (state *parseState) contextCanceled() bool {
	return state.opts.Context != nil && state.opts.Context.Err() != nil
}
