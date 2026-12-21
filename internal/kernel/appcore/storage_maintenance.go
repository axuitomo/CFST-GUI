package appcore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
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
	DeletedTasks         int      `json:"deleted_tasks"`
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

type storageMaintenance struct {
	mu       sync.RWMutex
	last     CleanupResult
	health   map[string]any
	healthAt time.Time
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
	if policy.TaskArchiveRetentionDays > 0 {
		before := now.AddDate(0, 0, -policy.TaskArchiveRetentionDays)
		store := taskstate.NewFileHotStore(layout.TasksRoot())
		deleted, err := store.DeleteArchivedBefore(before, 0)
		result.DeletedTasks += deleted
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
		}
	}
	if policy.DiagnosticRetentionDays > 0 && strings.TrimSpace(layout.ColdDiagnosticsDir) != "" {
		cutoff := now.AddDate(0, 0, -policy.DiagnosticRetentionDays)
		_ = filepath.WalkDir(layout.ColdDiagnosticsDir, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			info, statErr := entry.Info()
			if statErr == nil && info.ModTime().Before(cutoff) {
				if removeErr := os.Remove(path); removeErr != nil {
					result.Errors = append(result.Errors, removeErr.Error())
				} else {
					result.DeletedDiagnostics++
					result.FreedBytes += info.Size()
				}
			}
			return nil
		})
	}
	retentionDays, maxFiles, maxTotalBytes := s.backupCleanupLimits()
	if policy.BackupRetentionDays > 0 {
		retentionDays = policy.BackupRetentionDays
	}
	if policy.BackupMaxFiles > 0 {
		maxFiles = policy.BackupMaxFiles
	}
	if policy.BackupMaxTotalMB > 0 {
		maxTotalBytes = int64(policy.BackupMaxTotalMB) * 1024 * 1024
	}
	deletedBackups, freedBackupBytes, backupErrs := s.cleanupBackupFilesWithLimits(now, "", retentionDays, maxFiles, maxTotalBytes)
	result.DeletedBackups += deletedBackups
	result.FreedBytes += freedBackupBytes
	result.Errors = append(result.Errors, backupErrs...)
	compactedFiles, freedConfigBytes, compactErrs := s.compactConfigPackageFiles()
	result.CompactedConfigFiles += compactedFiles
	result.FreedBytes += freedConfigBytes
	result.Errors = append(result.Errors, compactErrs...)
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

func (s *Service) compactConfigPackageFiles() (int, int64, []string) {
	layout := s.StorageLayout()
	var (
		compacted int
		freed     int64
		errs      []string
	)
	loaded, loadErr := s.LoadConfig()
	if loadErr != nil {
		errs = append(errs, loadErr.Error())
	} else {
		if loaded.Existed {
			if info, statErr := os.Stat(layout.ConfigPath()); statErr == nil {
				savedAt := loaded.SavedAt
				if savedAt.IsZero() {
					savedAt = s.now()
				}
				candidate, err := json.MarshalIndent(map[string]any{
					"config_snapshot": loaded.Snapshot,
					"saved_at":        savedAt.Format(time.RFC3339),
					"schema_version":  contracts.ConfigSchemaVersion,
				}, "", "  ")
				if err == nil && int64(len(candidate)) < info.Size() {
					if _, saveErr := s.SaveConfig(loaded.Snapshot); saveErr != nil {
						errs = append(errs, saveErr.Error())
					} else {
						compacted++
						freed += info.Size() - int64(len(candidate))
					}
				}
			}
		}
		if status := s.draftStatusWithConfig(loaded, true); status.Exists && status.Error == "" && !status.IsNewerThanSaved {
			if info, statErr := os.Stat(layout.DraftPath()); statErr == nil {
				if removeErr := os.Remove(layout.DraftPath()); removeErr != nil {
					errs = append(errs, removeErr.Error())
				} else {
					compacted++
					freed += info.Size()
				}
			}
		}
	}
	profilesPath := layout.SourceProfilesPath()
	if info, statErr := os.Stat(profilesPath); statErr == nil {
		store, err := sources.LoadSourceProfileStore(profilesPath, sources.DefaultSourceProfilesSchemaVersion)
		if err != nil {
			errs = append(errs, err.Error())
		} else {
			candidate, marshalErr := json.MarshalIndent(store, "", "  ")
			if marshalErr == nil && int64(len(candidate)) < info.Size() {
				if saveErr := sources.SaveSourceProfileStoreAt(profilesPath, store, sources.DefaultSourceProfilesSchemaVersion, s.now()); saveErr != nil {
					errs = append(errs, saveErr.Error())
				} else {
					compacted++
					freed += info.Size() - int64(len(candidate))
				}
			}
		}
	}
	return compacted, freed, errs
}

