package appcore

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

func (s *Service) exportProbeResultsNoPause(ctx context.Context, cfg probecore.ProbeConfig, taskID, debugLogPath string, rows []utils.CloudflareIPData) (probecore.WorkflowExportResult, error) {
	outputFile := currentServiceOutputFile(cfg)
	if outputFile == "" {
		return probecore.WorkflowExportResult{}, nil
	}
	if err := os.MkdirAll(filepath.Dir(outputFile), 0o755); err != nil {
		return probecore.WorkflowExportResult{Warnings: []string{i18n.Textf("创建导出目录失败：%v", "Failed to create export directory: %v", err)}}, nil
	}
	writer := utils.CSVWriter{Path: outputFile, Append: cfg.ExportAppend, Encoding: cfg.CSVEncoding, PortPolicy: cfg.CSVPortPolicy}
	if err := writer.ExportContext(ctx, rows, nil); err != nil {
		return probecore.WorkflowExportResult{Warnings: []string{i18n.Textf("结果导出失败：%v", "Failed to export results: %v", err)}}, nil
	}
	_ = s.PublishProbeEvent(context.Background(), ProbeEvent{Event: "probe.partial_export", TaskID: taskID, Payload: withProbeDebugLogPath(map[string]any{"target_path": outputFile, "written": len(rows)}, debugLogPath)})
	s.DebugLogger().Event("probe.export", map[string]any{"counts": map[string]any{"written": len(rows)}, "message": i18n.Text("CSV 提前导出完成。", "Early CSV export completed."), "target_path": outputFile, "task_id": taskID})
	return probecore.WorkflowExportResult{OutputFile: outputFile}, nil
}

func (s *Service) exportProbeResults(ctx context.Context, cfg probecore.ProbeConfig, taskID, debugLogPath string, rows []utils.CloudflareIPData) (probecore.WorkflowExportResult, error) {
	s.waitProbePaused(taskID, "export", "")
	if s.probeCancelled(ctx, taskID) {
		return probecore.WorkflowExportResult{}, probecore.ErrProbeCanceled
	}
	outputFile := currentServiceOutputFile(cfg)
	if outputFile == "" {
		return probecore.WorkflowExportResult{}, nil
	}
	if err := os.MkdirAll(filepath.Dir(outputFile), 0o755); err != nil {
		return probecore.WorkflowExportResult{Warnings: []string{i18n.Textf("创建导出目录失败：%v", "Failed to create export directory: %v", err)}}, nil
	}
	writer := utils.CSVWriter{Path: outputFile, Append: cfg.ExportAppend, Encoding: cfg.CSVEncoding, PortPolicy: cfg.CSVPortPolicy}
	if err := writer.ExportContext(ctx, rows, func() { s.waitProbePaused(taskID, "export", "") }); err != nil {
		if errors.Is(err, context.Canceled) {
			return probecore.WorkflowExportResult{}, probecore.ErrProbeCanceled
		}
		return probecore.WorkflowExportResult{Warnings: []string{i18n.Textf("结果导出失败：%v", "Failed to export results: %v", err)}}, nil
	}
	if s.probeCancelled(ctx, taskID) {
		return probecore.WorkflowExportResult{}, probecore.ErrProbeCanceled
	}
	_ = s.PublishProbeEvent(context.Background(), ProbeEvent{Event: "probe.partial_export", TaskID: taskID, Payload: withProbeDebugLogPath(map[string]any{"target_path": outputFile, "written": len(rows)}, debugLogPath)})
	s.DebugLogger().Event("probe.export", map[string]any{"counts": map[string]any{"written": len(rows)}, "message": i18n.Text("CSV 导出完成。", "CSV export completed."), "target_path": outputFile, "task_id": taskID})
	return probecore.WorkflowExportResult{OutputFile: outputFile}, nil
}
