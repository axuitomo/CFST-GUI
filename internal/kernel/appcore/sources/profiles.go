package sources

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/fileio"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/jsoncompat"
)

const (
	DefaultSourceProfileID             = "source-profile-default"
	DefaultV4SourceProfileID           = "source-profile-default-v4"
	DefaultV4SourceProfileName         = "默认组V4"
	DefaultV4SourceID                  = "default-source-v4"
	DefaultV4SourceName                = "CloudflareSpeedTest IPv4"
	DefaultV4SourceURL                 = "https://cdn.jsdelivr.net/gh/XIU2/CloudflareSpeedTest@master/ip.txt"
	DefaultV6SourceProfileID           = "source-profile-default-v6"
	DefaultV6SourceProfileName         = "默认组V6"
	DefaultV6SourceID                  = "default-source-v6"
	DefaultV6SourceName                = "CloudflareSpeedTest IPv6"
	DefaultV6SourceURL                 = "https://cdn.jsdelivr.net/gh/XIU2/CloudflareSpeedTest@master/ipv6.txt"
	DefaultSourceProfilesSchemaVersion = "cfst-gui-source-profiles-v1"
	RecentRunSourceProfileID           = "source-profile-recent-run"
	RecentRunSourceProfileName         = "最近运行输入源"
	SchedulerSourceProfileActionUpdate = "update_recent_run_source_profile"
)

func ApplySchedulerSourceProfileAction(store contracts.SourceProfileStore, sources []contracts.Source, action string, now time.Time) (contracts.SourceProfileStore, string, bool) {
	return ApplySchedulerSourceProfileActionWithMode(store, sources, action, "", now)
}

func ApplySchedulerSourceProfileActionWithMode(store contracts.SourceProfileStore, sources []contracts.Source, action string, groupIPMode string, now time.Time) (contracts.SourceProfileStore, string, bool) {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "none", "disabled", "skip", "skipped":
		return store, "skipped", false
	case SchedulerSourceProfileActionUpdate:
	default:
		return store, "unsupported", false
	}
	timestamp := now.Format(time.RFC3339)
	cleaned := CloneSources(sources)
	clearInactiveSourceContents(cleaned)
	ipMode := SourceGroupIPMode(groupIPMode, cleaned)
	cleaned = SourcesWithGroupIPMode(cleaned, ipMode)
	coloFilter, coloFilterMode := SourceGroupColoFilterSettings(cleaned)
	activeID := strings.TrimSpace(store.ActiveProfileID)
	if activeID != "" {
		for index := range store.Items {
			if store.Items[index].ID == activeID && sourceProfileMatchesConfig(store.Items[index], ipMode, coloFilter, coloFilterMode, cleaned) {
				return store, "unchanged", false
			}
		}
	}
	for index := range store.Items {
		if store.Items[index].ID != RecentRunSourceProfileID && sourceProfileMatchesConfig(store.Items[index], ipMode, coloFilter, coloFilterMode, cleaned) {
			store.ActiveProfileID = store.Items[index].ID
			return store, "reused", true
		}
	}
	for index := range store.Items {
		if store.Items[index].ID == RecentRunSourceProfileID && sourceProfileMatchesConfig(store.Items[index], ipMode, coloFilter, coloFilterMode, cleaned) {
			store.ActiveProfileID = RecentRunSourceProfileID
			return store, "reused", true
		}
	}
	for index := range store.Items {
		if store.Items[index].ID != RecentRunSourceProfileID {
			continue
		}
		store.Items[index].Name = i18n.Text(RecentRunSourceProfileName, "Recent Run Sources")
		store.Items[index].Sources = cleaned
		store.Items[index].ColoFilter = coloFilter
		store.Items[index].ColoFilterMode = coloFilterMode
		store.Items[index].IPMode = ipMode
		if strings.TrimSpace(store.Items[index].CreatedAt) == "" {
			store.Items[index].CreatedAt = timestamp
		}
		store.Items[index].UpdatedAt = timestamp
		store.ActiveProfileID = RecentRunSourceProfileID
		return store, "updated", true
	}
	store.Items = append(store.Items, contracts.SourceProfileItem{
		CreatedAt:      timestamp,
		ID:             RecentRunSourceProfileID,
		Name:           i18n.Text(RecentRunSourceProfileName, "Recent Run Sources"),
		IPMode:         ipMode,
		ColoFilter:     coloFilter,
		ColoFilterMode: coloFilterMode,
		Sources:        cleaned,
		UpdatedAt:      timestamp,
	})
	store.ActiveProfileID = RecentRunSourceProfileID
	return store, "created", true
}

