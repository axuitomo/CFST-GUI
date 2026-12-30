package notify

import (
	"net"
	"os"
	"slices"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const (
	CloudflareRecordTypeA    = "A"
	CloudflareRecordTypeAAAA = "AAAA"
	CloudflareRecordTypeAll  = "ALL"
)

type UploadSelectionConfig struct {
	CloudflareTopN int `json:"cloudflare_top_n"`
	GitHubTopN     int `json:"github_top_n"`
}

type UploadSelectionResult struct {
	InputRows      []probecore.ProbeRow `json:"input_rows"`
	FilteredRows   []probecore.ProbeRow `json:"filtered_rows"`
	CloudflareRows []probecore.ProbeRow `json:"cloudflare_rows"`
	GitHubRows     []probecore.ProbeRow `json:"github_rows"`
	Warnings       []string             `json:"warnings"`
}

type UploadCloudflareRoutingConfig struct {
	Enabled bool                          `json:"enabled"`
	Rules   []UploadCloudflareRoutingRule `json:"rules"`
}

type UploadCloudflareRoutingRule struct {
	Enabled      bool   `json:"enabled"`
	FilterMode   string `json:"filter_mode"`
	FilterTokens string `json:"filter_tokens"`
	Name         string `json:"name"`
	RecordName   string `json:"record_name"`
	RecordType   string `json:"record_type"`
	TopN         int    `json:"top_n"`
}

type UploadCloudflareRouteSelection struct {
	FilteredCount int                         `json:"filtered_count"`
	InputCount    int                         `json:"input_count"`
	Rows          []probecore.ProbeRow        `json:"rows"`
	Rule          UploadCloudflareRoutingRule `json:"rule"`
	Skipped       bool                        `json:"skipped"`
	Warnings      []string                    `json:"warnings"`
}

func BuildUploadSelection(snapshot map[string]any, rows []probecore.ProbeRow, metric string) (UploadSelectionResult, error) {
	return BuildUploadSelectionWithColoPaths(snapshot, rows, metric, colodict.Paths{})
}

func BuildUploadSelectionWithColoPaths(snapshot map[string]any, rows []probecore.ProbeRow, metric string, _ colodict.Paths) (UploadSelectionResult, error) {
	cfg := uploadSelectionConfigFromSnapshot(snapshot)
	inputRows := cloneProbeRows(rows)
	filteredRows := cloneProbeRows(rows)

	cloudflareRows := limitUploadRows(filteredRows, cfg.CloudflareTopN, metric)
	githubRows := limitUploadRows(filteredRows, cfg.GitHubTopN, metric)

	return UploadSelectionResult{
		InputRows:      inputRows,
		FilteredRows:   filteredRows,
		CloudflareRows: cloudflareRows,
		GitHubRows:     githubRows,
		Warnings:       []string{},
	}, nil
}

func CloudflareRoutingConfigFromSnapshot(snapshot map[string]any) UploadCloudflareRoutingConfig {
	upload := mapValue(snapshot["upload"])
	legacyCloudflare := mapValue(upload["cloudflare"])
	cloudflare := mapValue(snapshot["cloudflare"])
	if len(cloudflare) == 0 {
		cloudflare = legacyCloudflare
	}
	return UploadCloudflareRoutingConfig{
		Enabled: boolValue(firstNonNil(cloudflare["routing_enabled"], cloudflare["routingEnabled"], legacyCloudflare["routing_enabled"], legacyCloudflare["routingEnabled"]), false),
		Rules:   UploadCloudflareRoutingRulesFromAny(firstNonNil(cloudflare["routing_rules"], cloudflare["routingRules"], legacyCloudflare["routing_rules"], legacyCloudflare["routingRules"])),
	}
}

func BuildCloudflareRouteSelections(snapshot map[string]any, rows []probecore.ProbeRow, metric string, paths colodict.Paths) ([]UploadCloudflareRouteSelection, []string) {
	cfg := CloudflareRoutingConfigFromSnapshot(snapshot)
	if !cfg.Enabled || len(cfg.Rules) == 0 {
		return nil, nil
	}
	result := make([]UploadCloudflareRouteSelection, 0, len(cfg.Rules))
	warnings := make([]string, 0)
	for _, rule := range cfg.Rules {
		if !rule.Enabled {
			continue
		}
		selection := UploadCloudflareRouteSelection{InputCount: len(rows), Rule: rule}
		if strings.TrimSpace(rule.RecordName) == "" {
			selection.Skipped = true
			selection.Warnings = append(selection.Warnings, uploadRouteWarning(rule, i18n.Text("目标 DNS 记录名为空，已跳过。", "Target DNS record name is empty, skipped.")))
			result = append(result, selection)
			warnings = append(warnings, selection.Warnings...)
			continue
		}
		routeRows, routeWarnings := filterUploadRowsForCloudflareRoute(rows, rule, paths)
		selection.Warnings = append(selection.Warnings, routeWarnings...)
		// 先按记录类型过滤地址族，再按 top_n 截断，避免双栈测速时被另一族挤占名额。
		routeRows = FilterRowsForCloudflareRecordType(routeRows, rule.RecordType)
		selection.FilteredCount = len(routeRows)
		selection.Rows = limitUploadRows(routeRows, rule.TopN, metric)
		if len(selection.Rows) == 0 {
			selection.Skipped = true
			selection.Warnings = append(selection.Warnings, uploadRouteWarning(rule, i18n.Text("筛选后无匹配 IP，已跳过。", "No matching IP after filtering, skipped.")))
		}
		result = append(result, selection)
		warnings = append(warnings, selection.Warnings...)
	}
	return result, dedupeStrings(warnings)
}

func FilterRowsForCloudflareRecordType(rows []probecore.ProbeRow, recordType string) []probecore.ProbeRow {
	recordType = NormalizeCloudflareRecordType(recordType)
	filtered := make([]probecore.ProbeRow, 0, len(rows))
	for _, row := range rows {
		ip := net.ParseIP(strings.TrimSpace(row.IP))
		if ip == nil {
			continue
		}
		if recordType == CloudflareRecordTypeAll {
			filtered = append(filtered, row)
			continue
		}
		if recordType == CloudflareRecordTypeA && ip.To4() != nil {
			filtered = append(filtered, row)
		}
		if recordType == CloudflareRecordTypeAAAA && ip.To4() == nil {
			filtered = append(filtered, row)
		}
	}
	return filtered
}

func UploadCloudflareRoutingRulesFromAny(value any) []UploadCloudflareRoutingRule {
	items := make([]any, 0)
	switch typed := value.(type) {
	case []any:
		items = typed
	case []map[string]any:
		for _, item := range typed {
			items = append(items, item)
		}
	default:
		return nil
	}
	rules := make([]UploadCloudflareRoutingRule, 0, len(items))
	for _, item := range items {
		raw := mapValue(item)
		if len(raw) == 0 {
			continue
		}
		rules = append(rules, UploadCloudflareRoutingRule{
			Enabled:      boolValue(raw["enabled"], true),
			FilterMode:   normalizeUploadRouteFilterMode(stringValue(firstNonNil(raw["filter_mode"], raw["filterMode"]), "allow")),
			FilterTokens: strings.TrimSpace(stringValue(firstNonNil(raw["filter_tokens"], raw["filterTokens"]), "")),
			Name:         strings.TrimSpace(stringValue(raw["name"], "")),
			RecordName:   strings.TrimSpace(stringValue(firstNonNil(raw["record_name"], raw["recordName"]), "")),
			RecordType:   NormalizeCloudflareRecordType(stringValue(firstNonNil(raw["record_type"], raw["recordType"]), CloudflareRecordTypeA)),
			TopN:         max(0, intValue(firstNonNil(raw["top_n"], raw["topN"]), probecore.DefaultCloudflareUploadTopN)),
		})
	}
	return rules
}

func filterUploadRowsForCloudflareRoute(rows []probecore.ProbeRow, rule UploadCloudflareRoutingRule, paths colodict.Paths) ([]probecore.ProbeRow, []string) {
	rawTokens := strings.TrimSpace(rule.FilterTokens)
	if rawTokens == "" {
		return cloneProbeRows(rows), nil
	}
	colos, unmatched, err := colodict.ResolveTokensToColos(paths, rawTokens)
	if err != nil {
		return nil, []string{uploadRouteWarning(rule, err.Error())}
	}
	warnings := make([]string, 0)
	if len(unmatched) > 0 {
		slices.Sort(unmatched)
		warnings = append(warnings, uploadRouteWarning(rule, i18n.Text("国家/COLO 筛选词未匹配：", "Unmatched country/COLO filters: ")+strings.Join(unmatched, ", ")))
	}
	if len(colos) == 0 {
		return nil, warnings
	}
	entries, routeWarning, err := loadOptionalUploadColoEntries(paths)
	if err != nil {
		return nil, []string{uploadRouteWarning(rule, err.Error())}
	}
	if routeWarning != "" {
		warnings = append(warnings, uploadRouteWarning(rule, routeWarning))
	}
	mode := normalizeUploadRouteFilterMode(rule.FilterMode)
	lookup := colodict.NewColoLookup(entries)
	filtered := make([]probecore.ProbeRow, 0, len(rows))
	for _, row := range rows {
		matched := uploadRouteRowMatchesColos(row, lookup, colos)
		if (mode == "deny" && !matched) || (mode == "allow" && matched) {
			filtered = append(filtered, row)
		}
	}
	return filtered, warnings
}

func loadOptionalUploadColoEntries(paths colodict.Paths) ([]colodict.ColoEntry, string, error) {
	if strings.TrimSpace(paths.Colo) == "" {
		return nil, "", nil
	}
	entries, err := colodict.LoadColoEntries(paths.Colo)
	if err == nil {
		return entries, "", nil
	}
	if os.IsNotExist(err) {
		return nil, i18n.Text("COLO 文件不存在，已仅按结果行自带 COLO 字段筛选：", "COLO file does not exist; filtering by row COLO field only: ") + paths.Colo, nil
	}
	return nil, "", err
}

func uploadRouteRowMatchesColos(row probecore.ProbeRow, lookup *colodict.ColoLookup, colos map[string]struct{}) bool {
	for _, colo := range uploadRouteRowColos(row, lookup) {
		if _, matched := colos[colo]; matched {
			return true
		}
	}
	return false
}

func uploadRouteRowColos(row probecore.ProbeRow, lookup *colodict.ColoLookup) []string {
	result := make([]string, 0, 2)
	seen := make(map[string]struct{}, 2)
	add := func(raw string) {
		colo := strings.ToUpper(strings.TrimSpace(raw))
		if colo == "" || colo == "N/A" {
			return
		}
		if _, exists := seen[colo]; exists {
			return
		}
		seen[colo] = struct{}{}
		result = append(result, colo)
	}
	colo := strings.ToUpper(strings.TrimSpace(row.Colo))
	add(colo)
	if lookup != nil {
		add(lookup.Lookup(row.IP))
	}
	return result
}

func uploadRouteWarning(rule UploadCloudflareRoutingRule, message string) string {
	label := strings.TrimSpace(rule.Name)
	if label == "" {
		label = strings.TrimSpace(rule.RecordName)
	}
	if label == "" {
		label = i18n.Text("未命名规则", "Unnamed Rule")
	}
	return i18n.Textf("分流规则「%s」：%s", "Routing rule \"%s\": %s", label, message)
}

func normalizeUploadRouteFilterMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "deny", "blacklist", "exclude":
		return "deny"
	default:
		return "allow"
	}
}

