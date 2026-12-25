package appcore

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/export"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/archivecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/fileio"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func (s *Service) invokeArchiveExport(payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("CONFIG_ARCHIVE_EXPORT_INVALID", nil, err.Error(), false, nil, nil)
	}
	snapshot, err := s.archiveSnapshot(payload)
	if err != nil {
		return NewCommandResult("CONFIG_ARCHIVE_READ_FAILED", nil, err.Error(), false, nil, nil)
	}
	raw, _, err := s.buildConfigArchive(snapshot)
	if err != nil {
		return NewCommandResult("CONFIG_ARCHIVE_BUILD_FAILED", nil, err.Error(), false, nil, nil)
	}
	targetURI := strings.TrimSpace(stringValue(firstNonNil(payload["target_uri"], payload["targetUri"], payload["uri"]), ""))
	targetPath := strings.TrimSpace(stringValue(firstNonNil(payload["target_path"], payload["targetPath"], payload["path"]), ""))
	fileName := archiveExportFileName(payload, targetURI)
	data := map[string]any{"file_name": fileName}
	if targetPath != "" {
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			return NewCommandResult("CONFIG_ARCHIVE_WRITE_FAILED", nil, err.Error(), false, nil, nil)
		}
		if err := os.WriteFile(targetPath, raw, 0o600); err != nil {
			return NewCommandResult("CONFIG_ARCHIVE_WRITE_FAILED", nil, err.Error(), false, nil, nil)
		}
		data["file_name"] = filepath.Base(targetPath)
		data["path"] = targetPath
		return NewCommandResult("CONFIG_ARCHIVE_EXPORT_OK", data, i18n.Text("配置压缩包已导出。", "Configuration archive exported."), true, nil, archivecore.SensitiveArchiveWarnings())
	}
	data["content_base64"] = base64.StdEncoding.EncodeToString(raw)
	if targetURI != "" {
		data["target_uri"] = targetURI
	}
	return NewCommandResult("CONFIG_ARCHIVE_EXPORT_OK", data, i18n.Text("配置压缩包已准备发布。", "Configuration archive ready for export."), true, nil, archivecore.SensitiveArchiveWarnings())
}

func (s *Service) invokeArchiveImport(payloadJSON, successMessage string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("CONFIG_ARCHIVE_IMPORT_INVALID", nil, err.Error(), false, nil, nil)
	}
	return s.importConfigArchive(payload, successMessage)
}

func (s *Service) importConfigArchive(payload map[string]any, successMessage string) CommandResult {
	raw, sourceName, err := archivecore.ArchivePayloadBytes(payload)
	if err != nil {
		return NewCommandResult("CONFIG_ARCHIVE_IMPORT_READ_FAILED", nil, err.Error(), false, nil, nil)
	}
	return s.importConfigArchiveBytes(raw, sourceName, payload, successMessage)
}

