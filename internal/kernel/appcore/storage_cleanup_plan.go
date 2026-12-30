package appcore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/taskstate"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/jsoncompat"
)

const (
	importsGraceDuration       = 24 * time.Hour
	importsCorruptDraftGrace   = 7 * 24 * time.Hour
	orphanResultsGraceDuration = time.Hour
	staleTempMaxAge            = time.Hour
	minCorruptHistoryRetention = 7
)

type reclaimableFile struct {
	path    string
	size    int64
	modTime time.Time
}

type storageCleanupPlan struct {
	archivedTaskIDs []string
	archivedFiles   []reclaimableFile
	diagnostics     []reclaimableFile
	backups         []reclaimableFile
	orphanResults   []reclaimableFile
	imports         []reclaimableFile
	corruptHistory  []reclaimableFile
	staleTemps      []reclaimableFile
	legacyV1Backups []reclaimableFile
	expiredLogs     []reclaimableFile
	staleDraft      *reclaimableFile
	compactConfig   *compactConfigAction
	compactProfiles *compactProfilesAction
}

type compactConfigAction struct {
	savedAt      time.Time
	snapshot     map[string]any
	reclaimBytes int64
	size         int64
	modTime      time.Time
}

type compactProfilesAction struct {
	store        contracts.SourceProfileStore
	reclaimBytes int64
	size         int64
	modTime      time.Time
}

func sumReclaimable(files []reclaimableFile) int64 {
	var total int64
	for _, file := range files {
		total += file.size
	}
	return total
}

func (p storageCleanupPlan) totalReclaimableBytes() int64 {
	total := sumReclaimable(p.archivedFiles) +
		sumReclaimable(p.diagnostics) +
		sumReclaimable(p.backups) +
		sumReclaimable(p.orphanResults) +
		sumReclaimable(p.imports) +
		sumReclaimable(p.corruptHistory) +
		sumReclaimable(p.staleTemps) +
		sumReclaimable(p.legacyV1Backups) +
		sumReclaimable(p.expiredLogs)
	if p.staleDraft != nil {
		total += p.staleDraft.size
	}
	if p.compactConfig != nil {
		total += p.compactConfig.reclaimBytes
	}
	if p.compactProfiles != nil {
		total += p.compactProfiles.reclaimBytes
	}
	return total
}

func (p storageCleanupPlan) breakdown() map[string]int64 {
	breakdown := map[string]int64{}
	add := func(key string, bytes int64) {
		if bytes > 0 {
			breakdown[key] = bytes
		}
	}
	add("archived_tasks", sumReclaimable(p.archivedFiles))
	add("diagnostics", sumReclaimable(p.diagnostics))
	add("backups", sumReclaimable(p.backups))
	add("orphan_results", sumReclaimable(p.orphanResults))
	add("imports", sumReclaimable(p.imports))
	add("corrupt_history", sumReclaimable(p.corruptHistory))
	add("stale_temps", sumReclaimable(p.staleTemps))
	add("legacy_v1_backups", sumReclaimable(p.legacyV1Backups))
	add("expired_logs", sumReclaimable(p.expiredLogs))
	configBytes := int64(0)
	if p.staleDraft != nil {
		configBytes += p.staleDraft.size
	}
	if p.compactConfig != nil {
		configBytes += p.compactConfig.reclaimBytes
	}
	if p.compactProfiles != nil {
		configBytes += p.compactProfiles.reclaimBytes
	}
	add("config_compaction", configBytes)
	return breakdown
}

