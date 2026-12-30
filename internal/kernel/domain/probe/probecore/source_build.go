package probecore

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/sourceparse"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const SourceColoFilterPhaseStage2 = "stage2"

const (
	// DefaultSourcePoolLimit 是单个输入源候选池的默认上限，可由 probe.source_pool_limit 覆盖。
	DefaultSourcePoolLimit = 65536
	// MaxSourcePoolLimit 是允许配置的绝对上限。IPv4/IPv6 CIDR 一律按地址展开，
	// 超过该值的配置会被收敛，避免误配把候选池撑到内存无法承受的量级。
	MaxSourcePoolLimit = 1000000
	// sourcePrefilterParseFactor 决定 COLO 预筛阶段的解析预算：预筛必须先展开再过滤，
	// 但解析本身也要受池上限约束，否则超大输入会把候选池阶段撑成无界内存。
	sourcePrefilterParseFactor = 8
)

type MCISCandidate struct {
	IP            string
	Prefix        string
	Colo          string
	ConnectMS     int64
	TLSMS         int64
	TTFBMS        int64
	TotalMS       int64
	ProbeRounds   int
	PrefixSamples int
	PrefixOK      int
	PrefixFail    int
}

type MCISSourceRunner func(tokens []string, limit int) ([]MCISCandidate, []string, error)
type SourceBuildOptions struct {
	Context               context.Context
	Raw                   string
	Name                  string
	Mode                  string
	Limit                 int // 候选池容量；负值表示不限量，按 MaxPoolSize 执行
	MaxPoolSize           int // 候选池上限；<=0 用 DefaultSourcePoolLimit
	Resolver              sourceparse.Resolver
	ColoFilter            string
	ColoMode              string
	ColoDictionaryPaths   colodict.Paths
	SourceColoFilterPhase string
	PreserveCIDR          bool
	MCISRunner            MCISSourceRunner
}

type SourceBuildResult struct {
	Entries          []string
	MCISCandidates   []MCISCandidate
	InvalidCount     int
	DuplicateCount   int
	SourceDomains    map[string]string
	SourcePorts      map[string]int
	ColoFilterActive bool
	ColoFilterColos  []string
	Warnings         []string
}

