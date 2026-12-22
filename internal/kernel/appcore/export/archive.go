package export

import (
	"encoding/json"
	"fmt"
	"maps"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/archivecore"
	configvalue "github.com/axuitomo/CFST-GUI/internal/kernel/domain/config"
)

type WebDAVConfig = archivecore.WebDAVConfig

const (
	ConfigArchiveEntryName      = archivecore.ConfigArchiveEntryName
	DefaultConfigArchiveName    = archivecore.DefaultConfigArchiveName
	DefaultWebDAVTimeoutSeconds = archivecore.DefaultWebDAVTimeoutSeconds
)

func PrepareEnvelopeForExport(snapshot map[string]any, sourceProfiles contracts.SourceProfileStore) (map[string]any, contracts.SourceProfileStore) {
	cleanProfiles := sources.CloneSourceProfileStore(sourceProfiles)
	sources.StripInactiveSourceContents(&cleanProfiles)
	cleanSnapshot := stripInactiveSnapshotSourceContents(snapshot)
	return cleanSnapshot, cleanProfiles
}

func stripInactiveSnapshotSourceContents(snapshot map[string]any) map[string]any {
	if len(snapshot) == 0 {
		return snapshot
	}
	raw, exists := snapshot["sources"]
	if !exists || raw == nil {
		return snapshot
	}
	parsed := sources.SourcesFromAny(raw)
	if len(parsed) == 0 {
		return snapshot
	}
	changed := sources.ClearInactiveSourceFields(parsed)
	if !changed {
		return snapshot
	}
	cloned := maps.Clone(snapshot)
	cloned["sources"] = parsed
	return cloned
}

func BuildConfigArchive(snapshot map[string]any, sourceProfiles contracts.SourceProfileStore, storage any, appVersion, schemaVersion string, exportedAt string) ([]byte, map[string]any, error) {
	cleanSnapshot, cleanProfiles := PrepareEnvelopeForExport(snapshot, sourceProfiles)
	body := map[string]any{
		"app_version":     appVersion,
		"config_snapshot": cleanSnapshot,
		"exported_at":     exportedAt,
		"schema_version":  schemaVersion,
		"source_profiles": cleanProfiles,
		"storage":         storage,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, nil, err
	}
	if len(raw) > archivecore.MaxConfigArchiveJSONBytes {
		return nil, nil, fmt.Errorf("configuration JSON exceeds %d bytes", archivecore.MaxConfigArchiveJSONBytes)
	}
	archive, err := archivecore.ZipSingleFile(ConfigArchiveEntryName, raw)
	if err != nil {
		return nil, nil, err
	}
	if len(archive) > archivecore.MaxConfigArchiveBytes {
		return nil, nil, fmt.Errorf("configuration archive exceeds %d bytes", archivecore.MaxConfigArchiveBytes)
	}
	return archive, body, nil
}

func ParseConfigArchive(raw []byte) (map[string]any, error) {
	return archivecore.ParseConfigArchive(raw)
}

func ArchivePayloadBytes(payload map[string]any) ([]byte, string, error) {
	return archivecore.ArchivePayloadBytes(payload)
}

func PreserveLocalExportTarget(snapshot map[string]any, current map[string]any) map[string]any {
	if len(snapshot) == 0 {
		return snapshot
	}
	exportConfig := configvalue.Map(snapshot["export"])
	currentExport := configvalue.Map(current["export"])
	exportConfig["target_dir"] = configvalue.String(configvalue.FirstNonNil(currentExport["target_dir"], currentExport["targetDir"]), "")
	exportConfig["target_uri"] = configvalue.String(configvalue.FirstNonNil(currentExport["target_uri"], currentExport["targetUri"]), "")
	snapshot["export"] = exportConfig
	return snapshot
}

func SourceProfilesForArchiveImport(body map[string]any, snapshot map[string]any, schemaVersion string, defaultSnapshot func() map[string]any, now string) contracts.SourceProfileStore {
	raw, ok := configvalue.FirstPresent(body, "source_profiles", "sourceProfiles")
	if !ok {
		return sources.NormalizeSourceProfileStoreForSave(sources.DefaultSourceProfileStoreFromSnapshot(snapshot, defaultSnapshot(), schemaVersion), schemaVersion, now, nil)
	}
	store := sources.SourceProfileStoreFromAny(raw)
	if len(store.Items) == 0 {
		store = sources.DefaultSourceProfileStoreFromSnapshot(snapshot, defaultSnapshot(), schemaVersion)
	}
	return sources.NormalizeSourceProfileStoreForSave(store, schemaVersion, now, nil)
}
