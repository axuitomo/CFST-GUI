package appcore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/dns"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/fileio"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/jsoncompat"
)

func (s *Service) invokeConfig(command, payloadJSON string) CommandResult {
	switch command {
	case "config.load":
		payload, err := decodeCommandObject(payloadJSON)
		if err != nil {
			return NewCommandResult("COMMAND_PAYLOAD_INVALID", nil, err.Error(), false, nil, nil)
		}
		if sysLocale := strings.TrimSpace(stringValue(firstNonNil(payload["system_locale"], payload["systemLocale"]), "")); sysLocale != "" {
			i18n.SetSystemLocaleOverride(sysLocale)
		}
		loaded, err := s.LoadConfig()
		if err != nil {
			var repositoryErr *ConfigRepositoryError
			if errors.As(err, &repositoryErr) && repositoryErr.Operation == "parse" {
				return NewCommandResult("CONFIG_PARSE_FAILED", nil, err.Error(), false, nil, nil)
			}
			return NewCommandResult("CONFIG_READ_FAILED", nil, err.Error(), false, nil, nil)
		}
		i18n.ApplySnapshotLanguage(loaded.Snapshot)
		warnings := make([]string, 0)
		if loaded.CompatInfo.IgnoredTrailingContent {
			warnings = append(warnings, i18n.Text("检测到配置文件尾部存在残留内容，已自动忽略。建议重新保存配置。", "Trailing content was found in the config file and ignored. Please re-save your configuration."))
		}
		warnings = append(warnings, s.configSnapshotWarnings(loaded.Snapshot)...)
		profiles := s.loadSourceProfilesWithConfig(loaded.Snapshot)
		if !profiles.OK {
			warnings = append(warnings, profiles.Message)
		} else if !loaded.Existed && len(sources.SourcesFromAny(loaded.Snapshot["sources"])) == 0 {
			if store, ok := profiles.Data.(contracts.SourceProfileStore); ok {
				if activeSources := sources.ActiveSourceProfileSources(store); len(activeSources) > 0 {
					sources.SetSnapshotSourceGroup(loaded.Snapshot, activeSources, sources.ActiveSourceProfileIPMode(store))
				}
			}
		}
		data := map[string]any{
			"configPath":      loaded.Path,
			"config_snapshot": loaded.Snapshot,
			"draft_status":    s.draftStatusWithConfig(loaded, true).Payload(),
			"source_profiles": profiles.Data,
			"storage":         s.archiveStorageStateNoProbe(),
		}
		code, message := "CONFIG_READ_OK", i18n.Text("配置已加载。", "Configuration loaded.")
		if !loaded.Existed {
			code, message = "CONFIG_READY", i18n.Text("配置文件尚未创建，已加载默认配置。", "Config file not found; default configuration loaded.")
		}
		return NewCommandResult(code, data, message, true, nil, warnings)
	case "config.save":
		payload, err := decodeCommandObject(payloadJSON)
		if err != nil {
			return NewCommandResult("CONFIG_INVALID", nil, err.Error(), false, nil, nil)
		}
		if sysLocale := strings.TrimSpace(stringValue(firstNonNil(payload["system_locale"], payload["systemLocale"]), "")); sysLocale != "" {
			i18n.SetSystemLocaleOverride(sysLocale)
		}
		snapshot := mapValue(firstNonNil(payload["config_snapshot"], payload["configSnapshot"]))
		if len(snapshot) == 0 {
			return NewCommandResult("CONFIG_INVALID", nil, i18n.Text("缺少 config_snapshot。", "Missing config_snapshot."), false, nil, nil)
		}
		if field := maskedConfigSecretField(snapshot); field != "" {
			return maskedConfigSecretResult(field)
		}
		snapshot, err = s.SaveConfig(snapshot)
		if err != nil {
			return NewCommandResult("CONFIG_WRITE_FAILED", nil, err.Error(), false, nil, nil)
		}
		i18n.ApplySnapshotLanguage(snapshot)
		if err := s.DiscardDraft(); err != nil {
			return NewCommandResult("CONFIG_WRITE_FAILED", nil, i18n.Textf("配置已保存，但清理草稿失败：%v", "Configuration saved, but failed to discard draft: %v", err), false, nil, nil)
		}
		profiles := s.readSourceProfilesWithConfig(snapshot)
		warnings := s.configSnapshotWarnings(snapshot)
		if !profiles.OK {
			warnings = append(warnings, profiles.Message)
		}
		data := map[string]any{
			"configPath":      s.StorageLayout().ConfigPath(),
			"config_snapshot": snapshot,
			"draft_status":    s.DraftStatus().Payload(),
			"source_profiles": profiles.Data,
			"storage":         s.archiveStorageState(),
		}
		warnings = s.finishConfigSaved(snapshot, data, warnings)
		return NewCommandResult("CONFIG_SAVE_OK", data, i18n.Text("配置已保存。", "Configuration saved."), true, nil, warnings)
	default:
		return NewCommandResult("COMMAND_UNKNOWN", nil, fmt.Sprintf("unknown command: %s", strings.TrimSpace(command)), false, nil, nil)
	}
}

