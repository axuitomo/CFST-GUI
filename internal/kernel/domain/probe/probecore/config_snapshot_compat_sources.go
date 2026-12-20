package probecore

import (
	"fmt"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func sanitizeConfigSnapshotSources(value any, options ConfigSnapshotOptions) []map[string]any {
	items, ok := configSnapshotSlice(value)
	if !ok {
		return []map[string]any{}
	}
	sources := make([]map[string]any, 0, len(items))
	for index, item := range items {
		source := configSnapshotMap(item)
		sources = append(sources, sanitizeConfigSnapshotMap(defaultConfigSourceConfig(index, options), source, options))
	}
	return sources
}

func defaultConfigSourceConfig(index int, options ConfigSnapshotOptions) map[string]any {
	return map[string]any{
		"content":            "",
		"colo_filter":        "",
		"colo_filter_mode":   task.ColoFilterModeAllow,
		"enabled":            true,
		"id":                 fmt.Sprintf("source-%d", index+1),
		"ip_limit":           options.DefaultSourceIPLimit,
		"ip_mode":            "traverse",
		"kind":               "url",
		"last_fetched_at":    "",
		"last_fetched_count": 0,
		"name":               i18n.Textf("输入源 %d", "Source %d", index+1),
		"path":               "",
		"status_text":        "",
		"url":                "",
	}
}

func legacyConfigSourceText(snapshot map[string]any, probe map[string]any) string {
	for _, candidate := range []any{
		snapshot["sourceText"],
		snapshot["source_text"],
		probe["ipText"],
		probe["ip_text"],
	} {
		if text := strings.TrimSpace(configSnapshotStringValue(candidate, "")); text != "" {
			return text
		}
	}
	return ""
}

func setConfigFieldFromLegacy(target map[string]any, key string, currentSource map[string]any, legacySource map[string]any, legacyKeys ...string) {
	if hasConfigSnapshotField(currentSource, key) {
		return
	}
	if value, ok := lookupConfigSnapshotValue(legacySource, legacyKeys...); ok && value != nil {
		target[key] = value
	}
}