func LoadSourceProfileStore(path string, schemaVersion string) (contracts.SourceProfileStore, error) {
	store := contracts.SourceProfileStore{
		Items:         []contracts.SourceProfileItem{},
		SchemaVersion: schemaVersion,
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return store, nil
		}
		return store, err
	}
	if _, err := jsoncompat.UnmarshalJSONCompat(raw, &store); err != nil {
		return store, err
	}
	if store.Items == nil {
		store.Items = []contracts.SourceProfileItem{}
	}
	if store.SchemaVersion == "" {
		store.SchemaVersion = schemaVersion
	}
	dedupeSourceProfileIDs(&store)
	NormalizeSourceProfileIPModes(&store)
	NormalizeSourceProfileColoFilters(&store)
	StripInactiveSourceContents(&store)
	return store, nil
}

func SaveSourceProfileStore(path string, store contracts.SourceProfileStore, schemaVersion string) error {
	return SaveSourceProfileStoreAt(path, store, schemaVersion, time.Now())
}

func SaveSourceProfileStoreAt(path string, store contracts.SourceProfileStore, schemaVersion string, now time.Time) error {
	store.SchemaVersion = schemaVersion
	store.UpdatedAt = now.Format(time.RFC3339)
	if store.Items == nil {
		store.Items = []contracts.SourceProfileItem{}
	}
	dedupeSourceProfileIDs(&store)
	NormalizeSourceProfileIPModes(&store)
	NormalizeSourceProfileColoFilters(&store)
	raw, err := MarshalSourceProfileStore(store)
	if err != nil {
		return err
	}
	return fileio.WriteFileAtomic(path, raw, 0o600)
}

func WriteCompactedSourceProfileStore(path string, store contracts.SourceProfileStore, schemaVersion string) ([]byte, error) {
	if store.SchemaVersion == "" {
		store.SchemaVersion = schemaVersion
	}
	if store.Items == nil {
		store.Items = []contracts.SourceProfileItem{}
	}
	dedupeSourceProfileIDs(&store)
	NormalizeSourceProfileIPModes(&store)
	NormalizeSourceProfileColoFilters(&store)
	raw, err := MarshalSourceProfileStore(store)
	if err != nil {
		return nil, err
	}
	if err := fileio.WriteFileAtomic(path, raw, 0o600); err != nil {
		return nil, err
	}
	return raw, nil
}

func MarshalSourceProfileStore(store contracts.SourceProfileStore) ([]byte, error) {
	cloned := CloneSourceProfileStore(store)
	StripInactiveSourceContents(&cloned)
	return json.Marshal(cloned)
}

func sourceProfileMatchesConfig(item contracts.SourceProfileItem, ipMode, coloFilter, coloFilterMode string, target []contracts.Source) bool {
	if SourceGroupIPMode(item.IPMode, item.Sources) != ipMode {
		return false
	}
	itemColoFilter := strings.TrimSpace(item.ColoFilter)
	itemColoMode := normalizeSourceGroupColoFilterMode(item.ColoFilterMode)
	if itemColoMode == "" {
		itemColoFilter, itemColoMode = SourceGroupColoFilterSettings(item.Sources)
	}
	if itemColoFilter != coloFilter || itemColoMode != coloFilterMode {
		return false
	}
	if len(item.Sources) != len(target) {
		return false
	}
	for index := range target {
		if !sourcesMatchConfig(item.Sources[index], target[index]) {
			return false
		}
	}
	return true
}

