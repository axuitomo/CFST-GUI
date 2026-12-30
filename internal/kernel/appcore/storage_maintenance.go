package appcore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/taskstate"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
)

type CleanupPolicy struct {
	TaskArchiveRetentionDays int `json:"task_archive_retention_days"`
	DiagnosticRetentionDays  int `json:"diagnostic_retention_days"`
	BackupRetentionDays      int `json:"backup_retention_days,omitempty"`
	BackupMaxFiles           int `json:"backup_max_files,omitempty"`
	BackupMaxTotalMB         int `json:"backup_max_total_mb,omitempty"`
}

type CleanupResult struct {
	ArchivedTasks        int      `json:"archived_tasks"`
	CompactedConfigFiles int      `json:"compacted_config_files,omitempty"`
	DeletedBackups       int      `json:"deleted_backups,omitempty"`
	DeletedImports       int      `json:"deleted_imports,omitempty"`
	DeletedLegacyBackups int      `json:"deleted_legacy_backups,omitempty"`
	DeletedLogs          int      `json:"deleted_logs,omitempty"`
	DeletedOrphans       int      `json:"deleted_orphans,omitempty"`
	DeletedTasks         int      `json:"deleted_tasks"`
	DeletedTemps         int      `json:"deleted_temps,omitempty"`
	DeletedDiagnostics   int      `json:"deleted_diagnostics"`
	FreedBytes           int64    `json:"freed_bytes"`
	Errors               []string `json:"errors,omitempty"`
	CompletedAt          string   `json:"completed_at"`
}

const (
	defaultBackupRetentionDays = probecore.DefaultBackupRetentionDays
	maxBackupFiles             = probecore.DefaultBackupMaxFiles
	maxBackupTotalBytes        = int64(probecore.DefaultBackupMaxTotalMB) * 1024 * 1024
)

// StorageUsageReport extracts typed storage usage metrics from StorageHealthReport maps.
type StorageUsageReport struct {
	TotalUsedBytes            int64
	EstimatedReclaimableBytes int64
	Tiers                     []map[string]any
	MigrationErrors           map[string]string
}

func ParseStorageUsageReport(report map[string]any) StorageUsageReport {
	var parsed StorageUsageReport
	if len(report) == 0 {
		return parsed
	}
	if total, ok := report["total_used_bytes"].(int64); ok {
		parsed.TotalUsedBytes = total
	}
	if reclaimable, ok := report["estimated_reclaimable_bytes"].(int64); ok {
		parsed.EstimatedReclaimableBytes = reclaimable
	}
	if tiers, ok := report["tiers"].([]map[string]any); ok {
		parsed.Tiers = tiers
	}
	if errs, ok := report["migration_errors"].(map[string]string); ok && len(errs) > 0 {
		parsed.MigrationErrors = errs
	}
	return parsed
}

type storageMaintenance struct {
	mu           sync.RWMutex
	last         CleanupResult
	health       map[string]any
	healthAt     time.Time
	healthPolicy CleanupPolicy
}

func (s *Service) maintenance() *storageMaintenance {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.maintenanceState == nil {
		s.maintenanceState = &storageMaintenance{}
	}
	return s.maintenanceState
}

func (s *Service) runStorageCleanup(policy CleanupPolicy) CleanupResult {
	layout := s.StorageLayout()
	now := s.now()
	result := CleanupResult{CompletedAt: now.Format(time.RFC3339)}
	s.mu.RLock()
	hook := s.options.RuntimeCleanupHook
	s.mu.RUnlock()
	if hook != nil {
		hook()
	}
	plan, planErrs := s.planStorageCleanup(policy, now)
	result.Errors = append(result.Errors, planErrs...)

	if len(plan.archivedTaskIDs) > 0 {
		store := taskstate.NewFileHotStore(layout.TasksRoot())
		deleted, err := store.DeleteArchivedBefore(now.AddDate(0, 0, -policy.TaskArchiveRetentionDays), 0)
		result.DeletedTasks += deleted
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
			for _, file := range plan.archivedFiles {
				if _, statErr := os.Stat(file.path); os.IsNotExist(statErr) {
					result.FreedBytes += file.size
				}
			}
		} else {
			result.FreedBytes += sumReclaimable(plan.archivedFiles)
		}
	}
	removeList := func(files []reclaimableFile, counter *int) {
		for _, file := range files {
			if err := os.Remove(file.path); err != nil {
				if !os.IsNotExist(err) {
					result.Errors = append(result.Errors, err.Error())
				}
				continue
			}
			*counter++
			result.FreedBytes += file.size
		}
	}
	removeList(plan.diagnostics, &result.DeletedDiagnostics)
	removeList(plan.backups, &result.DeletedBackups)
	removeList(plan.orphanResults, &result.DeletedOrphans)
	removeList(plan.imports, &result.DeletedImports)
	removeList(plan.corruptHistory, &result.DeletedDiagnostics)
	removeList(plan.staleTemps, &result.DeletedTemps)
	removeList(plan.legacyV1Backups, &result.DeletedLegacyBackups)
	removeList(plan.expiredLogs, &result.DeletedLogs)

	if plan.compactConfig != nil {
		applied, err := s.applyCompactConfig(layout.ConfigPath(), plan.compactConfig)
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
		} else if applied {
			result.CompactedConfigFiles++
			result.FreedBytes += plan.compactConfig.reclaimBytes
		}
	}
	if plan.staleDraft != nil {
		removed, err := s.removeStaleDraft(plan.staleDraft)
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
		} else if removed {
			result.CompactedConfigFiles++
			result.FreedBytes += plan.staleDraft.size
		}
	}
	if plan.compactProfiles != nil {
		applied, err := s.applyCompactProfiles(layout.SourceProfilesPath(), plan.compactProfiles)
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
		} else if applied {
			result.CompactedConfigFiles++
			result.FreedBytes += plan.compactProfiles.reclaimBytes
		}
	}

	s.maintenance().mu.Lock()
	s.maintenance().last = result
	s.maintenance().healthAt = time.Time{}
	s.maintenance().mu.Unlock()
	return result
}