func (s *Service) importConfigArchiveBytes(raw []byte, sourceName string, payload map[string]any, successMessage string) CommandResult {
	body, err := archivecore.ParseConfigArchive(raw)
	if err != nil {
		return NewCommandResult("CONFIG_ARCHIVE_IMPORT_PARSE_FAILED", nil, err.Error(), false, nil, nil)
	}
	current := mapValue(firstNonNil(payload["current_config_snapshot"], payload["currentConfigSnapshot"], payload["backup_config_snapshot"], payload["backupConfigSnapshot"]))
	if len(current) == 0 {
		loaded, loadErr := s.LoadConfig()
		if loadErr != nil {
			return NewCommandResult("CONFIG_ARCHIVE_IMPORT_READ_FAILED", nil, loadErr.Error(), false, nil, nil)
		}
		current = loaded.Snapshot
	} else {
		current = s.sanitizeConfig(current)
	}
	snapshot := mapValue(firstNonNil(body["config_snapshot"], body["configSnapshot"]))
	if len(snapshot) == 0 {
		snapshot = body
	}
	snapshot = export.PreserveLocalExportTarget(s.sanitizeConfig(snapshot), current)
	profiles := export.SourceProfilesForArchiveImport(
		body,
		snapshot,
		sources.DefaultSourceProfilesSchemaVersion,
		func() map[string]any { return s.sanitizeConfig(nil) },
		s.now().Format(timeRFC3339),
	)
	s.mu.RLock()
	validateImport := s.options.ValidateArchiveImport
	s.mu.RUnlock()
	if validateImport != nil {
		if err := validateImport(snapshot, profiles); err != nil {
			return NewCommandResult("WEBUI_PATH_FORBIDDEN", nil, err.Error(), false, nil, nil)
		}
	}
	backupPath := ""
	if len(current) > 0 {
		backupPath, err = s.writeLocalArchiveBackup(current, "pre-import")
		if err != nil {
			return NewCommandResult("CONFIG_ARCHIVE_IMPORT_BACKUP_FAILED", nil, err.Error(), false, nil, nil)
		}
	}
	if restoredAt := strings.TrimSpace(stringValue(payload["restored_at"], "")); restoredAt != "" {
		snapshot = archivecore.SetWebDAVTimestamp(snapshot, "last_restore_at", restoredAt)
	}
	layout := s.StorageLayout()
	rollbackStates, err := fileio.CaptureFileStates(layout.ConfigPath(), layout.SourceProfilesPath())
	if err != nil {
		return NewCommandResult("CONFIG_ARCHIVE_IMPORT_WRITE_FAILED", nil, i18n.Text("准备导入回滚状态失败：", "Failed to prepare import rollback state: ")+err.Error(), false, nil, nil)
	}
	if err := s.writeArchiveConfig(snapshot); err != nil {
		return archiveImportRollbackFailure("CONFIG_ARCHIVE_IMPORT_WRITE_FAILED", err, rollbackStates)
	}
	if err := s.writeArchiveSourceProfiles(profiles); err != nil {
		return archiveImportRollbackFailure("CONFIG_ARCHIVE_IMPORT_SOURCE_PROFILE_SAVE_FAILED", err, rollbackStates)
	}
	warnings := archivecore.SensitiveArchiveWarnings()
	if err := s.DiscardDraft(); err != nil {
		warnings = append(warnings, i18n.Textf("配置已导入，但清理草稿失败：%v", "Configuration imported, but failed to discard draft: %v", err))
	}
	data := map[string]any{
		"backup_path":     backupPath,
		"configPath":      layout.ConfigPath(),
		"config_snapshot": snapshot,
		"file_name":       sourceName,
		"source_profiles": profiles,
		"storage":         s.archiveStorageState(),
	}
	warnings = s.finishConfigSaved(snapshot, data, warnings)
	return NewCommandResult("CONFIG_ARCHIVE_IMPORT_OK", data, successMessage, true, nil, warnings)
}

func (s *Service) invokeWebDAVTest(payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("WEBDAV_INVALID", nil, err.Error(), false, nil, nil)
	}
	cfg, targetURL, result := s.webDAVRequestConfig(payload)
	if !result.OK {
		return result
	}
	status, body, err := archivecore.WebDAVRequest(context.Background(), cfg, http.MethodHead, targetURL, nil, s.archiveUserAgent())
	if err != nil {
		return NewCommandResult("WEBDAV_TEST_FAILED", nil, err.Error(), false, nil, nil)
	}
	if (status < 200 || status >= 400) && status != http.StatusNotFound {
		return NewCommandResult("WEBDAV_TEST_FAILED", map[string]any{"status": status, "target_url": targetURL}, archivecore.WebDAVHTTPErrorMessage(i18n.Text("WebDAV 测试失败", "WebDAV test failed"), status, body), false, nil, nil)
	}
	message := i18n.Text("WebDAV 连接可用。", "WebDAV connection is available.")
	if status == http.StatusNotFound {
		message = i18n.Text("WebDAV 连接可用，远端配置包尚不存在。", "WebDAV connection is available; remote archive does not exist yet.")
	}
	return NewCommandResult("WEBDAV_TEST_OK", map[string]any{"remote_path": cfg.RemotePath, "status": status, "target_url": targetURL}, message, true, nil, nil)
}

func (s *Service) invokeWebDAVBackup(payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("WEBDAV_INVALID", nil, err.Error(), false, nil, nil)
	}
	cfg, targetURL, result := s.webDAVRequestConfig(payload)
	if !result.OK {
		return result
	}
	snapshot, err := s.archiveSnapshot(payload)
	if err != nil {
		return NewCommandResult("WEBDAV_BACKUP_READ_FAILED", nil, err.Error(), false, nil, nil)
	}
	if field := maskedConfigSecretField(snapshot); field != "" {
		return maskedConfigSecretResult(field)
	}
	snapshot = archivecore.SetWebDAVTimestamp(snapshot, "last_backup_at", s.now().Format(timeRFC3339))
	raw, _, err := s.buildConfigArchive(snapshot)
	if err != nil {
		return NewCommandResult("WEBDAV_BACKUP_BUILD_FAILED", nil, err.Error(), false, nil, nil)
	}
	status, body, err := archivecore.WebDAVRequest(context.Background(), cfg, http.MethodPut, targetURL, raw, s.archiveUserAgent())
	if err != nil {
		return NewCommandResult("WEBDAV_BACKUP_FAILED", nil, err.Error(), false, nil, nil)
	}
	if status < 200 || status >= 300 {
		return NewCommandResult("WEBDAV_BACKUP_FAILED", map[string]any{"status": status, "target_url": targetURL}, archivecore.WebDAVHTTPErrorMessage(i18n.Text("WebDAV 备份失败", "WebDAV backup failed"), status, body), false, nil, nil)
	}
	snapshot, err = s.SaveConfig(snapshot)
	if err != nil {
		return NewCommandResult("WEBDAV_BACKUP_STATE_SAVE_FAILED", nil, err.Error(), false, nil, archivecore.SensitiveArchiveWarnings())
	}
	warnings := archivecore.SensitiveArchiveWarnings()
	if err := s.DiscardDraft(); err != nil {
		warnings = append(warnings, i18n.Textf("配置已备份，但清理草稿失败：%v", "Configuration backed up, but failed to discard draft: %v", err))
	}
	data := map[string]any{"config_snapshot": snapshot, "remote_path": cfg.RemotePath, "status": status, "target_url": targetURL}
	warnings = s.finishConfigSaved(snapshot, data, warnings)
	return NewCommandResult("WEBDAV_BACKUP_OK", data, i18n.Text("配置压缩包已备份到 WebDAV。", "Configuration archive backed up to WebDAV."), true, nil, warnings)
}