func sourcesMatchConfig(a, b contracts.Source) bool {
	kindA, kindB := SourceKind(a), SourceKind(b)
	if kindA != kindB {
		return false
	}
	contentA, contentB := "", ""
	pathA, pathB := "", ""
	urlA, urlB := "", ""
	switch kindA {
	case "inline":
		contentA, contentB = a.Content, b.Content
	case "file":
		pathA, pathB = strings.TrimSpace(a.Path), strings.TrimSpace(b.Path)
	default:
		urlA, urlB = strings.TrimSpace(a.URL), strings.TrimSpace(b.URL)
	}
	return strings.TrimSpace(a.ID) == strings.TrimSpace(b.ID) &&
		strings.TrimSpace(a.Name) == strings.TrimSpace(b.Name) &&
		strings.TrimSpace(a.Label) == strings.TrimSpace(b.Label) &&
		SourceEnabled(a) == SourceEnabled(b) &&
		SourceIPMode(a) == SourceIPMode(b) &&
		strings.TrimSpace(a.ColoFilter) == strings.TrimSpace(b.ColoFilter) &&
		task.NormalizeColoFilterMode(a.ColoFilterMode) == task.NormalizeColoFilterMode(b.ColoFilterMode) &&
		pathA == pathB &&
		urlA == urlB &&
		contentA == contentB
}

func BlankSourceProfileStore(now string, schemaVersion string) contracts.SourceProfileStore {
	now = strings.TrimSpace(now)
	if now == "" {
		now = time.Now().Format(time.RFC3339)
	}
	return contracts.SourceProfileStore{
		ActiveProfileID: DefaultSourceProfileID,
		Items: []contracts.SourceProfileItem{
			{
				CreatedAt:      now,
				ID:             DefaultSourceProfileID,
				Name:           i18n.Text("默认输入源", "Default Sources"),
				IPMode:         "traverse",
				ColoFilterMode: task.ColoFilterModeAllow,
				Sources:        []contracts.Source{},
				UpdatedAt:      now,
			},
		},
		SchemaVersion: schemaVersion,
		UpdatedAt:     now,
	}
}

func BuiltinDefaultSourceProfiles(now string, ipMode ...string) []contracts.SourceProfileItem {
	mode := "traverse"
	if len(ipMode) > 0 {
		if normalized := probecore.NormalizeSourceGroupIPMode(ipMode[0]); normalized != "" {
			mode = normalized
		}
	}
	return []contracts.SourceProfileItem{
		{
			CreatedAt:      now,
			ID:             DefaultV4SourceProfileID,
			Name:           i18n.Text(DefaultV4SourceProfileName, "Default Group V4"),
			IPMode:         mode,
			ColoFilterMode: task.ColoFilterModeAllow,
			Sources: []contracts.Source{
				{
					ColoFilterMode: task.ColoFilterModeAllow,
					Enabled:        true,
					ID:             DefaultV4SourceID,
					IPLimit:        -1,
					IPMode:         mode,
					Kind:           "url",
					Name:           DefaultV4SourceName,
					URL:            DefaultV4SourceURL,
				},
			},
			UpdatedAt: now,
		},
		{
			CreatedAt:      now,
			ID:             DefaultV6SourceProfileID,
			Name:           i18n.Text(DefaultV6SourceProfileName, "Default Group V6"),
			IPMode:         mode,
			ColoFilterMode: task.ColoFilterModeAllow,
			Sources: []contracts.Source{
				{
					ColoFilterMode: task.ColoFilterModeAllow,
					Enabled:        true,
					ID:             DefaultV6SourceID,
					IPLimit:        -1,
					IPMode:         mode,
					Kind:           "url",
					Name:           DefaultV6SourceName,
					URL:            DefaultV6SourceURL,
				},
			},
			UpdatedAt: now,
		},
	}
}