func NormalizeCloudflareRecordType(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case CloudflareRecordTypeAll:
		return CloudflareRecordTypeAll
	case CloudflareRecordTypeAAAA:
		return CloudflareRecordTypeAAAA
	default:
		return CloudflareRecordTypeA
	}
}

func UploadSelectionConfigFromSnapshot(snapshot map[string]any) UploadSelectionConfig {
	return uploadSelectionConfigFromSnapshot(snapshot)
}

func uploadSelectionConfigFromSnapshot(snapshot map[string]any) UploadSelectionConfig {
	upload := mapValue(snapshot["upload"])
	legacyCloudflare := mapValue(upload["cloudflare"])
	legacyGithub := mapValue(upload["github"])
	cloudflare := mapValue(snapshot["cloudflare"])
	github := mapValue(snapshot["github"])

	return UploadSelectionConfig{
		CloudflareTopN: max(0, intValue(firstNonNil(cloudflare["top_n"], cloudflare["topN"], legacyCloudflare["top_n"], legacyCloudflare["topN"]), probecore.DefaultCloudflareUploadTopN)),
		GitHubTopN:     max(0, intValue(firstNonNil(github["top_n"], github["topN"], legacyGithub["top_n"], legacyGithub["topN"]), probecore.DefaultGitHubUploadTopN)),
	}
}

func limitUploadRows(rows []probecore.ProbeRow, topN int, metric string) []probecore.ProbeRow {
	if len(rows) == 0 {
		return nil
	}
	raw := make([]probecore.ProbeRow, len(rows))
	copy(raw, rows)
	selected := probecore.SelectTopProbeRowsByMetric(raw, topN, metric)
	return cloneProbeRows(selected)
}

func cloneProbeRows(rows []probecore.ProbeRow) []probecore.ProbeRow {
	if len(rows) == 0 {
		return nil
	}
	cloned := make([]probecore.ProbeRow, len(rows))
	copy(cloned, rows)
	return cloned
}

func DedupeStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		result = append(result, trimmed)
	}
	return result
}
