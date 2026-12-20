package taskstate

import (
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
)

func taskSnapshotStatusForEvent(event string, payload map[string]any) string {
	switch event {
	case "probe.preprocessed":
		if taskSnapshotInt(payload["accepted"], 0) > 0 {
			return "preparing"
		}
		return "no_results"
	case "probe.progress", "probe.resumed", "probe.speed", "probe.partial_export":
		return "running"
	case "probe.cooling":
		return "cooling"
	case "probe.failed":
		return "failed"
	case "probe.cancelled":
		return "cancelled"
	case "probe.export_completed", "probe.export_failed":
		return "completed"
	case contracts.UploadNotificationEvent:
		return ""
	case "probe.completed":
		if taskSnapshotInt(taskSnapshotFirst(payload["result_count"], payload["passed"], payload["exported"]), 0) > 0 {
			return "completed"
		}
		return "no_results"
	default:
		return "running"
	}
}

func mcisProgressSnapshotFromEvent(event string, payload map[string]any) *MCISProgressSnapshot {
	if event != "probe.mcis.progress" {
		return nil
	}
	return &MCISProgressSnapshot{
		CandidateCount: taskSnapshotInt(payload["candidate_count"], 0),
		Completed:      taskSnapshotInt(payload["completed"], 0),
		Concurrency:    taskSnapshotInt(payload["concurrency"], 0),
		ElapsedMS:      int64(taskSnapshotInt(payload["elapsed_ms"], 0)),
		Failed:         taskSnapshotInt(payload["failed"], 0),
		LastColo:       strings.TrimSpace(taskSnapshotString(payload["last_colo"])),
		LastIP:         strings.TrimSpace(taskSnapshotString(payload["last_ip"])),
		LastOK:         taskSnapshotBool(payload["last_ok"], false),
		SourceID:       strings.TrimSpace(taskSnapshotString(payload["source_id"])),
		SourceName:     strings.TrimSpace(taskSnapshotString(payload["source_name"])),
		Succeeded:      taskSnapshotInt(payload["succeeded"], 0),
		Total:          taskSnapshotInt(payload["total"], 0),
	}
}

func taskProgressSnapshotFromEvent(event string, payload map[string]any) *TaskProgressSnapshot {
	switch event {
	case "probe.preprocessed":
		return &TaskProgressSnapshot{
			Failed: taskSnapshotInt(payload["invalid"], 0), Passed: taskSnapshotInt(payload["accepted"], 0),
			Stage: "stage0_pool", Total: taskSnapshotInt(payload["total"], 0),
		}
	case "probe.progress":
		return &TaskProgressSnapshot{
			Failed: taskSnapshotInt(payload["failed"], 0), Passed: taskSnapshotInt(payload["passed"], 0),
			Processed: taskSnapshotInt(payload["processed"], 0), Stage: strings.TrimSpace(taskSnapshotString(payload["stage"])),
			QualifiedTarget: taskSnapshotInt(payload["qualified_target"], 0),
			Total:           taskSnapshotInt(payload["total"], 0),
		}
	case "probe.stage_summary":
		counts, ok := payload["counts"].(map[string]any)
		if !ok || len(counts) == 0 {
			return nil
		}
		total := taskSnapshotInt(taskSnapshotFirst(counts["total"], counts["input"]), 0)
		processed := taskSnapshotInt(counts["processed"], total)
		passed := taskSnapshotInt(counts["passed"], 0)
		failed := taskSnapshotInt(counts["failed"], max(0, processed-passed))
		skipped := taskSnapshotInt(counts["skipped"], max(0, total-processed))
		return &TaskProgressSnapshot{
			Failed:    failed,
			Passed:    passed,
			Processed: processed,
			Skipped:   skipped,
			Stage:     strings.TrimSpace(taskSnapshotString(payload["stage"])),
			Total:     total,
		}
	case "probe.completed", "probe.cancelled":
		if payload["total"] == nil && payload["processed"] == nil && payload["failed"] == nil {
			return nil
		}
		total := taskSnapshotInt(payload["total"], 0)
		processed := taskSnapshotInt(payload["processed"], total)
		passed := taskSnapshotInt(taskSnapshotFirst(payload["passed"], payload["result_count"], payload["exported"]), 0)
		failed := taskSnapshotInt(payload["failed"], max(0, processed-passed))
		skipped := taskSnapshotInt(payload["skipped"], max(0, total-processed))
		stage := "completed"
		if event == "probe.cancelled" {
			stage = strings.TrimSpace(taskSnapshotString(payload["stage"]))
			if stage == "" {
				stage = "cancelled"
			}
		}
		return &TaskProgressSnapshot{
			Failed:    failed,
			Passed:    passed,
			Processed: processed,
			Skipped:   skipped,
			Stage:     stage,
			Total:     total,
		}
	default:
		return nil
	}
}

func exportRecordSnapshotFromEvent(taskID, event string, payload map[string]any, now time.Time) *ExportRecordSnapshot {
	targetPath := strings.TrimSpace(taskSnapshotString(payload["target_path"]))
	sourcePath := strings.TrimSpace(taskSnapshotString(taskSnapshotFirst(payload["source_path"], payload["sourcePath"])))
	if targetPath == "" && event != "probe.completed" && event != "probe.partial_export" && event != "probe.export_completed" {
		return nil
	}
	written := taskSnapshotInt(payload["written"], 0)
	if event == "probe.completed" || event == "probe.cancelled" {
		written = taskSnapshotInt(taskSnapshotFirst(payload["exported"], payload["result_count"], payload["passed"]), written)
	}
	if written <= 0 && targetPath == "" {
		return nil
	}
	fileName, targetDir := splitTaskExportPath(targetPath)
	return &ExportRecordSnapshot{
		FileName: fileName, Format: "csv", LastWriteAt: now.Format(time.RFC3339), SourcePath: sourcePath,
		TargetDir: targetDir, TaskID: taskID, WrittenCount: written,
	}
}
