package appcore

import (
	"fmt"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

type SourceProfileSaveRequest struct {
	Name           string             `json:"name"`
	ProfileID      string             `json:"profile_id"`
	SetActive      *bool              `json:"set_active"`
	IPMode         *string            `json:"ip_mode"`
	ColoFilter     string             `json:"colo_filter"`
	ColoFilterMode string             `json:"colo_filter_mode"`
	Sources        []contracts.Source `json:"sources"`
}

type SourceProfileUpdateRequest struct {
	Name           string             `json:"name"`
	ProfileID      string             `json:"profile_id"`
	IPMode         *string            `json:"ip_mode"`
	ColoFilter     string             `json:"colo_filter"`
	ColoFilterMode string             `json:"colo_filter_mode"`
	Sources        []contracts.Source `json:"sources"`
}

type SourceProfileStoreSaveRequest struct {
	SourceProfiles contracts.SourceProfileStore `json:"source_profiles"`
	Store          contracts.SourceProfileStore `json:"store"`
}

type SourceProfileSelectRequest struct {
	ProfileID string `json:"profile_id"`
}

func (s *Service) readSourceProfiles() CommandResult {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	_, store, result := s.loadSourceProfileContext()
	if !result.OK {
		return result
	}
	return NewCommandResult("SOURCE_PROFILE_LOAD_OK", store, i18n.Text("输入组已加载。", "Source groups loaded."), true, nil, nil)
}

func (s *Service) readSourceProfilesWithConfig(snapshot map[string]any) CommandResult {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	store, result := s.loadSourceProfileStore(snapshot)
	if !result.OK {
		return result
	}
	return NewCommandResult("SOURCE_PROFILE_LOAD_OK", store, i18n.Text("输入组已加载。", "Source groups loaded."), true, nil, nil)
}

func (s *Service) LoadSourceProfiles() CommandResult {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	_, store, result := s.loadSourceProfileContext()
	if !result.OK {
		return result
	}
	if sources.EnsureDefaultSourceProfiles(&store, s.now().Format(time.RFC3339)) {
		if err := s.saveSourceProfiles(store); err != nil {
			return NewCommandResult("SOURCE_PROFILE_SAVE_FAILED", nil, err.Error(), false, nil, nil)
		}
	}
	return NewCommandResult("SOURCE_PROFILE_LOAD_OK", store, i18n.Text("输入组已加载。", "Source groups loaded."), true, nil, nil)
}

func (s *Service) loadSourceProfilesWithConfig(snapshot map[string]any) CommandResult {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	store, result := s.loadSourceProfileStore(snapshot)
	if !result.OK {
		return result
	}
	if sources.EnsureDefaultSourceProfiles(&store, s.now().Format(time.RFC3339)) {
		if err := s.saveSourceProfiles(store); err != nil {
			return NewCommandResult("SOURCE_PROFILE_SAVE_FAILED", nil, err.Error(), false, nil, nil)
		}
	}
	return NewCommandResult("SOURCE_PROFILE_LOAD_OK", store, i18n.Text("输入组已加载。", "Source groups loaded."), true, nil, nil)
}

func (s *Service) SaveSourceProfile(request SourceProfileSaveRequest) CommandResult {
	s.configMu.Lock()
	snapshot, store, result := s.loadSourceProfileContext()
	if !result.OK {
		s.configMu.Unlock()
		return result
	}
	previousStore := sources.CloneSourceProfileStore(store)
	now := s.now().Format(time.RFC3339)
	profileID := strings.TrimSpace(request.ProfileID)
	if profileID == "" {
		profileID = s.newSourceProfileID(0)
	}
	name := strings.TrimSpace(request.Name)
	if name == "" {
		name = i18n.Text("输入组", "Source Group")
	}
	if profileID != sources.DefaultSourceProfileID && sources.IsBlankSourceProfilePlaceholder(store, sources.DefaultSourceProfileID) {
		store.Items = []contracts.SourceProfileItem{}
	}
	mode := sources.RequestedSourceGroupIPMode(request.IPMode, store, profileID, request.Sources)
	profileSources := sources.SourcesWithGroupIPMode(request.Sources, mode)
	coloFilter, coloFilterMode := sources.RequestedSourceGroupColoFilter(request.ColoFilter, request.ColoFilterMode, store, profileID, request.Sources)
	profileSources = sources.SourcesWithGroupColoFilter(profileSources, coloFilter, coloFilterMode)
	updated := false
	for index := range store.Items {
		if store.Items[index].ID != profileID {
			continue
		}
		store.Items[index].Name = name
		store.Items[index].IPMode = mode
		store.Items[index].ColoFilter = coloFilter
		store.Items[index].ColoFilterMode = coloFilterMode
		store.Items[index].Sources = profileSources
		if strings.TrimSpace(store.Items[index].CreatedAt) == "" {
			store.Items[index].CreatedAt = now
		}
		store.Items[index].UpdatedAt = now
		updated = true
		break
	}
	if !updated {
		store.Items = append(store.Items, contracts.SourceProfileItem{
			CreatedAt:      now,
			ID:             profileID,
			Name:           name,
			IPMode:         mode,
			ColoFilter:     coloFilter,
			ColoFilterMode: coloFilterMode,
			Sources:        profileSources,
			UpdatedAt:      now,
		})
	}
	setActive := request.SetActive == nil || *request.SetActive
	if setActive {
		store.ActiveProfileID = profileID
	}
	if err := s.saveSourceProfiles(store); err != nil {
		s.configMu.Unlock()
		return NewCommandResult("SOURCE_PROFILE_SAVE_FAILED", nil, err.Error(), false, nil, nil)
	}
	var savedSnapshot map[string]any
	if setActive {
		sources.SetSnapshotSourceGroup(snapshot, profileSources, mode)
		var err error
		savedSnapshot, err = s.saveActiveSourceProfileConfigLocked(snapshot, previousStore)
		if err != nil {
			s.configMu.Unlock()
			return NewCommandResult("SOURCE_PROFILE_SAVE_FAILED", nil, err.Error(), false, nil, nil)
		}
	}
	s.configMu.Unlock()
	var warnings []string
	if setActive {
		warnings = s.finishActiveSourceProfileSave(savedSnapshot, map[string]any{}, "输入组已保存，但清理草稿失败：%v", "Source group saved, but failed to discard draft: %v")
	}
	return NewCommandResult("SOURCE_PROFILE_SAVE_OK", store, i18n.Text("输入组已保存。", "Source group saved."), true, nil, warnings)
}

func (s *Service) UpdateCurrentSourceProfile(request SourceProfileUpdateRequest) CommandResult {
	s.configMu.Lock()
	snapshot, store, result := s.loadSourceProfileContext()
	if !result.OK {
		s.configMu.Unlock()
		return result
	}
	previousStore := sources.CloneSourceProfileStore(store)
	profileSources := sources.CloneSources(request.Sources)
	if request.Sources == nil {
		profileSources = sources.SourcesFromAny(snapshot["sources"])
	}
	profileID := strings.TrimSpace(request.ProfileID)
	if profileID == "" {
		profileID = strings.TrimSpace(store.ActiveProfileID)
	}
	mode := sources.RequestedSourceGroupIPMode(request.IPMode, store, profileID, profileSources)
	profileSources = sources.SourcesWithGroupIPMode(profileSources, mode)
	coloFilter, coloFilterMode := sources.RequestedSourceGroupColoFilter(request.ColoFilter, request.ColoFilterMode, store, profileID, profileSources)
	profileSources = sources.SourcesWithGroupColoFilter(profileSources, coloFilter, coloFilterMode)
	if profileID == "" || profileID == sources.DefaultSourceProfileID {
		profileID = s.newSourceProfileID(0)
	}
	if sources.IsBlankSourceProfilePlaceholder(store, sources.DefaultSourceProfileID) {
		store.Items = []contracts.SourceProfileItem{}
	}
	now := s.now().Format(time.RFC3339)
	name := strings.TrimSpace(request.Name)
	updated := false
	for index := range store.Items {
		if store.Items[index].ID != profileID {
			continue
		}
		if name != "" {
			store.Items[index].Name = name
		}
		if strings.TrimSpace(store.Items[index].Name) == "" {
			store.Items[index].Name = i18n.Text("当前输入源", "Current Sources")
		}
		store.Items[index].IPMode = mode
		store.Items[index].ColoFilter = coloFilter
		store.Items[index].ColoFilterMode = coloFilterMode
		store.Items[index].Sources = profileSources
		if strings.TrimSpace(store.Items[index].CreatedAt) == "" {
			store.Items[index].CreatedAt = now
		}
		store.Items[index].UpdatedAt = now
		updated = true
		break
	}
	if !updated {
		if name == "" {
			name = i18n.Text("当前输入源", "Current Sources")
		}
		store.Items = append(store.Items, contracts.SourceProfileItem{
			CreatedAt:      now,
			ID:             profileID,
			Name:           name,
			IPMode:         mode,
			ColoFilter:     coloFilter,
			ColoFilterMode: coloFilterMode,
			Sources:        profileSources,
			UpdatedAt:      now,
		})
	}
	store.ActiveProfileID = profileID
	if err := s.saveSourceProfiles(store); err != nil {
		s.configMu.Unlock()
		return NewCommandResult("SOURCE_PROFILE_SAVE_FAILED", nil, err.Error(), false, nil, nil)
	}
	sources.SetSnapshotSourceGroup(snapshot, profileSources, mode)
	savedSnapshot, err := s.saveActiveSourceProfileConfigLocked(snapshot, previousStore)
	if err != nil {
		s.configMu.Unlock()
		return NewCommandResult("SOURCE_PROFILE_SAVE_FAILED", nil, err.Error(), false, nil, nil)
	}
	s.configMu.Unlock()
	data := map[string]any{
		"config_snapshot": savedSnapshot,
		"source_profiles": store,
		"sources":         profileSources,
	}
	warnings := s.finishActiveSourceProfileSave(savedSnapshot, data, "当前输入组已更新，但清理草稿失败：%v", "Current source group updated, but failed to discard draft: %v")
	return NewCommandResult("SOURCE_PROFILE_UPDATE_OK", data, i18n.Text("当前输入组已更新并保存。", "Current source group updated and saved."), true, nil, warnings)
}

func (s *Service) SaveSourceProfileStore(request SourceProfileStoreSaveRequest) CommandResult {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	store := request.SourceProfiles
	if len(store.Items) == 0 && len(request.Store.Items) > 0 {
		store = request.Store
	}
	if len(store.Items) == 0 {
		store = sources.BlankSourceProfileStore(s.now().Format(time.RFC3339), sources.DefaultSourceProfilesSchemaVersion)
	}
	store = sources.NormalizeSourceProfileStoreForSave(store, sources.DefaultSourceProfilesSchemaVersion, s.now().Format(time.RFC3339), s.newSourceProfileID)
	if err := s.saveSourceProfiles(store); err != nil {
		return NewCommandResult("SOURCE_PROFILE_STORE_SAVE_FAILED", nil, err.Error(), false, nil, nil)
	}
	return NewCommandResult("SOURCE_PROFILE_STORE_SAVE_OK", store, i18n.Text("输入组列表已恢复。", "Source group list restored."), true, nil, nil)
}

func (s *Service) SwitchSourceProfile(request SourceProfileSelectRequest) CommandResult {
	profileID := strings.TrimSpace(request.ProfileID)
	if profileID == "" {
		return NewCommandResult("SOURCE_PROFILE_INVALID", nil, i18n.Text("缺少 profile_id。", "Missing profile_id."), false, nil, nil)
	}
	s.configMu.Lock()
	snapshot, store, result := s.loadSourceProfileContext()
	if !result.OK {
		s.configMu.Unlock()
		return result
	}
	for _, item := range store.Items {
		if item.ID != profileID {
			continue
		}
		previousStore := sources.CloneSourceProfileStore(store)
		store.ActiveProfileID = profileID
		if err := s.saveSourceProfiles(store); err != nil {
			s.configMu.Unlock()
			return NewCommandResult("SOURCE_PROFILE_SAVE_FAILED", nil, err.Error(), false, nil, nil)
		}
		profileSources := sources.SourcesWithGroupColoFilter(sources.SourcesWithGroupIPMode(item.Sources, item.IPMode), item.ColoFilter, item.ColoFilterMode)
		sources.SetSnapshotSourceGroup(snapshot, profileSources, item.IPMode)
		savedSnapshot, err := s.saveActiveSourceProfileConfigLocked(snapshot, previousStore)
		if err != nil {
			s.configMu.Unlock()
			return NewCommandResult("SOURCE_PROFILE_SWITCH_FAILED", nil, err.Error(), false, nil, nil)
		}
		s.configMu.Unlock()
		data := map[string]any{
			"config_snapshot": savedSnapshot,
			"source_profiles": store,
			"sources":         profileSources,
		}
		warnings := s.finishActiveSourceProfileSave(savedSnapshot, data, "输入组已切换，但清理草稿失败：%v", "Source group switched, but failed to discard draft: %v")
		return NewCommandResult("SOURCE_PROFILE_SWITCH_OK", data, i18n.Text("输入组已切换。", "Source group switched."), true, nil, warnings)
	}
	s.configMu.Unlock()
	return NewCommandResult("SOURCE_PROFILE_NOT_FOUND", nil, i18n.Text("未找到输入组。", "Source group not found."), false, nil, nil)
}

func (s *Service) DeleteSourceProfile(request SourceProfileSelectRequest) CommandResult {
	profileID := strings.TrimSpace(request.ProfileID)
	if profileID == "" {
		return NewCommandResult("SOURCE_PROFILE_INVALID", nil, i18n.Text("缺少 profile_id。", "Missing profile_id."), false, nil, nil)
	}
	s.configMu.Lock()
	snapshot, store, result := s.loadSourceProfileContext()
	if !result.OK {
		s.configMu.Unlock()
		return result
	}
	previousStore := sources.CloneSourceProfileStore(store)
	deletedActive := store.ActiveProfileID == profileID
	items := make([]contracts.SourceProfileItem, 0, len(store.Items))
	deleted := false
	for _, item := range store.Items {
		if item.ID == profileID {
			deleted = true
			continue
		}
		items = append(items, item)
	}
	if !deleted {
		s.configMu.Unlock()
		return NewCommandResult("SOURCE_PROFILE_NOT_FOUND", nil, i18n.Text("未找到输入组。", "Source group not found."), false, nil, nil)
	}
	store.Items = items
	if len(store.Items) == 0 {
		store = sources.BlankSourceProfileStore(s.now().Format(time.RFC3339), sources.DefaultSourceProfilesSchemaVersion)
	} else if deletedActive {
		store.ActiveProfileID = store.Items[0].ID
	}
	if err := s.saveSourceProfiles(store); err != nil {
		s.configMu.Unlock()
		return NewCommandResult("SOURCE_PROFILE_DELETE_FAILED", nil, err.Error(), false, nil, nil)
	}
	var savedSnapshot map[string]any
	if deletedActive {
		sources.SetSnapshotSourceGroup(snapshot, sources.ActiveSourceProfileSources(store), sources.ActiveSourceProfileIPMode(store))
		var err error
		savedSnapshot, err = s.saveActiveSourceProfileConfigLocked(snapshot, previousStore)
		if err != nil {
			s.configMu.Unlock()
			return NewCommandResult("SOURCE_PROFILE_DELETE_FAILED", nil, err.Error(), false, nil, nil)
		}
	}
	s.configMu.Unlock()
	var warnings []string
	if deletedActive {
		warnings = s.finishActiveSourceProfileSave(savedSnapshot, map[string]any{}, "输入组已删除，但清理草稿失败：%v", "Source group deleted, but failed to discard draft: %v")
	}
	return NewCommandResult("SOURCE_PROFILE_DELETE_OK", store, i18n.Text("输入组已删除。", "Source group deleted."), true, nil, warnings)
}

func (s *Service) saveActiveSourceProfileConfigLocked(snapshot map[string]any, previousStore contracts.SourceProfileStore) (map[string]any, error) {
	savedSnapshot, err := s.saveConfigLocked(snapshot)
	if err != nil {
		if rollbackErr := s.saveSourceProfiles(previousStore); rollbackErr != nil {
			err = fmt.Errorf("%w; source profile rollback failed: %v", err, rollbackErr)
		}
		return nil, err
	}
	return savedSnapshot, nil
}

func (s *Service) finishActiveSourceProfileSave(savedSnapshot, data map[string]any, draftErrZH, draftErrEN string) []string {
	var warnings []string
	if err := s.DiscardDraft(); err != nil {
		warnings = append(warnings, i18n.Textf(draftErrZH, draftErrEN, err))
	}
	return s.finishConfigSaved(savedSnapshot, data, warnings)
}

func (s *Service) loadSourceProfileContext() (map[string]any, contracts.SourceProfileStore, CommandResult) {
	config, err := s.LoadConfig()
	if err != nil {
		return nil, contracts.SourceProfileStore{}, NewCommandResult("SOURCE_PROFILE_LOAD_FAILED", nil, err.Error(), false, nil, nil)
	}
	store, result := s.loadSourceProfileStore(config.Snapshot)
	if !result.OK {
		return nil, contracts.SourceProfileStore{}, result
	}
	return config.Snapshot, store, CommandResult{OK: true}
}

func (s *Service) loadSourceProfileStore(snapshot map[string]any) (contracts.SourceProfileStore, CommandResult) {
	store, err := sources.LoadSourceProfileStore(s.StorageLayout().SourceProfilesPath(), sources.DefaultSourceProfilesSchemaVersion)
	if err != nil {
		return contracts.SourceProfileStore{}, NewCommandResult("SOURCE_PROFILE_LOAD_FAILED", nil, err.Error(), false, nil, nil)
	}
	if len(store.Items) == 0 {
		store = sources.DefaultSourceProfileStoreFromSnapshot(snapshot, nil, sources.DefaultSourceProfilesSchemaVersion)
	} else if strings.TrimSpace(store.ActiveProfileID) == "" {
		store.ActiveProfileID = store.Items[0].ID
	}
	return store, CommandResult{OK: true}
}

func (s *Service) saveSourceProfiles(store contracts.SourceProfileStore) error {
	return sources.SaveSourceProfileStoreAt(
		s.StorageLayout().SourceProfilesPath(),
		store,
		sources.DefaultSourceProfilesSchemaVersion,
		s.now(),
	)
}

func (s *Service) newSourceProfileID(index int) string {
	return fmt.Sprintf("source-profile-%d", s.now().UnixNano()+int64(index))
}