func EnsureDefaultSourceProfiles(store *contracts.SourceProfileStore, now string) bool {
	if store == nil {
		return false
	}
	now = strings.TrimSpace(now)
	if now == "" {
		now = time.Now().Format(time.RFC3339)
	}
	if IsBlankSourceProfilePlaceholder(*store, DefaultSourceProfileID) {
		store.Items = BuiltinDefaultSourceProfiles(now, store.Items[0].IPMode)
		store.ActiveProfileID = DefaultV4SourceProfileID
		return true
	}

	hasV4 := false
	hasV6 := false
	for _, item := range store.Items {
		name := strings.TrimSpace(item.Name)
		if item.ID == DefaultV4SourceProfileID || name == DefaultV4SourceProfileName || name == "Default Group V4" {
			hasV4 = true
		}
		if item.ID == DefaultV6SourceProfileID || name == DefaultV6SourceProfileName || name == "Default Group V6" {
			hasV6 = true
		}
	}
	if hasV4 && hasV6 {
		return false
	}
	for _, builtin := range BuiltinDefaultSourceProfiles(now) {
		if builtin.ID == DefaultV4SourceProfileID && !hasV4 {
			store.Items = append(store.Items, builtin)
		}
		if builtin.ID == DefaultV6SourceProfileID && !hasV6 {
			store.Items = append(store.Items, builtin)
		}
	}
	if strings.TrimSpace(store.ActiveProfileID) == "" && len(store.Items) > 0 {
		store.ActiveProfileID = store.Items[0].ID
	}
	return true
}

func DefaultSourceProfileStoreFromSnapshot(snapshot map[string]any, defaultSnapshot map[string]any, schemaVersion string) contracts.SourceProfileStore {
	sources := SourcesFromAny(snapshot["sources"])
	if len(sources) == 0 {
		sources = SourcesFromAny(defaultSnapshot["sources"])
	}
	coloFilter, coloFilterMode := SourceGroupColoFilterSettings(sources)
	return contracts.SourceProfileStore{
		ActiveProfileID: DefaultSourceProfileID,
		Items: []contracts.SourceProfileItem{
			{
				ID:             DefaultSourceProfileID,
				Name:           i18n.Text("默认输入源", "Default Sources"),
				IPMode:         SourceGroupIPMode(SourceGroupModeFromSnapshot(snapshot), sources),
				ColoFilter:     coloFilter,
				ColoFilterMode: coloFilterMode,
				Sources:        CloneSources(sources),
			},
		},
		SchemaVersion: schemaVersion,
	}
}

func dedupeSourceProfileIDs(store *contracts.SourceProfileStore) {
	seen := make(map[string]struct{}, len(store.Items))
	items := store.Items[:0]
	for _, item := range store.Items {
		id := strings.TrimSpace(item.ID)
		if id != "" {
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
		}
		items = append(items, item)
	}
	store.Items = items
}

