package taskstate

import (
	"testing"
	"time"
)

func TestTaskSnapshotResumeEventClearsResumeCapable(t *testing.T) {
	base := TaskSnapshot{ResumeCapable: true, RuntimeAttached: true, SessionState: "paused_runtime"}
	event := TaskSnapshotFromEvent("task-1", "probe.resumed", map[string]any{}, time.Unix(1, 0))
	merged := MergeTaskSnapshots(base, event)
	if merged.ResumeCapable || !merged.RuntimeAttached || merged.SessionState != "active_runtime" {
		t.Fatalf("merged resume state = %#v", merged)
	}
}

func TestTaskSnapshotTerminalEventClearsRuntimeFlags(t *testing.T) {
	base := TaskSnapshot{ResumeCapable: true, RuntimeAttached: true, SessionState: "paused_runtime"}
	event := TaskSnapshotFromEvent("task-1", "probe.cancelled", map[string]any{}, time.Unix(1, 0))
	merged := MergeTaskSnapshots(base, event)
	if merged.ResumeCapable || merged.RuntimeAttached || merged.SessionState != "persisted_only" {
		t.Fatalf("merged terminal state = %#v", merged)
	}
}

func TestTaskSnapshotCancelledWithPartialResultsKeepsCountsAndPath(t *testing.T) {
	event := TaskSnapshotFromEvent("task-partial", "probe.cancelled", map[string]any{
		"has_partial_results": true,
		"passed":              2,
		"processed":           3,
		"result_count":        2,
		"stage":               "stage3_get",
		"target_path":         "C:/exports/partial.csv",
		"total":               10,
	}, time.Unix(2, 0))
	if event.Status != "cancelled" || event.CurrentStage != "stage3_get" {
		t.Fatalf("cancelled partial snapshot = %#v", event)
	}
	if event.ExportRecord == nil || event.ExportRecord.WrittenCount != 2 || event.ExportRecord.FileName != "partial.csv" {
		t.Fatalf("cancelled partial export record = %#v", event.ExportRecord)
	}
	if event.Progress == nil || event.Progress.Passed != 2 || event.Progress.Processed != 3 || event.Progress.Total != 10 {
		t.Fatalf("cancelled partial progress = %#v", event.Progress)
	}
}

func TestTaskSnapshotPersistsMCISProgressSeparately(t *testing.T) {
	payload := map[string]any{
		"candidate_count": 17, "completed": 64, "concurrency": 32, "elapsed_ms": 1500,
		"failed": 40, "last_colo": "HKG", "last_ip": "198.51.100.10", "last_ok": true,
		"source_id": "source-1", "source_name": "香港源", "stage": "stage0_mcis", "succeeded": 24, "total": 256,
	}
	snapshot := TaskSnapshotFromEvent("task-1", "probe.mcis.progress", payload, time.Unix(1, 0))
	if snapshot.CurrentStage != "stage0_mcis" || snapshot.Progress != nil || snapshot.MCISProgress == nil {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	progress := snapshot.MCISProgress
	if progress.Completed != 64 || progress.Total != 256 || progress.CandidateCount != 17 || progress.Succeeded != 24 || progress.Failed != 40 {
		t.Fatalf("MICS progress = %#v", progress)
	}
	merged := MergeTaskSnapshots(snapshot, TaskSnapshotFromEvent("task-1", "probe.progress", map[string]any{
		"processed": 1, "total": 10, "stage": "stage1_tcp",
	}, time.Unix(2, 0)))
	if merged.MCISProgress == nil || merged.MCISProgress.Completed != 64 || merged.Progress == nil || merged.Progress.Processed != 1 {
		t.Fatalf("merged snapshot = %#v", merged)
	}
}

func TestTaskSnapshotUpdatesProgressFromStageSummaryAndCompleted(t *testing.T) {
	base := MergeTaskSnapshots(
		TaskSnapshot{},
		TaskSnapshotFromEvent("task-1", "probe.progress", map[string]any{
			"stage": "stage3_get", "processed": 10, "passed": 8, "failed": 2, "total": 100, "qualified_target": 15,
		}, time.Unix(1, 0)),
	)
	afterSummary := MergeTaskSnapshots(base, TaskSnapshotFromEvent("task-1", "probe.stage_summary", map[string]any{
		"stage": "stage3_get",
		"counts": map[string]any{
			"input": 100, "total": 100, "processed": 20, "passed": 15, "failed": 5, "skipped": 80,
		},
	}, time.Unix(2, 0)))
	if afterSummary.Progress == nil || afterSummary.Progress.Processed != 20 || afterSummary.Progress.Passed != 15 || afterSummary.Progress.Failed != 5 || afterSummary.Progress.Skipped != 80 || afterSummary.Progress.QualifiedTarget != 15 {
		t.Fatalf("afterSummary.Progress = %#v", afterSummary.Progress)
	}
	afterCompleted := MergeTaskSnapshots(afterSummary, TaskSnapshotFromEvent("task-1", "probe.completed", map[string]any{
		"passed": 15, "failed": 5, "processed": 20, "skipped": 80, "total": 100, "result_count": 15,
	}, time.Unix(3, 0)))
	if afterCompleted.Progress == nil || afterCompleted.Progress.Processed != 20 || afterCompleted.Progress.Passed != 15 || afterCompleted.Progress.Failed != 5 || afterCompleted.Progress.Skipped != 80 {
		t.Fatalf("afterCompleted.Progress = %#v", afterCompleted.Progress)
	}
}

func TestSplitTaskExportPathBareFilename(t *testing.T) {
	fileName, targetDir := splitTaskExportPath("result.csv")
	if fileName != "result.csv" || targetDir != "" {
		t.Fatalf("got (%q, %q), want (%q, %q)", fileName, targetDir, "result.csv", "")
	}
	fileName, targetDir = splitTaskExportPath(`C:\exports\result.csv`)
	if fileName != "result.csv" || targetDir != `C:\exports` {
		t.Fatalf("got (%q, %q), want (%q, %q)", fileName, targetDir, "result.csv", `C:\exports`)
	}
}