func (s *Service) planStorageCleanup(policy CleanupPolicy, now time.Time) (storageCleanupPlan, []string) {
	layout := s.StorageLayout()
	var (
		plan storageCleanupPlan
		errs []string
	)
	if policy.TaskArchiveRetentionDays > 0 {
		cutoff := now.AddDate(0, 0, -policy.TaskArchiveRetentionDays)
		archivedIDs, archivedFiles := planArchivedTaskCleanup(layout.TasksRoot(), cutoff)
		plan.archivedTaskIDs = archivedIDs
		plan.archivedFiles = archivedFiles
	}
	if policy.DiagnosticRetentionDays > 0 && strings.TrimSpace(layout.ColdDiagnosticsDir) != "" {
		cutoff := now.AddDate(0, 0, -policy.DiagnosticRetentionDays)
		plan.diagnostics = planFilesOlderThan(layout.ColdDiagnosticsDir, cutoff, true)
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
	plan.backups = planBackupCleanup(layout.BackupsRoot(), now, "", retentionDays, maxFiles, maxTotalBytes)
	plan.orphanResults = planOrphanTaskResults(layout.TasksRoot(), now.Add(-orphanResultsGraceDuration))
	plan.corruptHistory = planCorruptHistoryFiles(layout.ResultHistoryPath(), now, max(policy.DiagnosticRetentionDays, minCorruptHistoryRetention))
	plan.staleTemps = planStaleTempFiles(layout, now.Add(-staleTempMaxAge))
	logRetentionDays := policy.DiagnosticRetentionDays
	if logRetentionDays <= 0 {
		logRetentionDays = minCorruptHistoryRetention
	}
	plan.expiredLogs = planExpiredRotatedLogs(layout.LogsRoot(), now.AddDate(0, 0, -logRetentionDays))

	loaded, loadErr := s.LoadConfig()
	if loadErr != nil {
		errs = append(errs, loadErr.Error())
	} else {
		if loaded.Existed {
			if info, statErr := os.Stat(layout.ConfigPath()); statErr == nil {
				savedAt := loaded.SavedAt
				if savedAt.IsZero() {
					savedAt = now
				}
				candidate, err := json.Marshal(map[string]any{
					"config_snapshot": loaded.Snapshot,
					"saved_at":        savedAt.Format(time.RFC3339),
					"schema_version":  contracts.ConfigSchemaVersion,
				})
				if err == nil && int64(len(candidate)) < info.Size() {
					plan.compactConfig = &compactConfigAction{
						savedAt:      savedAt,
						snapshot:     loaded.Snapshot,
						reclaimBytes: info.Size() - int64(len(candidate)),
						size:         info.Size(),
						modTime:      info.ModTime(),
					}
				}
			}
			if v1 := planLegacyV1Backup(layout.ConfigPath(), true); v1 != nil {
				plan.legacyV1Backups = append(plan.legacyV1Backups, *v1)
			}
		}
		draftStatus := s.draftStatusWithConfig(loaded, true)
		if draftStatus.Exists && draftStatus.Error == "" && !draftStatus.IsNewerThanSaved {
			if info, statErr := os.Stat(layout.DraftPath()); statErr == nil {
				plan.staleDraft = &reclaimableFile{path: layout.DraftPath(), size: info.Size(), modTime: info.ModTime()}
			}
		}
		if v1 := planLegacyV1Backup(layout.DraftPath(), false); v1 != nil {
			plan.legacyV1Backups = append(plan.legacyV1Backups, *v1)
		}
	}

	profilesPath := layout.SourceProfilesPath()
	var (
		profilesStore  contracts.SourceProfileStore
		profilesLoaded bool
	)
	if info, statErr := os.Stat(profilesPath); statErr == nil {
		store, err := sources.LoadSourceProfileStore(profilesPath, sources.DefaultSourceProfilesSchemaVersion)
		if err != nil {
			errs = append(errs, err.Error())
		} else {
			profilesStore = store
			profilesLoaded = true
			candidate, marshalErr := sources.MarshalSourceProfileStore(store)
			if marshalErr == nil && int64(len(candidate)) < info.Size() {
				plan.compactProfiles = &compactProfilesAction{
					store:        store,
					reclaimBytes: info.Size() - int64(len(candidate)),
					size:         info.Size(),
					modTime:      info.ModTime(),
				}
			}
		}
	} else if os.IsNotExist(statErr) {
		profilesLoaded = true
	}

	// Only delete unreferenced imports when both config and source-profiles loaded cleanly.
	if loadErr == nil && profilesLoaded {
		draftLoaded, draftErr := s.LoadDraft()
		grace := importsGraceDuration
		if draftErr != nil {
			grace = importsCorruptDraftGrace
		}
		refs := collectReferencedImportPaths(loaded.Snapshot, profilesStore, draftLoaded.Snapshot)
		plan.imports = planUnreferencedImports(filepath.Join(layout.Root, "imports"), refs, now.Add(-grace))
	}
	return plan, errs
}

func planArchivedTaskCleanup(tasksRoot string, cutoff time.Time) ([]string, []reclaimableFile) {
	store := taskstate.NewFileHotStore(tasksRoot)
	list, err := store.ListTaskSnapshots("", true)
	if err != nil {
		return nil, nil
	}
	var (
		ids   []string
		files []reclaimableFile
	)
	for _, snapshot := range list {
		if !snapshot.Archived {
			continue
		}
		timestamp, parseErr := time.Parse(time.RFC3339, snapshot.UpdatedAt)
		if parseErr != nil || timestamp.After(cutoff) {
			continue
		}
		ids = append(ids, snapshot.TaskID)
		storageID := taskstate.TaskStorageID(snapshot.TaskID)
		snapshotPath := filepath.Join(tasksRoot, storageID+".json")
		if info, statErr := os.Stat(snapshotPath); statErr == nil {
			files = append(files, reclaimableFile{path: snapshotPath, size: info.Size()})
		}
		resultsPath := filepath.Join(tasksRoot, storageID+"-results.json")
		if info, statErr := os.Stat(resultsPath); statErr == nil {
			files = append(files, reclaimableFile{path: resultsPath, size: info.Size()})
		}
	}
	return ids, files
}

func planOrphanTaskResults(tasksRoot string, cutoff time.Time) []reclaimableFile {
	entries, err := os.ReadDir(tasksRoot)
	if err != nil {
		return nil
	}
	snapshots := map[string]struct{}{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".json") && !strings.HasSuffix(name, "-results.json") {
			snapshots[strings.TrimSuffix(name, ".json")] = struct{}{}
		}
	}
	var orphans []reclaimableFile
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, "-results.json") {
			continue
		}
		stem := strings.TrimSuffix(name, "-results.json")
		if _, exists := snapshots[stem]; exists {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil || !info.ModTime().Before(cutoff) {
			continue
		}
		orphans = append(orphans, reclaimableFile{path: filepath.Join(tasksRoot, name), size: info.Size()})
	}
	return orphans
}