func (s *Service) invokeWebDAVRestore(payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("WEBDAV_INVALID", nil, err.Error(), false, nil, nil)
	}
	cfg, targetURL, result := s.webDAVRequestConfig(payload)
	if !result.OK {
		return result
	}
	status, body, err := archivecore.WebDAVRequest(context.Background(), cfg, http.MethodGet, targetURL, nil, s.archiveUserAgent())
	if err != nil {
		return NewCommandResult("WEBDAV_RESTORE_FAILED", nil, err.Error(), false, nil, nil)
	}
	if status < 200 || status >= 300 {
		return NewCommandResult("WEBDAV_RESTORE_FAILED", map[string]any{"status": status, "target_url": targetURL}, archivecore.WebDAVHTTPErrorMessage(i18n.Text("WebDAV 还原失败", "WebDAV restore failed"), status, body), false, nil, nil)
	}
	payload["restored_at"] = s.now().Format(timeRFC3339)
	result = s.importConfigArchiveBytes(body, export.DefaultConfigArchiveName, payload, i18n.Text("已从 WebDAV 还原配置压缩包。", "Configuration archive restored from WebDAV."))
	if result.OK {
		data := mapValue(result.Data)
		data["remote_path"] = cfg.RemotePath
		data["target_url"] = targetURL
		result.Data = data
	}
	return result
}

func (s *Service) archiveSnapshot(payload map[string]any) (map[string]any, error) {
	snapshot := mapValue(firstNonNil(payload["config_snapshot"], payload["configSnapshot"]))
	if len(snapshot) > 0 {
		return s.sanitizeConfig(snapshot), nil
	}
	loaded, err := s.LoadConfig()
	return loaded.Snapshot, err
}

func (s *Service) buildConfigArchive(snapshot map[string]any) ([]byte, map[string]any, error) {
	snapshot = s.sanitizeConfig(snapshot)
	store, err := sources.LoadSourceProfileStore(s.StorageLayout().SourceProfilesPath(), sources.DefaultSourceProfilesSchemaVersion)
	if err != nil {
		return nil, nil, err
	}
	if len(store.Items) == 0 {
		store = sources.BlankSourceProfileStore(s.now().Format(timeRFC3339), sources.DefaultSourceProfilesSchemaVersion)
	} else if strings.TrimSpace(store.ActiveProfileID) == "" {
		store.ActiveProfileID = store.Items[0].ID
	}
	return export.BuildConfigArchive(snapshot, store, s.archiveStorageState(), s.archiveAppVersion(), contracts.ConfigSchemaVersion, s.now().Format(timeRFC3339))
}

func (s *Service) writeLocalArchiveBackup(snapshot map[string]any, reason string) (string, error) {
	raw, _, err := s.buildConfigArchive(snapshot)
	if err != nil {
		return "", err
	}
	backupsDir := s.StorageLayout().BackupsRoot()
	if err := os.MkdirAll(backupsDir, 0o755); err != nil {
		return "", err
	}
	now := s.now()
	stem := fmt.Sprintf("cfst-gui-%s-%s", probecore.SanitizeTemplateFileName(reason), now.Format("20060102-150405.000"))
	targetPath, err := writeUniqueBackupZip(backupsDir, stem, raw)
	if err != nil {
		return "", err
	}
	_, _, _ = s.cleanupBackupFiles(now, targetPath)
	return targetPath, nil
}