func BuildSourceEntries(options SourceBuildOptions) (SourceBuildResult, error) {
	ctx := options.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SourceBuildResult{}, err
	}
	name := strings.TrimSpace(options.Name)
	if name == "" {
		name = i18n.Text("输入源", "Source")
	}
	ceiling := options.MaxPoolSize
	if ceiling <= 0 {
		ceiling = DefaultSourcePoolLimit
	}
	if ceiling > MaxSourcePoolLimit {
		ceiling = MaxSourcePoolLimit
	}
	limit := options.Limit
	limitWarnings := []string(nil)
	if limit < 0 {
		// 负值表示"不限量"，在池物化边界收敛为用户可配置的池上限。
		limit = ceiling
	} else if limit > ceiling {
		limitWarnings = append(limitWarnings, i18n.Textf("输入源 %s 的候选上限 %d 超过池上限 %d，已按上限执行。", "Source %s candidate limit %d exceeds pool ceiling %d; capped at ceiling.", name, limit, ceiling))
		limit = ceiling
	}
	mode := strings.TrimSpace(options.Mode)
	if mode == "" {
		mode = "traverse"
	}
	parseLimit := limit
	prefilterParseBudget := 0
	sourceColoFilter := strings.TrimSpace(options.ColoFilter)
	sourceColoMode := task.NormalizeColoFilterMode(options.ColoMode)
	sourceColos := []string(nil)
	sourceColoActive := sourceColoFilter != ""
	sourceColoWarnings := []string(nil)
	if sourceColoFilter != "" {
		resolvedColos, unmatched, err := colodict.ResolveTokensToColos(options.ColoDictionaryPaths, sourceColoFilter)
		if err != nil {
			phase := i18n.Text("预检查阶段", "Precheck stage")
			if options.SourceColoFilterPhase == SourceColoFilterPhaseStage2 {
				phase = i18n.Text("第二阶段", "Stage 2")
			}
			return SourceBuildResult{}, fmt.Errorf("%s: %w", i18n.Textf("输入源 %s 设置了 COLO 筛选（%s），需要先更新/处理 COLO 词典", "Source %s has COLO filter (%s) set; please update/process the COLO dictionary first", name, phase), err)
		}
		sourceColos = sortedStringKeys(resolvedColos)
		if len(unmatched) > 0 {
			slices.Sort(unmatched)
			phase := i18n.Text("预检查阶段", "Precheck stage")
			if options.SourceColoFilterPhase == SourceColoFilterPhaseStage2 {
				phase = i18n.Text("第二阶段", "Stage 2")
			}
			sourceColoWarnings = append(sourceColoWarnings, i18n.Textf("输入源 %s 设置了 COLO 筛选（%s），但筛选词未匹配：%s。", "Source %s has COLO filter (%s) set, but terms did not match: %s.", name, phase, strings.Join(unmatched, ", ")))
		}
	}
	if sourceColoFilter != "" && options.SourceColoFilterPhase != SourceColoFilterPhaseStage2 {
		// 预筛要在展开前看到尽量多的候选，但解析不能无界：按池上限的倍数给预算，
		// 超出预算的候选会被截断并告警（可调大 probe.source_pool_limit）。
		prefilterParseBudget = ceiling * sourcePrefilterParseFactor
		parseLimit = prefilterParseBudget
	}

	parsed := sourceparse.Parse(options.Raw, sourceparse.Options{Context: ctx, Limit: parseLimit, Resolver: options.Resolver})
	if err := ctx.Err(); err != nil {
		return SourceBuildResult{}, err
	}
	normalizedTokens := append([]string(nil), parsed.Valid...)
	sourceDomains := CloneStringMap(parsed.SourceDomains)
	sourcePorts := CloneStringIntMap(parsed.Ports)
	invalidCount := len(parsed.Invalid)
	warnings := append([]string(nil), parsed.Warnings...)
	warnings = append(warnings, sourceColoWarnings...)
	warnings = append(warnings, limitWarnings...)
	if invalidCount > 0 {
		warnings = append(warnings, i18n.Textf("输入源 %s 忽略了 %d 条无效 IP/CIDR/域名。", "Source %s ignored %d invalid IP/CIDR/domain entries.", name, invalidCount))
	}
	if len(normalizedTokens) == 0 {
		if parsed.IsHTML {
			return SourceBuildResult{
				InvalidCount:     invalidCount,
				SourcePorts:      sourcePorts,
				ColoFilterActive: sourceColoActive,
				ColoFilterColos:  sourceColos,
				Warnings:         DedupeStrings(warnings),
			}, errors.New(i18n.Textf("输入源 %s 返回了 HTML 网页且未检测到可用 IP/CIDR（页面可能需要脚本加载），请改用纯文本（.txt）或 API 链接", "Source %s returned an HTML page with no usable IP/CIDR entries (the page may require script loading); please use a plain text (.txt) or API link instead.", name))
		}
		return SourceBuildResult{
			InvalidCount:     invalidCount,
			SourcePorts:      sourcePorts,
			ColoFilterActive: sourceColoActive,
			ColoFilterColos:  sourceColos,
			Warnings:         warnings,
		}, nil
	}

	if sourceColoFilter != "" {
		if options.SourceColoFilterPhase != SourceColoFilterPhaseStage2 {
			if len(sourceColos) == 0 && sourceColoMode != task.ColoFilterModeDeny {
				warnings = append(warnings, i18n.Textf("输入源 %s 的 COLO 筛选没有匹配候选。", "No candidates matched the COLO filter for source %s.", name))
				return SourceBuildResult{
					InvalidCount:     invalidCount,
					SourcePorts:      sourcePorts,
					ColoFilterActive: sourceColoActive,
					ColoFilterColos:  sourceColos,
					Warnings:         DedupeStrings(warnings),
				}, nil
			}
			coloFilter, err := colodict.NewModeFilterForTokens(options.ColoDictionaryPaths, sourceColoFilter, normalizedTokens, sourceColoMode)
			if err != nil {
				if colodict.HasCountryToken(sourceColoFilter) {
					return SourceBuildResult{InvalidCount: invalidCount, SourcePorts: sourcePorts, ColoFilterActive: sourceColoActive, ColoFilterColos: sourceColos, Warnings: warnings}, err
				}
				warnings = append(warnings, i18n.Textf("输入源 %s 的 COLO 预筛需要本地 COLO 词典，已保留原始候选：%v", "COLO precheck for source %s requires a local COLO dictionary; original candidates kept: %v", name, err))
				coloFilter = nil
			}
			if err == nil && coloFilter != nil {
				filteredTokens := make([]string, 0, len(normalizedTokens))
				for _, token := range normalizedTokens {
					if err := ctx.Err(); err != nil {
						return SourceBuildResult{}, err
					}
					filteredTokens = append(filteredTokens, coloFilter.FilterToken(token)...)
				}
				if len(filteredTokens) == 0 {
					warnings = append(warnings, i18n.Textf("输入源 %s 的 COLO 筛选没有匹配候选。", "No candidates matched the COLO filter for source %s.", name))
					return SourceBuildResult{InvalidCount: invalidCount, SourcePorts: sourcePorts, ColoFilterActive: sourceColoActive, ColoFilterColos: sourceColos, Warnings: DedupeStrings(warnings)}, nil
				}
				normalizedTokens = filteredTokens
				warnings = append(warnings, i18n.Textf("输入源 %s 已按 COLO %s %s 预筛候选。", "Source %s pre-filtered candidates by COLO %s %s.", name, ColoModeLabel(sourceColoMode), sourceColoFilter))
			}
		} else {
			warnings = append(warnings, i18n.Textf("输入源 %s 的 COLO %s %s 将在第二阶段起效。", "COLO %s %s for source %s will take effect in stage 2.", ColoModeLabel(sourceColoMode), sourceColoFilter, name))
		}
	}

	if options.PreserveCIDR {
		entries, duplicateCount, truncated := buildPreviewEntriesPreservingCIDR(normalizedTokens, limit)
		if parsed.Truncated {
			if prefilterParseBudget > 0 {
				warnings = append(warnings, i18n.Textf("输入源 %s 的 COLO 预筛解析达到预算 %d 条，剩余候选未解析；可调大 probe.source_pool_limit。", "COLO precheck parsing for source %s reached budget (%d); remaining candidates were not parsed (increase probe.source_pool_limit).", name, prefilterParseBudget))
			} else {
				warnings = append(warnings, i18n.Textf("输入源 %s 达到 IP 上限 %d，已截断候选列表。", "Source %s reached IP limit %d; candidate list truncated.", name, limit))
			}
		}
		if truncated {
			warnings = append(warnings, i18n.Textf("输入源 %s 达到 IP 上限 %d，已截断候选列表。", "Source %s reached IP limit %d; candidate list truncated.", name, limit))
		}
		sourceDomains = PruneStringMapToEntries(sourceDomains, entries)
		sourcePorts = PrunePortsToEntries(sourcePorts, entries)
		return SourceBuildResult{
			Entries:          entries,
			InvalidCount:     invalidCount,
			DuplicateCount:   duplicateCount,
			SourceDomains:    sourceDomains,
			SourcePorts:      sourcePorts,
			ColoFilterActive: sourceColoActive,
			ColoFilterColos:  sourceColos,
			Warnings:         DedupeStrings(warnings),
		}, nil
	}

	if mode == "mcis" {
		if options.MCISRunner == nil {
			return SourceBuildResult{InvalidCount: invalidCount, SourcePorts: sourcePorts, ColoFilterActive: sourceColoActive, ColoFilterColos: sourceColos, Warnings: warnings}, errors.New(i18n.Textf("输入源 %s 缺少 MICS 抽样执行器", "Source %s is missing an MCIS sampling runner", name))
		}
		candidates, mcisWarnings, err := options.MCISRunner(normalizedTokens, limit)
		warnings = append(warnings, mcisWarnings...)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return SourceBuildResult{}, ctxErr
		}
		if err != nil {
			return SourceBuildResult{InvalidCount: invalidCount, ColoFilterActive: sourceColoActive, ColoFilterColos: sourceColos, Warnings: warnings}, err
		}
		entries := make([]string, 0, len(candidates))
		for _, candidate := range candidates {
			if strings.TrimSpace(candidate.IP) != "" {
				entries = append(entries, candidate.IP)
			}
		}
		if len(entries) >= limit {
			warnings = append(warnings, i18n.Textf("输入源 %s 达到 IP 上限 %d，已截断候选列表。", "Source %s reached IP limit %d; candidate list truncated.", name, limit))
		}
		if len(sourcePorts) > 0 {
			warnings = append(warnings, i18n.Textf("输入源 %s 使用 MICS 抽样时暂不继承源端口，已回退全局测速端口。", "Source %s does not inherit source ports when using MCIS sampling; falling back to global test port.", name))
		}
		sourceDomains = PruneStringMapToEntries(sourceDomains, entries)
		return SourceBuildResult{Entries: entries, MCISCandidates: candidates, InvalidCount: invalidCount, SourceDomains: sourceDomains, ColoFilterActive: sourceColoActive, ColoFilterColos: sourceColos, Warnings: DedupeStrings(warnings)}, nil
	}

	entries, duplicateCount, builderTruncated, err := buildTraverseEntriesContext(ctx, normalizedTokens, limit)
	if err != nil {
		return SourceBuildResult{}, err
	}
	if parsed.Truncated {
		if prefilterParseBudget > 0 {
			warnings = append(warnings, i18n.Textf("输入源 %s 的 COLO 预筛解析达到预算 %d 条，剩余候选未解析；可调大 probe.source_pool_limit。", "COLO precheck parsing for source %s reached budget (%d); remaining candidates were not parsed (increase probe.source_pool_limit).", name, prefilterParseBudget))
		} else {
			warnings = append(warnings, i18n.Textf("输入源 %s 达到 IP 上限 %d，已截断候选列表。", "Source %s reached IP limit %d; candidate list truncated.", name, limit))
		}
	}
	if builderTruncated {
		warnings = append(warnings, i18n.Textf("输入源 %s 达到 IP 上限 %d，已截断候选列表。", "Source %s reached IP limit %d; candidate list truncated.", name, limit))
	}
	sourceDomains = PruneStringMapToEntries(sourceDomains, entries)
	sourcePorts = PrunePortsToEntries(sourcePorts, entries)

	return SourceBuildResult{
		Entries:          entries,
		InvalidCount:     invalidCount,
		DuplicateCount:   duplicateCount,
		SourceDomains:    sourceDomains,
		SourcePorts:      sourcePorts,
		ColoFilterActive: sourceColoActive,
		ColoFilterColos:  sourceColos,
		Warnings:         DedupeStrings(warnings),
	}, nil
}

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
	initialCap := min(max(limit, 0), 4096)
	entries := make([]string, 0, initialCap)
	seen := make(map[string]struct{}, initialCap)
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