func collectReferencedImportPaths(configSnapshot map[string]any, profiles contracts.SourceProfileStore, draftSnapshot map[string]any) map[string]struct{} {
	refs := map[string]struct{}{}
	addSource := func(src contracts.Source) {
		if sources.SourceKind(src) != "file" {
			return
		}
		rawPath := strings.TrimSpace(src.Path)
		if rawPath == "" {
			return
		}
		// Normalize both Windows and POSIX separators so cross-platform imported configs still protect imports/.
		normalized := strings.ReplaceAll(rawPath, "\\", "/")
		cleaned := filepath.ToSlash(filepath.Clean(normalized))
		refs[strings.ToLower(cleaned)] = struct{}{}
		baseIdx := strings.LastIndex(cleaned, "/")
		base := cleaned
		if baseIdx >= 0 {
			base = cleaned[baseIdx+1:]
		}
		base = strings.ToLower(base)
		if base != "" && base != "." {
			refs["base:"+base] = struct{}{}
		}
	}
	for _, src := range sources.SourcesFromAny(configSnapshot["sources"]) {
		addSource(src)
	}
	for _, src := range sources.SourcesFromAny(draftSnapshot["sources"]) {
		addSource(src)
	}
	for _, item := range profiles.Items {
		for _, src := range item.Sources {
			addSource(src)
		}
	}
	return refs
}

func planUnreferencedImports(importsDir string, refs map[string]struct{}, cutoff time.Time) []reclaimableFile {
	entries, err := os.ReadDir(importsDir)
	if err != nil {
		return nil
	}
	var reclaim []reclaimableFile
	for _, entry := range entries {
		if entry.IsDir() || isStaleTempFileName(entry.Name()) {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil || !info.ModTime().Before(cutoff) {
			continue
		}
		fullPath := filepath.Join(importsDir, entry.Name())
		normFull := strings.ToLower(filepath.ToSlash(filepath.Clean(fullPath)))
		normBase := "base:" + strings.ToLower(entry.Name())
		if _, used := refs[normFull]; used {
			continue
		}
		if _, used := refs[normBase]; used {
			continue
		}
		reclaim = append(reclaim, reclaimableFile{path: fullPath, size: info.Size()})
	}
	return reclaim
}

func planCorruptHistoryFiles(historyPath string, now time.Time, retentionDays int) []reclaimableFile {
	matches, err := filepath.Glob(historyPath + ".corrupt-*")
	if err != nil || len(matches) <= 1 {
		return nil
	}
	type item struct {
		file    reclaimableFile
		modTime time.Time
	}
	items := make([]item, 0, len(matches))
	for _, path := range matches {
		info, statErr := os.Stat(path)
		if statErr != nil || info.IsDir() {
			continue
		}
		items = append(items, item{file: reclaimableFile{path: path, size: info.Size()}, modTime: info.ModTime()})
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].modTime.Equal(items[j].modTime) {
			return items[i].modTime.After(items[j].modTime)
		}
		return items[i].file.path > items[j].file.path
	})
	cutoff := now.AddDate(0, 0, -retentionDays)
	var reclaim []reclaimableFile
	// Always keep the newest corrupt snapshot for manual forensics.
	for _, entry := range items[1:] {
		if entry.modTime.Before(cutoff) {
			reclaim = append(reclaim, entry.file)
		}
	}
	return reclaim
}

func isStaleTempFileName(name string) bool {
	// Include .upload-*.tmp created by WebUI verified file uploads inside imports/.
	return strings.Contains(name, ".tmp-") || (strings.HasPrefix(name, ".upload-") && strings.HasSuffix(name, ".tmp"))
}

