package appcore

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/export"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/github/githubcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/fileio"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

var GitHubAPIBaseURL = githubcore.APIBaseURL

func (s *Service) invokeGitHubTest(payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("GITHUB_EXPORT_PAYLOAD_INVALID", nil, err.Error(), false, nil, nil)
	}
	cfg, warnings, err := export.GitHubExportConfigFromPayload(payload, s.githubDefaults())
	if err != nil {
		return NewCommandResult("GITHUB_EXPORT_CONFIG_INVALID", nil, err.Error(), false, nil, warnings)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := s.newGitHubClient(cfg.Token, cfg.APIBaseURL).CheckExportAccess(ctx, cfg); err != nil {
		return NewCommandResult("GITHUB_EXPORT_TEST_FAILED", nil, err.Error(), false, nil, warnings)
	}
	return NewCommandResult("GITHUB_EXPORT_TEST_OK", map[string]any{
		"branch": cfg.Branch, "owner": cfg.Owner, "repo": cfg.Repo,
	}, i18n.Text("已验证 GitHub 仓库、分支及 Contents 权限。", "GitHub repository, branch, and Contents access verified."), true, nil, warnings)
}

func (s *Service) invokeResultsCSVExport(payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("RESULTS_CSV_EXPORT_PAYLOAD_INVALID", nil, err.Error(), false, nil, nil)
	}
	taskID := strings.TrimSpace(stringValue(firstNonNil(payload["task_id"], payload["taskId"]), ""))
	body, rowCount, err := s.githubExportBodyFromPayload(payload, githubcore.Config{
		Format:        "csv",
		CSVEncoding:   export.GitHubCSVEncodingFromPayload(payload),
		CSVPortPolicy: export.GitHubCSVPortPolicyFromPayload(payload),
	})
	if err != nil {
		return NewCommandResult("RESULTS_CSV_EXPORT_INPUT_INVALID", nil, err.Error(), false, stringPtr(taskID), nil)
	}
	config := mapValue(firstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	exportCfg := mapValue(config["export"])
	targetURI := strings.TrimSpace(stringValue(firstNonNil(payload["target_uri"], payload["targetUri"], payload["uri"], exportCfg["target_uri"], exportCfg["targetUri"]), ""))
	targetPath := strings.TrimSpace(stringValue(firstNonNil(payload["target_path"], payload["targetPath"], payload["path"]), ""))
	targetValue := targetPath
	if targetValue == "" {
		targetValue = targetURI
	}
	fileName := export.GitHubExportCSVTargetFileName(payload, targetValue, "result.csv")
	if targetURI == "" && targetPath == "" {
		targetDir := strings.TrimSpace(stringValue(firstNonNil(payload["target_dir"], payload["targetDir"], exportCfg["target_dir"], exportCfg["targetDir"]), ""))
		if targetDir == "" {
			targetDir = s.StorageLayout().ExportsRoot()
		}
		targetPath = filepath.Join(targetDir, filepath.Base(fileName))
	}
	message := i18n.Textf("已导出 %d 条测速结果到 CSV。", "Exported %d probe results to CSV.", rowCount)
	if targetURI != "" {
		return NewCommandResult("RESULTS_CSV_EXPORT_OK", map[string]any{
			"content_base64": base64.StdEncoding.EncodeToString(body), "file_name": fileName,
			"target_uri": targetURI, "written_count": rowCount,
		}, message, true, stringPtr(taskID), nil)
	}
	if targetPath == "" {
		return NewCommandResult("RESULTS_CSV_EXPORT_INVALID", nil, i18n.Text("缺少导出目标路径", "missing export target path"), false, stringPtr(taskID), nil)
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return NewCommandResult("RESULTS_CSV_EXPORT_WRITE_FAILED", nil, err.Error(), false, stringPtr(taskID), nil)
	}
	if err := fileio.WriteFileAtomic(targetPath, body, 0o644); err != nil {
		return NewCommandResult("RESULTS_CSV_EXPORT_WRITE_FAILED", nil, err.Error(), false, stringPtr(taskID), nil)
	}
	return NewCommandResult("RESULTS_CSV_EXPORT_OK", map[string]any{
		"file_name": export.GitHubExportCSVTargetFileName(payload, targetPath, fileName), "path": targetPath, "written_count": rowCount,
	}, message, true, stringPtr(taskID), nil)
}

func (s *Service) invokeGitHubExport(payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("GITHUB_EXPORT_PAYLOAD_INVALID", nil, err.Error(), false, nil, nil)
	}
	result := s.exportResultsToGitHubContext(context.Background(), payload)
	return s.attachManualUploadNotification(payload, notify.UploadNotificationProviderGitHub, result)
}