func writeUniqueBackupZip(dir, stem string, raw []byte) (string, error) {
	for attempt := 0; attempt < 1000; attempt++ {
		name := stem + ".zip"
		if attempt > 0 {
			name = fmt.Sprintf("%s-%d.zip", stem, attempt)
		}
		targetPath := filepath.Join(dir, name)
		file, err := os.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			if os.IsExist(err) {
				continue
			}
			return "", err
		}
		_, writeErr := file.Write(raw)
		closeErr := file.Close()
		if writeErr != nil {
			_ = os.Remove(targetPath)
			return "", writeErr
		}
		if closeErr != nil {
			_ = os.Remove(targetPath)
			return "", closeErr
		}
		return targetPath, nil
	}
	return "", fmt.Errorf("failed to allocate unique backup filename for %s", stem)
}

func (s *Service) webDAVRequestConfig(payload map[string]any) (archivecore.WebDAVConfig, string, CommandResult) {
	raw := mapValue(firstNonNil(payload["webdav"], payload["webDAV"]))
	if len(raw) == 0 {
		snapshot, err := s.archiveSnapshot(payload)
		if err != nil {
			return archivecore.WebDAVConfig{}, "", NewCommandResult("WEBDAV_INVALID", nil, err.Error(), false, nil, nil)
		}
		raw = mapValue(mapValue(snapshot["backup"])["webdav"])
	}
	cfg, err := archivecore.ParseWebDAVConfig(raw)
	if err != nil {
		return cfg, "", NewCommandResult("WEBDAV_INVALID", nil, err.Error(), false, nil, nil)
	}
	targetURL, err := archivecore.WebDAVTargetURL(cfg)
	if err != nil {
		return cfg, "", NewCommandResult("WEBDAV_INVALID", nil, err.Error(), false, nil, nil)
	}
	return cfg, targetURL, CommandResult{OK: true}
}

func (s *Service) sanitizeConfig(snapshot map[string]any) map[string]any {
	s.mu.RLock()
	policy := s.options.ConfigPolicy
	s.mu.RUnlock()
	return sanitizeServiceConfig(snapshot, policy)
}

func (s *Service) writeArchiveConfig(snapshot map[string]any) error {
	s.mu.RLock()
	hook := s.options.ArchiveWriteConfig
	s.mu.RUnlock()
	if hook != nil {
		return hook(snapshot)
	}
	_, err := s.SaveConfig(snapshot)
	return err
}

func (s *Service) writeArchiveSourceProfiles(store contracts.SourceProfileStore) error {
	s.mu.RLock()
	hook := s.options.ArchiveSaveSourceProfiles
	s.mu.RUnlock()
	if hook != nil {
		return hook(store)
	}
	return s.saveSourceProfiles(store)
}

func (s *Service) archiveStorageState() any {
	s.mu.RLock()
	provider := s.options.ArchiveStorageState
	s.mu.RUnlock()
	if provider != nil {
		return provider()
	}
	layout := s.StorageLayout()
	return map[string]any{"current_dir": layout.Root, "runtime_dir": layout.Root}
}

func (s *Service) archiveStorageStateNoProbe() any {
	s.mu.RLock()
	provider := s.options.ArchiveStorageStateNoProbe
	s.mu.RUnlock()
	if provider != nil {
		return provider()
	}
	return s.archiveStorageState()
}

func (s *Service) archiveAppVersion() string {
	s.mu.RLock()
	version := strings.TrimSpace(s.options.AppVersion)
	s.mu.RUnlock()
	if version == "" {
		return "unknown"
	}
	return version
}

func (s *Service) archiveUserAgent() string {
	return "CFST-GUI/" + s.archiveAppVersion()
}

func archiveExportFileName(payload map[string]any, targetURI string) string {
	if strings.HasPrefix(targetURI, "browser-download:") {
		if name := strings.TrimSpace(strings.TrimPrefix(targetURI, "browser-download:")); name != "" {
			return filepath.Base(name)
		}
	}
	name := strings.TrimSpace(stringValue(firstNonNil(payload["file_name"], payload["fileName"], payload["default_file_name"], payload["defaultFileName"]), export.DefaultConfigArchiveName))
	if name == "" {
		name = export.DefaultConfigArchiveName
	}
	return filepath.Base(name)
}

func archiveImportRollbackFailure(code string, err error, states []fileio.FileState) CommandResult {
	if rollbackErr := fileio.RestoreFileStates(states); rollbackErr != nil {
		return NewCommandResult(code, nil, i18n.Textf("%s；回滚失败：%s", "%s; rollback failed: %s", err.Error(), rollbackErr.Error()), false, nil, nil)
	}
	return NewCommandResult(code, nil, err.Error(), false, nil, nil)
}

const timeRFC3339 = "2006-01-02T15:04:05Z07:00"