func NormalizeSourceProfileStoreForSave(store contracts.SourceProfileStore, schemaVersion string, now string, newProfileID func(index int) string) contracts.SourceProfileStore {
	if store.SchemaVersion == "" {
		store.SchemaVersion = schemaVersion
	}
	if strings.TrimSpace(store.UpdatedAt) == "" {
		store.UpdatedAt = now
	}
	if store.Items == nil {
		store.Items = []contracts.SourceProfileItem{}
	}
	for index := range store.Items {
		if strings.TrimSpace(store.Items[index].ID) == "" {
			if newProfileID != nil {
				store.Items[index].ID = newProfileID(index)
			}
			if strings.TrimSpace(store.Items[index].ID) == "" {
				store.Items[index].ID = fmt.Sprintf("source-profile-%d", time.Now().UnixNano()+int64(index))
			}
		}
		if strings.TrimSpace(store.Items[index].Name) == "" {
			store.Items[index].Name = i18n.Textf("输入组 %d", "Group %d", index+1)
		}
		if store.Items[index].Sources == nil {
			store.Items[index].Sources = []contracts.Source{}
		}
		if store.Items[index].CreatedAt == "" {
			store.Items[index].CreatedAt = now
		}
		if store.Items[index].UpdatedAt == "" {
			store.Items[index].UpdatedAt = now
		}
		store.Items[index].Sources = CloneSources(store.Items[index].Sources)
	}
	dedupeSourceProfileIDs(&store)
	if strings.TrimSpace(store.ActiveProfileID) == "" && len(store.Items) > 0 {
		store.ActiveProfileID = store.Items[0].ID
	}
	if len(store.Items) > 0 {
		found := false
		for _, item := range store.Items {
			if item.ID == store.ActiveProfileID {
				found = true
				break
			}
		}
		if !found {
			store.ActiveProfileID = store.Items[0].ID
		}
	}
	NormalizeSourceProfileIPModes(&store)
	NormalizeSourceProfileColoFilters(&store)
	StripInactiveSourceContents(&store)
	return store
}

func ActiveSourceProfileSources(store contracts.SourceProfileStore) []contracts.Source {
	for _, item := range store.Items {
		if item.ID == store.ActiveProfileID {
			return SourcesWithGroupColoFilter(SourcesWithGroupIPMode(item.Sources, item.IPMode), item.ColoFilter, item.ColoFilterMode)
		}
	}
	if len(store.Items) == 0 {
		return []contracts.Source{}
	}
	return SourcesWithGroupColoFilter(SourcesWithGroupIPMode(store.Items[0].Sources, store.Items[0].IPMode), store.Items[0].ColoFilter, store.Items[0].ColoFilterMode)
}

func IsBlankSourceProfilePlaceholder(store contracts.SourceProfileStore, defaultProfileID string) bool {
	if store.ActiveProfileID != defaultProfileID || len(store.Items) != 1 {
		return false
	}
	item := store.Items[0]
	return item.ID == defaultProfileID && (item.Name == "默认输入源" || item.Name == "Default Sources") && len(item.Sources) == 0
}

func SourceProfileStoreFromAny(value any) contracts.SourceProfileStore {
	if value == nil {
		return contracts.SourceProfileStore{}
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return contracts.SourceProfileStore{}
	}
	var store contracts.SourceProfileStore
	if err := json.Unmarshal(raw, &store); err != nil {
		return contracts.SourceProfileStore{}
	}
	// Re-parse item sources via SourcesFromAny so legacy "type" aliases and missing "enabled" are preserved.
	var rawStore map[string]any
	if err := json.Unmarshal(raw, &rawStore); err == nil {
		if rawItems, ok := rawStore["items"].([]any); ok {
			for index := range store.Items {
				if index >= len(rawItems) {
					break
				}
				if rawItem, ok := rawItems[index].(map[string]any); ok {
					if rawSources, exists := rawItem["sources"]; exists {
						store.Items[index].Sources = SourcesFromAny(rawSources)
					}
				}
			}
		}
	}
	return store
}

func SourcesFromAny(value any) []contracts.Source {
	if value == nil {
		return []contracts.Source{}
	}
	if typed, ok := value.([]contracts.Source); ok {
		sources := CloneSources(typed)
		for index := range sources {
			sources[index].IPLimit = -1
		}
		return sources
	}
	if sources, ok := sourcesFromMaps(value); ok {
		return sources
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return []contracts.Source{}
	}
	var sources []contracts.Source
	if err := json.Unmarshal(raw, &sources); err != nil {
		return []contracts.Source{}
	}
	if sources == nil {
		return []contracts.Source{}
	}
	applyMissingSourceEnabled(raw, sources)
	// 输入源的 ip_limit 已从界面移除：任何来源（含旧配置）都按“不限量”处理，
	// 实际候选量由 probe.source_pool_limit（默认 65536）与聚合绝对上限收敛。
	for index := range sources {
		sources[index].IPLimit = -1
	}
	return sources
}