func (s *Service) finishConfigSaved(snapshot, data map[string]any, warnings []string) []string {
	schedulerStatus, schedulerErr := s.RefreshSchedulerStatus(snapshot)
	if schedulerErr != nil {
		warnings = append(warnings, i18n.Textf("刷新定时任务状态失败：%v", "Failed to refresh scheduler status: %v", schedulerErr))
	} else {
		data["scheduler_status"] = schedulerStatus
	}
	s.mu.RLock()
	savedHook := s.options.ConfigSavedHook
	s.mu.RUnlock()
	if savedHook != nil {
		savedHook(cloneServiceMap(snapshot))
	}
	return warnings
}

func (s *Service) configSnapshotWarnings(snapshot map[string]any) []string {
	s.mu.RLock()
	options := s.options.ProbeConfigOptions
	s.mu.RUnlock()
	options.Now = s.now()
	_, warnings := probecore.ConfigSnapshotToProbeConfig(snapshot, options)
	warnings = append(warnings, sources.SourceGroupWarnings(snapshot, sources.SourcesFromAny(snapshot["sources"]))...)
	return warnings
}

type ConfigLoadResult struct {
	CompatInfo jsoncompat.JSONCompatInfo
	Existed    bool
	Path       string
	SavedAt    time.Time
	Snapshot   map[string]any
}

type ConfigRepositoryError struct {
	Operation string
	Err       error
}

func (err *ConfigRepositoryError) Error() string { return err.Err.Error() }
func (err *ConfigRepositoryError) Unwrap() error { return err.Err }

func (s *Service) LoadConfig() (ConfigLoadResult, error) {
	s.mu.RLock()
	layout := s.options.Storage
	policy := s.options.ConfigPolicy
	s.mu.RUnlock()
	return loadServiceConfig(layout.ConfigPath(), policy)
}

// SaveConfig 串行化所有配置写入。调用方常在“读取当前配置 → 修改字段 → 写回”之间
// 持有自己的语义，若允许并发写入，SourceStatus 之类的局部更新会被整体覆盖。
func (s *Service) SaveConfig(snapshot map[string]any) (map[string]any, error) {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	return s.saveConfigLocked(snapshot)
}

// saveConfigLocked 要求调用方已持有 configMu。
func (s *Service) saveConfigLocked(snapshot map[string]any) (map[string]any, error) {
	s.mu.RLock()
	clock := s.options.Clock
	s.mu.RUnlock()
	return s.saveConfigPreservingSavedAtLocked(snapshot, clock())
}

// saveConfigPreservingSavedAtLocked 要求调用方已持有 configMu；
// 运行态回写（如输入源抓源状态、GitHub 最近导出时间）传入原 saved_at，避免覆盖未保存草稿的新旧判定。
func (s *Service) saveConfigPreservingSavedAtLocked(snapshot map[string]any, savedAt time.Time) (map[string]any, error) {
	s.mu.RLock()
	layout := s.options.Storage
	policy := s.options.ConfigPolicy
	clock := s.options.Clock
	s.mu.RUnlock()
	if savedAt.IsZero() {
		savedAt = clock()
	}
	snapshot = sanitizeServiceConfig(snapshot, policy)
	if err := writeConfigSnapshotV2At(layout.ConfigPath(), snapshot, func(value map[string]any) map[string]any {
		return sanitizeServiceConfig(value, policy)
	}, savedAt); err != nil {
		return nil, err
	}
	return snapshot, nil
}

