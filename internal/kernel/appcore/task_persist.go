package appcore

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/probe"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
)

func (s *Service) PersistProbeResults(taskID string, rows []probecore.ProbeRow) error {
	s.mu.RLock()
	store := s.taskStore
	s.mu.RUnlock()
	if store == nil {
		return nil
	}
	return store.WriteResults(taskID, probe.ProbeRowsToResultRows(rows))
}

func (s *Service) PersistCancelledProbe(taskID string, result contracts.ProbeRunResult) error {
	if err := s.PersistProbeResults(taskID, result.Results); err != nil {
		return err
	}
	exported := 0
	if strings.TrimSpace(result.OutputFile) != "" && len(result.Results) > 0 {
		exported = len(result.Results)
	}
	payload := map[string]any{
		"completed_at":        s.now().Format(time.RFC3339),
		"current_stage":       result.FailureStage,
		"exported":            exported,
		"failed":              result.Summary.Failed,
		"failure_summary":     map[string]any{},
		"has_partial_results": len(result.Results) > 0,
		"passed":              result.Summary.Passed,
		"processed":           result.Summary.Processed,
		"result_count":        len(result.Results),
		"skipped":             result.Summary.Skipped,
		"started_at":          result.StartedAt,
		"target_path":         result.OutputFile,
		"task_context":        structToMap(result.TaskContext),
		"total":               result.Summary.Total,
	}
	snapshot := MergeTaskSnapshots(TaskSnapshot{}, TaskSnapshotFromEvent(taskID, "probe.cancelled", payload, s.now()))
	return s.writeTaskSnapshot(snapshot)
}

func (s *Service) PersistCompletedProbe(taskID string, result contracts.ProbeRunResult) error {
	if err := s.PersistProbeResults(taskID, result.Results); err != nil {
		return err
	}
	payload := map[string]any{
		"completed_at":    s.now().Format(time.RFC3339),
		"current_stage":   "completed",
		"exported":        len(result.Results),
		"failed":          result.Summary.Failed,
		"failure_summary": map[string]any{},
		"passed":          result.Summary.Passed,
		"processed":       result.Summary.Processed,
		"result_count":    len(result.Results),
		"skipped":         result.Summary.Skipped,
		"started_at":      result.StartedAt,
		"target_path":     result.OutputFile,
		"task_context":    structToMap(result.TaskContext),
		"total":           result.Summary.Total,
	}
	snapshot := MergeTaskSnapshots(TaskSnapshot{}, TaskSnapshotFromEvent(taskID, "probe.completed", payload, s.now()))
	return s.writeTaskSnapshot(snapshot)
}

func structToMap(value any) map[string]any {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil
	}
	return result
}

func stringPtr(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return &value
}

func decodeProbeControlRequest(raw []byte) (ProbeControlRequest, error) {
	var request ProbeControlRequest
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	if err := json.Unmarshal(raw, &request); err != nil {
		return ProbeControlRequest{}, err
	}
	return request, nil
}