func sourcesFromMaps(value any) ([]contracts.Source, bool) {
	switch items := value.(type) {
	case []any:
		sources := make([]contracts.Source, len(items))
		for index, item := range items {
			if item == nil {
				sources[index].IPLimit = -1
				continue
			}
			entry, ok := item.(map[string]any)
			if !ok {
				return nil, false
			}
			parsed, ok := sourceFromMap(entry)
			if !ok {
				return nil, false
			}
			sources[index] = parsed
		}
		return sources, true
	case []map[string]any:
		sources := make([]contracts.Source, len(items))
		for index, entry := range items {
			if entry == nil {
				sources[index].IPLimit = -1
				continue
			}
			parsed, ok := sourceFromMap(entry)
			if !ok {
				return nil, false
			}
			sources[index] = parsed
		}
		return sources, true
	default:
		return nil, false
	}
}

func sourceFromMap(entry map[string]any) (contracts.Source, bool) {
	source := contracts.Source{Enabled: true, IPLimit: -1}
	var seen uint16
	for rawKey, val := range entry {
		var bit uint16
		switch strings.ToLower(rawKey) {
		case "colo_filter":
			bit = 1 << 0
			text, ok := optionalSourceString(val)
			if !ok {
				return contracts.Source{}, false
			}
			source.ColoFilter = text
		case "colo_filter_mode":
			bit = 1 << 1
			text, ok := optionalSourceString(val)
			if !ok {
				return contracts.Source{}, false
			}
			source.ColoFilterMode = text
		case "content":
			bit = 1 << 2
			text, ok := optionalSourceString(val)
			if !ok {
				return contracts.Source{}, false
			}
			source.Content = text
		case "enabled":
			bit = 1 << 3
			if val != nil {
				b, ok := val.(bool)
				if !ok {
					return contracts.Source{}, false
				}
				source.Enabled = b
			}
		case "id":
			bit = 1 << 4
			text, ok := optionalSourceString(val)
			if !ok {
				return contracts.Source{}, false
			}
			source.ID = text
		case "ip_limit":
			bit = 1 << 5
			if _, ok := optionalSourceInt(val); !ok {
				return contracts.Source{}, false
			}
		case "ip_mode":
			bit = 1 << 6
			text, ok := optionalSourceString(val)
			if !ok {
				return contracts.Source{}, false
			}
			source.IPMode = text
		case "kind":
			bit = 1 << 7
			text, ok := optionalSourceString(val)
			if !ok {
				return contracts.Source{}, false
			}
			source.Kind = text
		case "type":
			// Legacy alias for "kind"; keep explicit "kind" if both are present.
			if seen&(1<<7) == 0 && strings.TrimSpace(source.Kind) == "" {
				text, ok := optionalSourceString(val)
				if !ok {
					return contracts.Source{}, false
				}
				source.Kind = text
			}
		case "label":
			bit = 1 << 8
			text, ok := optionalSourceString(val)
			if !ok {
				return contracts.Source{}, false
			}
			source.Label = text
		case "last_fetched_at":
			bit = 1 << 9
			text, ok := optionalSourceString(val)
			if !ok {
				return contracts.Source{}, false
			}
			source.LastFetchedAt = text
		case "last_fetched_count":
			bit = 1 << 10
			count, ok := optionalSourceInt(val)
			if !ok {
				return contracts.Source{}, false
			}
			source.LastFetchedCount = count
		case "name":
			bit = 1 << 11
			text, ok := optionalSourceString(val)
			if !ok {
				return contracts.Source{}, false
			}
			source.Name = text
		case "path":
			bit = 1 << 12
			text, ok := optionalSourceString(val)
			if !ok {
				return contracts.Source{}, false
			}
			source.Path = text
		case "status_text":
			bit = 1 << 13
			text, ok := optionalSourceString(val)
			if !ok {
				return contracts.Source{}, false
			}
			source.StatusText = text
		case "url":
			bit = 1 << 14
			text, ok := optionalSourceString(val)
			if !ok {
				return contracts.Source{}, false
			}
			source.URL = text
		default:
			continue
		}
		if seen&bit != 0 {
			return contracts.Source{}, false
		}
		seen |= bit
	}
	return source, true
}