func maskedConfigSecretResult(field string) CommandResult {
	return NewCommandResult("CONFIG_INVALID", nil, i18n.Textf("检测到脱敏凭据占位符（%s），请重新输入完整凭据后再保存。", "Masked secret placeholder detected (%s). Please re-enter the full credential before saving.", field), false, nil, nil)
}

func maskedConfigSecretField(snapshot map[string]any) string {
	for _, provider := range configItemMaps(firstNonNil(snapshot["dns_providers"], snapshot["dnsProviders"])) {
		for _, key := range []string{"api_token", "apiToken", "api_key", "apiKey", "api_secret", "apiSecret"} {
			if value := strings.TrimSpace(stringValue(provider[key], "")); value != "" && dns.IsMaskedSecret(value) {
				return "dns_providers." + key
			}
		}
	}
	checks := []struct {
		section string
		keys    []string
		label   string
	}{
		{"cloudflare", []string{"api_token", "apiToken"}, "cloudflare.api_token"},
		{"github", []string{"token"}, "github.token"},
	}
	for _, check := range checks {
		section := mapValue(snapshot[check.section])
		for _, key := range check.keys {
			if value := strings.TrimSpace(stringValue(section[key], "")); value != "" && dns.IsMaskedSecret(value) {
				return check.label
			}
		}
	}
	if value := strings.TrimSpace(stringValue(mapValue(mapValue(snapshot["backup"])["webdav"])["password"], "")); value != "" && dns.IsMaskedSecret(value) {
		return "backup.webdav.password"
	}
	if value := strings.TrimSpace(stringValue(mapValue(mapValue(snapshot["export"])["github"])["token"], "")); value != "" && dns.IsMaskedSecret(value) {
		return "export.github.token"
	}
	notifications := mapValue(firstNonNil(snapshot["notifications"], snapshot["notification"]))
	for _, item := range []struct {
		section map[string]any
		label   string
	}{
		{mapValue(notifications["telegram"]), "notifications.telegram.bot_token"},
		{mapValue(notifications["tg"]), "notifications.tg.bot_token"},
		{mapValue(snapshot["telegram"]), "telegram.bot_token"},
		{mapValue(snapshot["tg"]), "tg.bot_token"},
	} {
		if value := strings.TrimSpace(stringValue(firstNonNil(item.section["bot_token"], item.section["botToken"], item.section["token"]), "")); value != "" && dns.IsMaskedSecret(value) {
			return item.label
		}
	}
	webhook := mapValue(notifications["webhook"])
	for _, key := range []string{"dingtalk_secret", "dingtalkSecret", "wecom_secret", "wecomSecret"} {
		if value := strings.TrimSpace(stringValue(webhook[key], "")); value != "" && dns.IsMaskedSecret(value) {
			return "notifications.webhook." + key
		}
	}
	email := mapValue(notifications["email"])
	if value := strings.TrimSpace(stringValue(email["password"], "")); value != "" && dns.IsMaskedSecret(value) {
		return "notifications.email.password"
	}
	return ""
}

func (s *Service) LoadDraft() (ConfigLoadResult, error) {
	s.mu.RLock()
	layout := s.options.Storage
	policy := s.options.ConfigPolicy
	s.mu.RUnlock()
	return loadServiceConfig(layout.DraftPath(), policy)
}

func (s *Service) SaveDraft(snapshot map[string]any) (map[string]any, error) {
	s.mu.RLock()
	layout := s.options.Storage
	policy := s.options.ConfigPolicy
	clock := s.options.Clock
	s.mu.RUnlock()
	snapshot = sanitizeServiceConfig(snapshot, policy)
	if err := writeConfigSnapshotV2At(layout.DraftPath(), snapshot, func(value map[string]any) map[string]any {
		return sanitizeServiceConfig(value, policy)
	}, clock()); err != nil {
		return nil, err
	}
	return snapshot, nil
}