func enumerateCIDRIPs(ipNet *net.IPNet, limit int) ([]string, bool) {
	entries, truncated, _ := enumerateCIDRIPsContext(context.Background(), ipNet, limit)
	return entries, truncated
}

func enumerateCIDRIPsContext(ctx context.Context, ipNet *net.IPNet, limit int) ([]string, bool, error) {
	if limit <= 0 {
		return nil, true, nil
	}
	ones, bits := ipNet.Mask.Size()
	current := cloneIPForBits(ipNet.IP, bits)
	hostBits := bits - ones
	if bits == 128 {
		// IPv6 按 /64 步进枚举。
		hostBits = max(64-ones, 0)
	}
	initialCap := min(limit, 256)
	if hostBits >= 0 && hostBits < 8 {
		initialCap = min(initialCap, 1<<hostBits)
	}
	entries := make([]string, 0, initialCap)

	for len(entries) < limit && ipNet.Contains(current) {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		entries = append(entries, current.String())
		if bits == 128 {
			incrementIPv6Network64(current)
		} else {
			incrementIP(current)
		}
	}

	return entries, ipNet.Contains(current), nil
}

func incrementIPv6Network64(ip net.IP) {
	for i := 7; i >= 0; i-- {
		ip[i]++
		if ip[i] != 0 {
			return
		}
	}
}

func cloneIPForBits(ip net.IP, bits int) net.IP {
	if bits == 32 {
		return append(net.IP(nil), ip.To4()...)
	}
	return append(net.IP(nil), ip.To16()...)
}

func incrementIP(ip net.IP) {
	for i := len(ip) - 1; i >= 0; i-- {
		ip[i]++
		if ip[i] != 0 {
			return
		}
	}
}