func optionalSourceString(val any) (string, bool) {
	if val == nil {
		return "", true
	}
	text, ok := val.(string)
	return text, ok
}

func optionalSourceInt(val any) (int, bool) {
	if val == nil {
		return 0, true
	}
	switch n := val.(type) {
	case int:
		return n, true
	case int64:
		if n < math.MinInt32 || n > math.MaxInt32 {
			return 0, false
		}
		return int(n), true
	case float64:
		if math.Trunc(n) != n || n < math.MinInt32 || n > math.MaxInt32 {
			return 0, false
		}
		return int(n), true
	default:
		return 0, false
	}
}

// applyMissingSourceEnabled 兼容没有写 enabled 字段的配置：缺省视为启用，
// 否则带 name/id/ip_limit 的来源会被静默当成“已停用”。
func applyMissingSourceEnabled(raw []byte, sources []contracts.Source) {
	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		return
	}
	for index := range sources {
		if index >= len(items) || items[index] == nil {
			continue
		}
		if enabled, present := items[index]["enabled"]; !present || enabled == nil {
			sources[index].Enabled = true
		}
	}
}

// ClearInactiveSourceFields enforces strict source kind exclusivity:
// inline keeps only content, file keeps only path, and url keeps only url.
func ClearInactiveSourceFields(sources []contracts.Source) bool {
	changed := false
	for index := range sources {
		rawKind := strings.ToLower(strings.TrimSpace(sources[index].Kind))
		if rawKind == "" {
			// Avoid silently wiping legacy sources whose kind was omitted and only path/content is set.
			switch {
			case sources[index].Path != "" && sources[index].Content == "" && sources[index].URL == "":
				sources[index].Kind = "file"
				changed = true
				continue
			case sources[index].Content != "" && sources[index].Path == "" && sources[index].URL == "":
				sources[index].Kind = "inline"
				changed = true
				continue
			}
		}
		switch SourceKind(sources[index]) {
		case "inline":
			if sources[index].Path != "" || sources[index].URL != "" {
				sources[index].Path = ""
				sources[index].URL = ""
				changed = true
			}
		case "file":
			if sources[index].Content != "" || sources[index].URL != "" {
				sources[index].Content = ""
				sources[index].URL = ""
				changed = true
			}
		default:
			if sources[index].Content != "" || sources[index].Path != "" {
				sources[index].Content = ""
				sources[index].Path = ""
				changed = true
			}
		}
	}
	return changed
}

func clearInactiveSourceContents(sources []contracts.Source) {
	ClearInactiveSourceFields(sources)
}

func StripInactiveSourceContents(store *contracts.SourceProfileStore) {
	if store == nil {
		return
	}
	for index := range store.Items {
		clearInactiveSourceContents(store.Items[index].Sources)
	}
}

func CloneSources(sources []contracts.Source) []contracts.Source {
	if sources == nil {
		return []contracts.Source{}
	}
	cloned := make([]contracts.Source, len(sources))
	copy(cloned, sources)
	return cloned
}

func CloneSourceProfileStore(store contracts.SourceProfileStore) contracts.SourceProfileStore {
	cloned := store
	cloned.Items = make([]contracts.SourceProfileItem, len(store.Items))
	for index, item := range store.Items {
		cloned.Items[index] = item
		cloned.Items[index].Sources = CloneSources(item.Sources)
	}
	return cloned
}