func (s *Service) backupCleanupLimits() (int, int, int64) {
	retentionDays := defaultBackupRetentionDays
	maxFiles := maxBackupFiles
	maxTotalBytes := maxBackupTotalBytes
	loaded, err := s.LoadConfig()
	if err != nil {
		return retentionDays, maxFiles, maxTotalBytes
	}
	maintenance := mapValue(loaded.Snapshot["maintenance"])
	if value := intValue(firstNonNil(maintenance["backup_retention_days"], maintenance["backupRetentionDays"]), retentionDays); value > 0 {
		retentionDays = value
	}
	if value := intValue(firstNonNil(maintenance["backup_max_files"], maintenance["backupMaxFiles"]), maxFiles); value > 0 {
		maxFiles = value
	}
	if value := intValue(firstNonNil(maintenance["backup_max_total_mb"], maintenance["backupMaxTotalMB"]), probecore.DefaultBackupMaxTotalMB); value > 0 {
		maxTotalBytes = int64(value) * 1024 * 1024
	}
	return retentionDays, maxFiles, maxTotalBytes
}

func (s *Service) CleanupBackups(now time.Time) (int, int64, []string) {
	return s.cleanupBackupFiles(now, "")
}

func (s *Service) cleanupBackupFiles(now time.Time, protectPath string) (int, int64, []string) {
	retentionDays, maxFiles, maxTotalBytes := s.backupCleanupLimits()
	return s.cleanupBackupFilesWithLimits(now, protectPath, retentionDays, maxFiles, maxTotalBytes)
}

func (s *Service) cleanupBackupFilesWithLimits(now time.Time, protectPath string, retentionDays, maxFiles int, maxTotalBytes int64) (int, int64, []string) {
	reclaim := planBackupCleanup(s.StorageLayout().BackupsRoot(), now, protectPath, retentionDays, maxFiles, maxTotalBytes)
	var (
		deleted int
		freed   int64
		errs    []string
	)
	for _, file := range reclaim {
		if removeErr := os.Remove(file.path); removeErr != nil {
			errs = append(errs, removeErr.Error())
			continue
		}
		deleted++
		freed += file.size
	}
	return deleted, freed, errs
}

