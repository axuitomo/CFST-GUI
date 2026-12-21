package appcore

import "github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"

func (s *Service) invokeStorageMaintenance(command, payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("COMMAND_PAYLOAD_INVALID", nil, err.Error(), false, nil, nil)
	}
	switch command {
	case "storage.cleanup":
		policy := CleanupPolicy{
			TaskArchiveRetentionDays: intValue(firstNonNil(payload["task_archive_retention_days"], payload["taskArchiveRetentionDays"]), 30),
			DiagnosticRetentionDays:  intValue(firstNonNil(payload["diagnostic_retention_days"], payload["diagnosticRetentionDays"]), 7),
			BackupRetentionDays:      intValue(firstNonNil(payload["backup_retention_days"], payload["backupRetentionDays"]), 0),
			BackupMaxFiles:           intValue(firstNonNil(payload["backup_max_files"], payload["backupMaxFiles"]), 0),
			BackupMaxTotalMB:         intValue(firstNonNil(payload["backup_max_total_mb"], payload["backupMaxTotalMB"]), 0),
		}
		return NewCommandResult("STORAGE_CLEANUP_STARTED", s.runStorageCleanup(policy), i18n.Text("配置包数据整理已完成。", "Config package data cleanup completed."), true, nil, nil)
	case "storage.cleanup_status":
		return NewCommandResult("STORAGE_CLEANUP_STATUS_READY", s.storageCleanupStatus(), i18n.Text("存储清理状态已读取。", "Storage cleanup status loaded."), true, nil, nil)
	case "storage.force_clean_legacy":
		return NewCommandResult("STORAGE_LEGACY_CLEANED", s.forceCleanLegacy(), i18n.Text("旧版存储文件已清理。", "Legacy storage files cleaned."), true, nil, nil)
	default:
		return NewCommandResult("COMMAND_UNKNOWN", nil, i18n.Text("未知的存储维护命令", "unknown storage command"), false, nil, nil)
	}
}