func planStaleTempFiles(layout contracts.StorageLayout, cutoff time.Time) []reclaimableFile {
	dirs := []string{layout.Root, layout.TasksRoot(), layout.LogsRoot(), layout.BackupsRoot(), filepath.Join(layout.Root, "imports")}
	if strings.TrimSpace(layout.WarmConfigDir) != "" && filepath.Clean(layout.WarmConfigDir) != filepath.Clean(layout.Root) {
		dirs = append(dirs, layout.WarmConfigDir)
	}
	var reclaim []reclaimableFile
	seen := map[string]struct{}{}
	for _, dir := range dirs {
		cleanDir := filepath.Clean(dir)
		if _, dup := seen[cleanDir]; dup {
			continue
		}
		seen[cleanDir] = struct{}{}
		entries, err := os.ReadDir(cleanDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !isStaleTempFileName(entry.Name()) {
				continue
			}
			info, infoErr := entry.Info()
			if infoErr != nil || !info.ModTime().Before(cutoff) {
				continue
			}
			reclaim = append(reclaim, reclaimableFile{path: filepath.Join(cleanDir, entry.Name()), size: info.Size()})
		}
	}
	return reclaim
}

func planLegacyV1Backup(targetPath string, requireTarget bool) *reclaimableFile {
	backupPath := targetPath + ".v1.bak"
	info, err := os.Stat(backupPath)
	if err != nil || info.IsDir() {
		return nil
	}
	raw, readErr := os.ReadFile(targetPath)
	if readErr != nil {
		if os.IsNotExist(readErr) && !requireTarget {
			return &reclaimableFile{path: backupPath, size: info.Size()}
		}
		return nil
	}
	var envelope struct {
		SchemaVersion string `json:"schema_version"`
	}
	if _, err := jsoncompat.UnmarshalJSONCompat(raw, &envelope); err != nil {
		return nil
	}
	if envelope.SchemaVersion != contracts.ConfigSchemaVersion {
		return nil
	}
	return &reclaimableFile{path: backupPath, size: info.Size()}
}

func planExpiredRotatedLogs(logsDir string, cutoff time.Time) []reclaimableFile {
	entries, err := os.ReadDir(logsDir)
	if err != nil {
		return nil
	}
	var reclaim []reclaimableFile
	for _, entry := range entries {
		if entry.IsDir() || !isRotatedLogArchiveName(entry.Name()) {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil || !info.ModTime().Before(cutoff) {
			continue
		}
		reclaim = append(reclaim, reclaimableFile{path: filepath.Join(logsDir, entry.Name()), size: info.Size()})
	}
	return reclaim
}

func isRotatedLogArchiveName(name string) bool {
	if name == contracts.FileDebugLog || name == contracts.FileErrorLog || name == "bridge-debug.log" {
		return false
	}
	return (strings.HasPrefix(name, "cfip-log.") && (strings.HasSuffix(name, ".txt") || strings.HasSuffix(name, ".txt.gz"))) ||
		(strings.HasPrefix(name, "error-log.") && (strings.HasSuffix(name, ".txt") || strings.HasSuffix(name, ".txt.gz"))) ||
		(strings.HasPrefix(name, "bridge-debug.") && (strings.HasSuffix(name, ".log") || strings.HasSuffix(name, ".log.gz")))
}

func planFilesOlderThan(dir string, cutoff time.Time, recursive bool) []reclaimableFile {
	if !recursive {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		var reclaim []reclaimableFile
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			info, infoErr := entry.Info()
			if infoErr != nil || !info.ModTime().Before(cutoff) {
				continue
			}
			reclaim = append(reclaim, reclaimableFile{path: filepath.Join(dir, entry.Name()), size: info.Size()})
		}
		return reclaim
	}
	var reclaim []reclaimableFile
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		info, statErr := entry.Info()
		if statErr == nil && info.ModTime().Before(cutoff) {
			reclaim = append(reclaim, reclaimableFile{path: path, size: info.Size()})
		}
		return nil
	})
	return reclaim
}

func planBackupCleanup(backupsDir string, now time.Time, protectPath string, retentionDays, maxFiles int, maxTotalBytes int64) []reclaimableFile {
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		return nil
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
		reclaim    []reclaimableFile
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
		reclaim = append(reclaim, reclaimableFile{path: file.path, size: file.size})
	}
	return reclaim
}

func directorySize(dir string, recursive bool) int64 {
	if strings.TrimSpace(dir) == "" {
		return 0
	}
	if !recursive {
		var used int64
		if entries, err := os.ReadDir(dir); err == nil {
			for _, entry := range entries {
				if info, infoErr := entry.Info(); infoErr == nil && !entry.IsDir() {
					used += info.Size()
				}
			}
		}
		return used
	}
	var used int64
	_ = filepath.WalkDir(dir, func(_ string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if info, infoErr := entry.Info(); infoErr == nil {
			used += info.Size()
		}
		return nil
	})
	return used
}
