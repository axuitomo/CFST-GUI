// 输入组分享口令生成与导入。
import type { Ref } from "vue";
import { L } from "../lib/i18n";
import type { ColoFilterMode, SourceConfig, SourceProfileStore } from "../lib/bridge";
import type { SourceGroupIPMode } from "../lib/sources/groups";
import { localizeBuiltinSourceProfileName } from "../lib/sources/groups";
import { decodeSourceShareToken, encodeSourceShareToken } from "../lib/sources/shareToken";
import { copyTextToClipboard } from "../lib/app/clipboard";
import type { ToastTone } from "../lib/app/types";
import { requestPrompt } from "./useAppDialog";

export type SaveCurrentSourceProfile = (name: string, profileId?: string, profileSources?: unknown, setActive?: boolean, ipMode?: SourceGroupIPMode, coloFilter?: string, coloFilterMode?: ColoFilterMode | "") => Promise<boolean>;

export interface SourceProfileSharingContext {
  sourceProfiles: Ref<SourceProfileStore>;
  sourceGroupIPMode: Ref<SourceGroupIPMode>;
  sourceGroupColoFilter: Ref<string>;
  sourceGroupColoFilterMode: Ref<ColoFilterMode | "">;
  sourcePayloads: () => SourceConfig[];
  saveCurrentSourceProfile: SaveCurrentSourceProfile;
  showToast: (message: string, tone?: ToastTone) => void;
}

export function createSourceProfileSharing(ctx: SourceProfileSharingContext) {
  const { sourceProfiles, sourceGroupIPMode, sourceGroupColoFilter, sourceGroupColoFilterMode, showToast } = ctx;

  async function shareSourceProfile(profileId = "") {
    const targetId = profileId || sourceProfiles.value.active_profile_id;
    const isActive = !profileId || profileId === sourceProfiles.value.active_profile_id;
    const targetProfile = sourceProfiles.value.items.find((profile) => profile.id === targetId);
    const payloadSources: SourceConfig[] = isActive ? ctx.sourcePayloads() : (targetProfile?.sources || []).map((source) => ({ ...source }));
    if (payloadSources.length === 0) {
      showToast(L("当前输入组没有可分享的输入源", "No sources to share in this source group"), "error");
      return "";
    }
    const groupName = (targetProfile ? localizeBuiltinSourceProfileName(targetProfile.id, targetProfile.name) : "") || L("当前输入源", "Current Sources");
    const ipMode = isActive ? sourceGroupIPMode.value : targetProfile?.ip_mode || "";
    const coloFilter = isActive ? sourceGroupColoFilter.value : targetProfile?.colo_filter || "";
    const coloFilterMode = isActive ? sourceGroupColoFilterMode.value : targetProfile?.colo_filter_mode || "allow";
    try {
      const token = await encodeSourceShareToken({
        coloFilter,
        coloFilterMode,
        groupName,
        ipMode,
        sources: payloadSources,
      });
      const copied = await copyTextToClipboard(token);
      if (copied) {
        showToast(L("“{name}”分享口令已复制（{len} 字符）", 'Share token for "{name}" copied ({len} chars)', { name: groupName, len: token.length }), "success");
      } else {
        showToast(L("已生成分享口令，请在弹窗中复制", "Share token generated; copy it from the dialog"), "info");
      }
      await requestPrompt({
        cancelText: L("关闭", "Close"),
        confirmText: L("完成", "Done"),
        defaultValue: token,
        message: copied
          ? L("分享口令已生成并自动复制到剪贴板（{len} 字符），可直接粘贴发送给他人：", "Share token generated and copied to clipboard ({len} chars):", { len: token.length })
          : L("当前环境无法自动写入剪贴板，请复制下方无状态分享口令：", "Cannot access clipboard automatically. Copy the stateless share token below:"),
        title: L("分享输入组：{name}", "Share Source Group: {name}", { name: groupName }),
      });
      return token;
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("生成分享口令失败", "Failed to generate share token"), "error");
      return "";
    }
  }

  async function copyCurrentSourceProfile() {
    const active = sourceProfiles.value.items.find((profile) => profile.id === sourceProfiles.value.active_profile_id);
    const activeName = (active ? localizeBuiltinSourceProfileName(active.id, active.name) : "") || L("当前输入源", "Current Sources");
    await ctx.saveCurrentSourceProfile(
      L("{name} 副本", "{name} Copy", { name: activeName }),
      "",
      ctx.sourcePayloads().map((source) => ({ ...source })),
      true,
      sourceGroupIPMode.value,
    );
  }

  async function importSharedSourceGroup(rawToken: string) {
    try {
      const decoded = await decodeSourceShareToken(rawToken);
      const baseName = decoded.groupName || L("导入输入组", "Imported Group");
      const existingNames = new Set(sourceProfiles.value.items.map((item) => item.name.trim()));
      let uniqueName = baseName;
      if (existingNames.has(uniqueName)) {
        let suffix = 2;
        while (existingNames.has(`${baseName} (${suffix})`)) {
          suffix += 1;
        }
        uniqueName = `${baseName} (${suffix})`;
      }
      const saved = await ctx.saveCurrentSourceProfile(uniqueName, "", decoded.sources, true, decoded.ipMode, decoded.coloFilter, decoded.coloFilterMode);
      if (saved) {
        showToast(L("已导入输入组“{name}”并切换", 'Imported and switched to source group "{name}"', { name: uniqueName }), "success");
      }
      return saved;
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("导入分享口令失败", "Failed to import share token"), "error");
      return false;
    }
  }

  return {
    shareSourceProfile,
    copyCurrentSourceProfile,
    importSharedSourceGroup,
  };
}