func (s *Service) CleanupBackups(now time.Time) (int, int64, []string) {
	return s.cleanupBackupFiles(now, "")
}

func (s *Service) cleanupBackupFiles(now time.Time, protectPath string) (int, int64, []string) {
	retentionDays, maxFiles, maxTotalBytes := s.backupCleanupLimits()
	return s.cleanupBackupFilesWithLimits(now, protectPath, retentionDays, maxFiles, maxTotalBytes)
}

func (s *Service) cleanupBackupFilesWithLimits(now time.Time, protectPath string, retentionDays, maxFiles int, maxTotalBytes int64) (int, int64, []string) {
	backupsDir := s.StorageLayout().BackupsRoot()
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		return 0, 0, nil
	}
	type backupFile struct {
		path    string
		name    string
		modTime time.Time
		size    int64
	}
	files := make([]backupFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".zip" && ext != ".json" {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		files = append(files, backupFile{
			path:    filepath.Join(backupsDir, entry.Name()),
			name:    entry.Name(),
			modTime: info.ModTime(),
			size:    info.Size(),
		})
	}
	cleanProtect := ""
	if strings.TrimSpace(protectPath) != "" {
		cleanProtect = filepath.Clean(protectPath)
	}
	sort.Slice(files, func(i, j int) bool {
		if cleanProtect != "" {
			iProt := filepath.Clean(files[i].path) == cleanProtect
			jProt := filepath.Clean(files[j].path) == cleanProtect
			if iProt != jProt {
				return iProt
			}
		}
		if !files[i].modTime.Equal(files[j].modTime) {
			return files[i].modTime.After(files[j].modTime)
		}
		return files[i].name > files[j].name
	})
	cutoff := now.AddDate(0, 0, -retentionDays)
	var (
		kept       int
		totalBytes int64
		deleted    int
		freed      int64
		errs       []string
	)
	for _, file := range files {
		if cleanProtect != "" && filepath.Clean(file.path) == cleanProtect {
			kept++
			totalBytes += file.size
			continue
		}
		expired := file.modTime.Before(cutoff)
		overLimit := kept >= maxFiles || (kept > 0 && totalBytes+file.size > maxTotalBytes)
		if !expired && !overLimit {
			kept++
			totalBytes += file.size
			continue
		}
		if removeErr := os.Remove(file.path); removeErr != nil {
			errs = append(errs, removeErr.Error())
			continue
		}
		deleted++
		freed += file.size
	}
	return deleted, freed, errs
}

func (s *Service) storageHealth(payload map[string]any) map[string]any {
	state := s.maintenance()
	state.mu.RLock()
	if !boolValue(payload["refresh"], false) && !state.healthAt.IsZero() && time.Since(state.healthAt) < 5*time.Minute {
		cached := state.health
		state.mu.RUnlock()
		return cached
	}
	state.mu.RUnlock()
	layout := s.StorageLayout()
	tiers := []map[string]any{}
	total := int64(0)
	for _, tier := range []struct{ name, path string }{
		{"hot", layout.Root},
		{"warm", layout.WarmConfigDir},
		{"cold", layout.ExportsRoot()},
		{"backups", layout.BackupsRoot()},
		{"updates", filepath.Join(layout.Root, "updates")},
	} {
		if strings.TrimSpace(tier.path) == "" {
			continue
		}
		used := int64(0)
		if entries, err := os.ReadDir(tier.path); err == nil {
			for _, entry := range entries {
				if info, infoErr := entry.Info(); infoErr == nil && !entry.IsDir() {
					used += info.Size()
				}
			}
		}
		tiers = append(tiers, map[string]any{"tier": tier.name, "path": tier.path, "used_bytes": used})
		total += used
	}
	result := map[string]any{"root": layout.Root, "total_used_bytes": total, "estimated_reclaimable_bytes": int64(0), "cached": false, "cached_at": s.now().Format(time.RFC3339), "tiers": tiers}
	if errors := s.storageMigrationErrors(layout); len(errors) > 0 {
		result["migration_errors"] = errors
	}
	state.mu.Lock()
	state.health, state.healthAt = result, s.now()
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