func (s *Service) DiscardDraft() error {
	path := s.StorageLayout().DraftPath()
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func loadServiceConfig(path string, policy ConfigPolicy) (ConfigLoadResult, error) {
	result := ConfigLoadResult{Path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			result.Snapshot = sanitizeServiceConfig(nil, policy)
			return result, nil
		}
		return result, &ConfigRepositoryError{Operation: "read", Err: err}
	}
	result.Existed = true
	var saved map[string]any
	compatInfo, err := jsoncompat.UnmarshalJSONCompat(raw, &saved)
	if err != nil {
		return result, &ConfigRepositoryError{Operation: "parse", Err: err}
	}
	result.CompatInfo = compatInfo
	if savedAt := stringValue(saved["saved_at"], ""); savedAt != "" {
		result.SavedAt, _ = time.Parse(time.RFC3339, savedAt)
	}
	if snapshot := mapValue(saved["config_snapshot"]); len(snapshot) > 0 {
		result.Snapshot = sanitizeServiceConfig(snapshot, policy)
	} else {
		result.Snapshot = sanitizeServiceConfig(saved, policy)
	}
	return result, nil
}

func sanitizeServiceConfig(snapshot map[string]any, policy ConfigPolicy) map[string]any {
	if len(snapshot) == 0 && policy.DefaultSnapshot != nil {
		snapshot = policy.DefaultSnapshot()
	}
	if snapshot == nil {
		snapshot = map[string]any{}
	}
	if policy.SanitizeSnapshot != nil {
		return policy.SanitizeSnapshot(snapshot)
	}
	return snapshot
}

func LoadConfigSnapshotFromDisk(path string, defaultSnapshot func() map[string]any, sanitize func(map[string]any) map[string]any) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return sanitize(defaultSnapshot()), nil
		}
		return nil, err
	}
	var saved map[string]any
	if _, err := jsoncompat.UnmarshalJSONCompat(raw, &saved); err != nil {
		return nil, err
	}
	if snapshot := mapValue(saved["config_snapshot"]); len(snapshot) > 0 {
		return sanitize(snapshot), nil
	}
	return sanitize(saved), nil
}

func WriteConfigSnapshot(path string, snapshot map[string]any, schemaVersion string, sanitize func(map[string]any) map[string]any) error {
	return writeConfigSnapshotAt(path, snapshot, schemaVersion, sanitize, time.Now())
}

func writeConfigSnapshotAt(path string, snapshot map[string]any, schemaVersion string, sanitize func(map[string]any) map[string]any, now time.Time) error {
	snapshot = sanitize(snapshot)
	body := map[string]any{
		"config_snapshot": snapshot,
		"saved_at":        now.Format(time.RFC3339),
		"schema_version":  schemaVersion,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return fileio.WriteFileAtomic(path, raw, 0o600)
}

func WriteConfigSnapshotV2(path string, snapshot map[string]any, sanitize func(map[string]any) map[string]any) error {
	return writeConfigSnapshotV2At(path, snapshot, sanitize, time.Now())
}

func writeConfigSnapshotV2At(path string, snapshot map[string]any, sanitize func(map[string]any) map[string]any, now time.Time) error {
	if err := backupLegacyConfigOnce(path); err != nil {
		return err
	}
	return writeConfigSnapshotAt(path, snapshot, contracts.ConfigSchemaVersion, sanitize, now)
}

func backupLegacyConfigOnce(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var envelope struct {
		SchemaVersion string `json:"schema_version"`
	}
	if _, err := jsoncompat.UnmarshalJSONCompat(raw, &envelope); err == nil && envelope.SchemaVersion == contracts.ConfigSchemaVersion {
		return nil
	}
	backupPath := path + ".v1.bak"
	if _, err := os.Stat(backupPath); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return fileio.WriteFileAtomic(backupPath, raw, 0o600)
}