func (s *Service) exportResultsToGitHubContext(ctx context.Context, payload map[string]any) CommandResult {
	cfg, warnings, err := export.GitHubExportConfigFromPayload(payload, s.githubDefaults())
	taskID := strings.TrimSpace(stringValue(firstNonNil(payload["task_id"], payload["taskId"]), ""))
	if err != nil {
		return NewCommandResult("GITHUB_EXPORT_CONFIG_INVALID", nil, err.Error(), false, stringPtr(taskID), warnings)
	}
	config := mapValue(firstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	probeCfg, _ := s.probeConfigFromSnapshot(config)
	var rows []probecore.ProbeRow
	if rawRows := firstNonNil(payload["results"], payload["rows"]); rawRows != nil {
		rows = export.ProbeRowsFromAny(rawRows)
		if len(rows) == 0 {
			return NewCommandResult("GITHUB_EXPORT_INPUT_INVALID", nil, i18n.Text("没有可导出的有效探测结果", "no valid probe result rows to export"), false, stringPtr(taskID), warnings)
		}
	} else {
		csvRows, readErr := export.ReadProbeRowsForGitHubFromCSV(s.resolveResultFilePath(payload, probeCfg))
		if readErr != nil {
			return NewCommandResult("GITHUB_EXPORT_INPUT_INVALID", nil, readErr.Error(), false, stringPtr(taskID), warnings)
		}
		rows = csvRows
	}
	selection, selectErr := notify.BuildUploadSelectionWithColoPaths(config, rows, probeCfg.DownloadSpeedMetric, s.ColoPaths())
	if selectErr != nil {
		return NewCommandResult("GITHUB_EXPORT_INPUT_INVALID", nil, selectErr.Error(), false, stringPtr(taskID), warnings)
	}
	warnings = append(warnings, selection.Warnings...)
	if len(selection.GitHubRows) == 0 {
		return NewCommandResult("GITHUB_EXPORT_INPUT_INVALID", nil, i18n.Text("没有可导出的 GitHub 结果。", "No GitHub results to export."), false, stringPtr(taskID), warnings)
	}
	body, rowCount, err := export.EncodeProbeRowsForGitHub(selection.GitHubRows, cfg)
	if err != nil {
		return NewCommandResult("GITHUB_EXPORT_INPUT_INVALID", nil, err.Error(), false, stringPtr(taskID), warnings)
	}
	if taskID == "" {
		taskID = fmt.Sprintf("manual-%s", s.now().Format("20060102-150405"))
	}
	result, err := export.ExportCSVToGitHub(ctx, cfg, taskID, body, rowCount, s.now(), s.newGitHubClient(cfg.Token, cfg.APIBaseURL))
	if err != nil {
		return NewCommandResult("GITHUB_EXPORT_FAILED", nil, err.Error(), false, stringPtr(taskID), warnings)
	}
	if persistErr := s.persistGitHubLastExportAt(result.ExportedAt); persistErr != nil {
		warnings = append(warnings, i18n.Textf("GitHub 导出成功，但记录最近导出时间失败：%v", "GitHub export succeeded, but failed to persist last export time: %v", persistErr))
	}
	selectionCfg := notify.UploadSelectionConfigFromSnapshot(config)
	targetCount, halfSuccess := dnsTargetHalfSuccess(rowCount, selectionCfg.GitHubTopN, effectiveProbeDownloadLimit(probeCfg), 0)
	return NewCommandResult("GITHUB_EXPORT_OK", map[string]any{
		"branch":       result.Branch,
		"commit_sha":   result.CommitSHA,
		"content_sha":  result.ContentSHA,
		"exported_at":  result.ExportedAt,
		"half_success": halfSuccess,
		"html_url":     result.HTMLURL,
		"owner":        result.Owner,
		"path":         result.Path,
		"repo":         result.Repo,
		"target_count": targetCount,
		"written_rows": result.WrittenRows,
	}, i18n.Textf("已导出 %d 条探测结果到 GitHub。", "Exported %d probe results to GitHub.", rowCount), true, stringPtr(taskID), warnings)
}

func (s *Service) persistGitHubLastExportAt(exportedAt string) error {
	exportedAt = strings.TrimSpace(exportedAt)
	if exportedAt == "" {
		return nil
	}
	s.configMu.Lock()
	defer s.configMu.Unlock()
	loaded, err := s.LoadConfig()
	if err != nil {
		return err
	}
	if !loaded.Existed {
		return nil
	}
	githubCfg := mapValue(loaded.Snapshot["github"])
	githubCfg["last_export_at"] = exportedAt
	loaded.Snapshot["github"] = githubCfg
	exportCfg := mapValue(loaded.Snapshot["export"])
	exportGitHub := mapValue(exportCfg["github"])
	exportGitHub["last_export_at"] = exportedAt
	exportCfg["github"] = exportGitHub
	loaded.Snapshot["export"] = exportCfg
	_, err = s.saveConfigPreservingSavedAtLocked(loaded.Snapshot, loaded.SavedAt)
	return err
}

func (s *Service) ExportProbeRowsToGitHub(ctx context.Context, snapshot map[string]any, taskID string, rows []probecore.ProbeRow) (githubcore.ExportResult, error) {
	cfg, _, err := export.GitHubExportConfigFromSnapshot(snapshot, s.githubDefaults())
	if err != nil {
		return githubcore.ExportResult{}, err
	}
	body, rowCount, err := export.EncodeProbeRowsForGitHub(rows, cfg)
	if err != nil {
		return githubcore.ExportResult{}, err
	}
	result, err := export.ExportCSVToGitHub(ctx, cfg, taskID, body, rowCount, s.now(), s.newGitHubClient(cfg.Token, cfg.APIBaseURL))
	if err != nil {
		return githubcore.ExportResult{}, err
	}
	// Remote export already succeeded; do not fail the scheduled run on local timestamp write error.
	_ = s.persistGitHubLastExportAt(result.ExportedAt)
	return result, nil
}

func (s *Service) githubExportBodyFromPayload(payload map[string]any, cfg githubcore.Config) ([]byte, int, error) {
	if rawRows := firstNonNil(payload["results"], payload["rows"]); rawRows != nil {
		rows := export.ProbeRowsFromAny(rawRows)
		if len(rows) == 0 {
			return nil, 0, errors.New(i18n.Text("没有可导出的有效探测结果", "no valid probe result rows to export"))
		}
		return export.EncodeProbeRowsForGitHub(rows, cfg)
	}
	config := mapValue(firstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	probeCfg, _ := s.probeConfigFromSnapshot(config)
	sourcePath := s.resolveResultFilePath(payload, probeCfg)
	rows, err := export.ReadProbeRowsForGitHubFromCSV(sourcePath)
	if err != nil {
		return nil, 0, err
	}
	return export.EncodeProbeRowsForGitHub(rows, cfg)
}

func (s *Service) resolveResultFilePath(payload map[string]any, cfg probecore.ProbeConfig) string {
	for _, key := range []string{"path", "source_path", "sourcePath", "target_path", "targetPath", "export_path", "exportPath"} {
		if path := strings.TrimSpace(stringValue(payload[key], "")); path != "" {
			return path
		}
	}
	if cfg.WriteOutput && strings.TrimSpace(cfg.OutputFile) != "" {
		return strings.TrimSpace(cfg.OutputFile)
	}
	path := filepath.Join(s.StorageLayout().Root, "result.csv")
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return "result.csv"
}

func (s *Service) attachManualUploadNotification(payload map[string]any, provider string, result CommandResult) CommandResult {
	if notify.UploadNotificationTriggerFromPayload(payload) != notify.UploadNotificationSourceManualPush {
		return result
	}
	config := mapValue(firstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	notification := notify.BuildUploadNotificationFromCommandResult(notify.CommandResultUploadNotificationInput{
		CreatedAt: s.now(), Provider: provider, Result: result, Source: notify.UploadNotificationSourceManualPush,
		TaskID: notify.CommandResultTaskID(payload, result), TopEntries: s.manualUploadNotificationTopEntries(payload),
	})
	warnings := s.sendUploadNotification(context.Background(), config, notification)
	result.Data = notify.CommandResultDataWithUploadNotification(result.Data, notification)
	result.Warnings = notify.DedupeStrings(append(result.Warnings, warnings...))
	return result
}

func (s *Service) manualUploadNotificationTopEntries(payload map[string]any) []contracts.UploadNotificationTopEntry {
	config := mapValue(firstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	rows := export.ProbeRowsFromAny(firstNonNil(payload["results"], payload["rows"]))
	if len(rows) == 0 {
		return nil
	}
	probeCfg, _ := s.probeConfigFromSnapshot(config)
	selection, err := notify.BuildUploadSelectionWithColoPaths(config, rows, probeCfg.DownloadSpeedMetric, s.ColoPaths())
	if err != nil {
		return nil
	}
	return notify.BuildUploadNotificationTopEntriesForSnapshot(config, selection.FilteredRows, probeCfg.DownloadSpeedMetric)
}

func (s *Service) probeConfigFromSnapshot(snapshot map[string]any) (probecore.ProbeConfig, []string) {
	s.mu.RLock()
	options := s.options.ProbeConfigOptions
	s.mu.RUnlock()
	return probecore.ConfigSnapshotToProbeConfig(snapshot, options)
}

func (s *Service) githubDefaults() githubcore.ConfigDefaults {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.options.GitHubDefaults
}

func (s *Service) newGitHubClient(token, configuredBaseURL string) *githubcore.Client {
	baseURL := strings.TrimSpace(configuredBaseURL)
	if baseURL == "" {
		s.mu.RLock()
		baseURL = s.options.GitHubAPIBaseURL
		s.mu.RUnlock()
	}
	client := s.nonStageHTTPClient()
	return githubcore.NewClientWithOptions(githubcore.ClientOptions{BaseURL: baseURL, HTTPClient: client, Token: token})
}
