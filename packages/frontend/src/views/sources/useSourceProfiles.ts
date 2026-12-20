import { ref } from "vue";
import { requestPrompt } from "../../composables/useAppDialog";
import { L } from "../../lib/i18n";
import { localizeBuiltinSourceProfileName } from "../../lib/sources/groups";
import type { SourceProfileItem, SourceProfileStore } from "./types";

type SourceProfilesEmit = {
  (event: "copy-current-source-profile"): void;
  (event: "import-source-share", token: string): void;
  (event: "save-source-profile", name: string, profileId?: string, sources?: SourceProfileItem["sources"], setActive?: boolean, ipMode?: SourceProfileItem["ip_mode"], coloFilter?: string, coloFilterMode?: SourceProfileItem["colo_filter_mode"]): void;
  (event: "update-current-source-profile"): void;
};

export function useSourceProfiles(props: { sourceProfiles: SourceProfileStore }, emit: SourceProfilesEmit) {
  const sourceProfileNameDraft = ref("");

  function isActiveSourceProfile(profile: SourceProfileItem) {
    return profile.id === props.sourceProfiles.active_profile_id;
  }

  function sourceProfileDisplayName(profile: SourceProfileItem) {
    return localizeBuiltinSourceProfileName(profile.id, profile.name);
  }

  async function promptImportSourceShare() {
    const entered = await requestPrompt({
      cancelText: L("取消", "Cancel"),
      confirmText: L("导入并新建", "Import & Create"),
      defaultValue: "",
      message: L("粘贴无状态输入源分享口令（CFST1:...），导入后将新建输入组并切换为当前组。", "Paste a stateless source share token (CFST1:...) to create and switch to a new source group."),
      placeholder: "CFST1:...",
      title: L("导入输入组分享口令", "Import Source Group Share Token"),
    });
    const token = entered?.trim();
    if (!token) {
      return;
    }
    emit("import-source-share", token);
  }

  async function renameSourceProfile(profile: SourceProfileItem) {
    const currentName = sourceProfileDisplayName(profile);
    const entered = await requestPrompt({
      cancelText: L("取消", "Cancel"),
      confirmText: L("保存名称", "Save Name"),
      defaultValue: currentName,
      placeholder: L("输入组名称", "Group name"),
      title: L("重命名输入组", "Rename Source Group"),
    });
    const nextName = entered?.trim();
    if (!nextName || nextName === currentName) {
      return;
    }
    if (isActiveSourceProfile(profile)) {
      emit("save-source-profile", nextName, profile.id, undefined, true);
      return;
    }
    emit("save-source-profile", nextName, profile.id, profile.sources, false, profile.ip_mode, profile.colo_filter, profile.colo_filter_mode);
  }

  function duplicateSourceProfile(profile: SourceProfileItem) {
    if (isActiveSourceProfile(profile)) {
      emit("copy-current-source-profile");
      return;
    }
    emit("save-source-profile", L("{name} 副本", "{name} Copy", { name: sourceProfileDisplayName(profile) }), "", profile.sources, true, profile.ip_mode, profile.colo_filter, profile.colo_filter_mode);
  }

  function createBlankSourceProfile() {
    emit("save-source-profile", sourceProfileNameDraft.value, "", [], true, "traverse", "", "allow");
  }

  function updateActiveSourceProfile() {
    emit("update-current-source-profile");
  }

  function setSourceProfileNameDraft(value: string) {
    sourceProfileNameDraft.value = value;
  }

  return {
    createBlankSourceProfile,
    duplicateSourceProfile,
    promptImportSourceShare,
    renameSourceProfile,
    setSourceProfileNameDraft,
    sourceProfileNameDraft,
    updateActiveSourceProfile,
  };
}