func (s *Service) applyCompactConfig(path string, action *compactConfigAction) (bool, error) {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if info.Size() != action.size || !info.ModTime().Equal(action.modTime) {
		return false, nil
	}
	s.mu.RLock()
	policyCfg := s.options.ConfigPolicy
	s.mu.RUnlock()
	if err := writeConfigSnapshotAt(path, action.snapshot, contracts.ConfigSchemaVersion, func(value map[string]any) map[string]any {
		return sanitizeServiceConfig(value, policyCfg)
	}, action.savedAt); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) removeStaleDraft(draft *reclaimableFile) (bool, error) {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	info, err := os.Stat(draft.path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if info.Size() != draft.size || !info.ModTime().Equal(draft.modTime) {
		return false, nil
	}
	loaded, err := s.LoadConfig()
	if err != nil {
		return false, err
	}
	draftStatus := s.draftStatusWithConfig(loaded, true)
	if !draftStatus.Exists || draftStatus.Error != "" || draftStatus.IsNewerThanSaved {
		return false, nil
	}
	if err := os.Remove(draft.path); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *Service) applyCompactProfiles(path string, action *compactProfilesAction) (bool, error) {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if info.Size() != action.size || !info.ModTime().Equal(action.modTime) {
		return false, nil
	}
	if _, err := sources.WriteCompactedSourceProfileStore(path, action.store, sources.DefaultSourceProfilesSchemaVersion); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) StorageHealthReport(payload map[string]any) map[string]any {
	return s.storageHealth(payload)
}

func (s *Service) storageHealth(payload map[string]any) map[string]any {
	policy := CleanupPolicy{
		TaskArchiveRetentionDays: intValue(firstNonNil(payload["task_archive_retention_days"], payload["taskArchiveRetentionDays"]), 30),
		DiagnosticRetentionDays:  intValue(firstNonNil(payload["diagnostic_retention_days"], payload["diagnosticRetentionDays"]), 7),
		BackupRetentionDays:      intValue(firstNonNil(payload["backup_retention_days"], payload["backupRetentionDays"]), 0),
		BackupMaxFiles:           intValue(firstNonNil(payload["backup_max_files"], payload["backupMaxFiles"]), 0),
		BackupMaxTotalMB:         intValue(firstNonNil(payload["backup_max_total_mb"], payload["backupMaxTotalMB"]), 0),
	}
	if policy.TaskArchiveRetentionDays < 0 {
		policy.TaskArchiveRetentionDays = 30
	}
	if policy.DiagnosticRetentionDays < 0 {
		policy.DiagnosticRetentionDays = 7
	}
	if policy.BackupRetentionDays < 0 {
		policy.BackupRetentionDays = 0
	}
	if policy.BackupMaxFiles < 0 {
		policy.BackupMaxFiles = 0
	}
	if policy.BackupMaxTotalMB < 0 {
		policy.BackupMaxTotalMB = 0
	}
	state := s.maintenance()
	now := s.now()
	state.mu.RLock()
	if !boolValue(payload["refresh"], false) && !state.healthAt.IsZero() && state.healthPolicy == policy && now.Sub(state.healthAt) < 5*time.Minute {
		cached := state.health
		state.mu.RUnlock()
		return cached
	}
	state.mu.RUnlock()
	layout := s.StorageLayout()
	tiers := []map[string]any{}
	total := int64(0)
	addTier := func(name, path string, recursive bool) {
		if strings.TrimSpace(path) == "" {
			return
		}
		used := directorySize(path, recursive)
		tiers = append(tiers, map[string]any{"tier": name, "path": path, "used_bytes": used})
		total += used
	}
	addTier("root", layout.Root, false)
	if strings.TrimSpace(layout.WarmConfigDir) != "" && filepath.Clean(layout.WarmConfigDir) != filepath.Clean(layout.Root) {
		addTier("warm", layout.WarmConfigDir, true)
	}
	addTier("tasks", layout.TasksRoot(), true)
	addTier("logs", layout.LogsRoot(), true)
	addTier("backups", layout.BackupsRoot(), true)
	addTier("exports", layout.ExportsRoot(), true)
	addTier("imports", filepath.Join(layout.Root, "imports"), true)
	addTier("updates", filepath.Join(layout.Root, "updates"), true)
	if strings.TrimSpace(layout.ColdDiagnosticsDir) != "" {
		addTier("diagnostics", layout.ColdDiagnosticsDir, true)
	}
	plan, _ := s.planStorageCleanup(policy, now)
	result := map[string]any{
		"root":                        layout.Root,
		"total_used_bytes":            total,
		"estimated_reclaimable_bytes": plan.totalReclaimableBytes(),
		"reclaimable_breakdown":       plan.breakdown(),
		"cached":                      false,
		"cached_at":                   now.Format(time.RFC3339),
		"tiers":                       tiers,
	}
	if errors := s.storageMigrationErrors(layout); len(errors) > 0 {
		result["migration_errors"] = errors
	}
	state.mu.Lock()
	state.health, state.healthAt, state.healthPolicy = result, now, policy
	state.mu.Unlock()
	return result
}

func (s *Service) storageMigrationErrors(layout contracts.StorageLayout) map[string]string {
	raw, err := os.ReadFile(layout.LegacyPath(contracts.FileBootstrap))
	if err != nil {
		return nil
	}
	var state struct {
		MigrationErrors map[string]string `json:"migration_errors"`
	}
	if json.Unmarshal(raw, &state) != nil {
		return nil
	}
	return state.MigrationErrors
}

func (s *Service) storageCleanupStatus() CleanupResult {
	state := s.maintenance()
	state.mu.RLock()
	defer state.mu.RUnlock()
	return state.last
}

func (s *Service) forceCleanLegacy() map[string]any {
	layout := s.StorageLayout()
	removed := []string{}
	for _, name := range []string{contracts.FileConfig, contracts.FileDesktopDraft, contracts.FileScheduler, contracts.FileSourceProfiles, contracts.FileDebugLog, contracts.FileErrorLog} {
		path := layout.LegacyPath(name)
		if path == layout.ConfigPath() || path == layout.DraftPath() || path == layout.SchedulerPath() || path == layout.SourceProfilesPath() {
			continue
		}
		if err := os.Remove(path); err == nil {
			removed = append(removed, name)
		}
	}
	return map[string]any{"removed": removed}
}
