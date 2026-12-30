<script setup vapor lang="ts">
import { computed, onBeforeUnmount, ref } from "vue";
import IconPhArrowSquareOut from "~icons/ph/arrow-square-out";
import IconPhCaretDown from "~icons/ph/caret-down";
import IconPhChatCircleDotsFill from "~icons/ph/chat-circle-dots-fill";
import IconPhCheck from "~icons/ph/check";
import IconPhCopy from "~icons/ph/copy";
import IconPhFileText from "~icons/ph/file-text";
import IconPhFileTextFill from "~icons/ph/file-text-fill";
import IconPhInfoFill from "~icons/ph/info-fill";
import IconPhQuestion from "~icons/ph/question";
import IconPhScalesFill from "~icons/ph/scales-fill";
import IconPhStackFill from "~icons/ph/stack-fill";
import IconPhTelegramLogoFill from "~icons/ph/telegram-logo-fill";
import { openPath, type AppInfo } from "../../lib/bridge";
import { copyTextToClipboard } from "../../lib/app/clipboard";
import { L } from "../../lib/i18n";
import AboutLegalDialog from "./AboutLegalDialog.vue";
import { buildTechStackGroups, COMMUNITY_LINKS, formatPlatformLabel, LICENSE_METADATA, type LegalDocumentKind } from "./aboutMetadata";
import type { SettingsSectionController } from "./types";
import UiBadge from "../ui/UiBadge.vue";
import UiButton from "../ui/UiButton.vue";

const props = defineProps<{
  appInfo: AppInfo;
  sections: SettingsSectionController;
}>();

const copiedKey = ref<"" | "dm" | "tg">("");
const legalDialogOpen = ref(false);
const legalDialogKind = ref<LegalDocumentKind>("license");
let copyResetTimer: ReturnType<typeof setTimeout> | null = null;

const techStackGroups = computed(() => buildTechStackGroups());
const platformDisplay = computed(() => formatPlatformLabel(props.appInfo.platform));
const releasePageUrl = computed(() => props.appInfo.release_url?.trim() || COMMUNITY_LINKS.defaultReleaseUrl);

async function openExternalUrl(url: string) {
  try {
    await openPath(url);
  } catch {
    // Platform adapters report failures natively or no-op in restricted test environments.
  }
}

async function copyContactLink(key: "dm" | "tg", url: string) {
  const ok = await copyTextToClipboard(url);
  if (!ok) {
    return;
  }
  copiedKey.value = key;
  if (copyResetTimer) {
    clearTimeout(copyResetTimer);
  }
  copyResetTimer = setTimeout(() => {
    copiedKey.value = "";
  }, 2000);
}

function openLegalDialog(kind: LegalDocumentKind) {
  legalDialogKind.value = kind;
  legalDialogOpen.value = true;
}

onBeforeUnmount(() => {
  if (copyResetTimer) {
    clearTimeout(copyResetTimer);
  }
});
</script>

<template>
  <section class="settings-domain">
    <div class="settings-domain-header">
      <div class="settings-domain-title-wrap" :class="{ pinned: sections.pinnedHelpSection === 'about' }">
        <h3 class="settings-domain-title flex items-center">
          {{ L("关于", "About") }}
          <button type="button" class="settings-help-btn" :aria-label="L('查看说明', 'Show description')" @click="sections.toggleHelp('about')">
            <IconPhQuestion width="13" height="13" aria-hidden="true" />
          </button>
        </h3>
        <p class="settings-domain-copy">{{ L("查看社区联系入口、项目与第三方开源许可证，以及当前版本所使用的技术栈。", "View community contact channels, project and third-party licenses, and the tech stack used in this release.") }}</p>
      </div>
    </div>

    <div class="overflow-hidden rounded-card border border-line bg-surface shadow-sm">
      <details id="settings-section-about" :open="sections.isOpen('about')" class="border-b border-line last:border-b-0" @toggle="sections.syncOpen('about', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-surface-soft px-4 py-2.5 transition hover:bg-surface-hover sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <div class="min-w-0">
            <h3 class="flex items-center text-sm font-semibold text-ink sm:text-lg">
              <IconPhInfoFill class="mr-2 shrink-0 text-primary" width="20" height="20" aria-hidden="true" />
              {{ L("关于 CFST-GUI", "About CFST-GUI") }}
            </h3>
            <p class="mt-1 hidden truncate text-xs text-ink-muted sm:block">{{ L("版本 {version}", "Version {version}", { version: appInfo.current_version || "1.0" }) }} · {{ LICENSE_METADATA.spdxId }}</p>
          </div>
          <div class="flex shrink-0 items-center gap-3">
            <UiBadge tone="info">{{ LICENSE_METADATA.spdxId }}</UiBadge>
            <IconPhCaretDown class="text-ink-faint transition" :class="sections.isOpen('about') ? 'rotate-180' : ''" width="18" height="18" aria-hidden="true" />
          </div>
        </summary>

        <div v-if="sections.isMounted('about')" class="space-y-4 border-t border-line-subtle p-3 sm:p-4 lg:p-4">
          <div class="grid gap-3 md:grid-cols-2">
            <div class="flex flex-col justify-between gap-3 rounded-card border border-line bg-surface-soft p-4">
              <div class="min-w-0">
                <div class="flex items-center justify-between gap-2">
                  <p class="flex items-center text-sm font-semibold text-ink">
                    <IconPhTelegramLogoFill class="mr-2 shrink-0 text-primary" width="18" height="18" aria-hidden="true" />
                    {{ L("私信方式", "Direct Message") }}
                  </p>
                  <UiBadge tone="info">{{ L("Telegram 频道私信", "Channel DM") }}</UiBadge>
                </div>
                <p class="mt-2 text-xs text-ink-muted">{{ L("通过 Telegram 频道私信联系作者，适合问题反馈、功能建议与私密沟通。", "Reach the maintainer via Telegram channel direct messages for feedback or inquiries.") }}</p>
                <p class="mt-2 break-all font-mono text-xs text-ink-secondary">{{ COMMUNITY_LINKS.directMessageUrl }}</p>
              </div>
              <div class="flex flex-wrap gap-2">
                <UiButton variant="primary" size="sm" @click="openExternalUrl(COMMUNITY_LINKS.directMessageUrl)">
                  <IconPhArrowSquareOut width="15" height="15" aria-hidden="true" />
                  {{ L("打开私信", "Open DM") }}
                </UiButton>
                <UiButton variant="ghost" size="sm" @click="copyContactLink('dm', COMMUNITY_LINKS.directMessageUrl)">
                  <IconPhCheck v-if="copiedKey === 'dm'" width="15" height="15" aria-hidden="true" />
                  <IconPhCopy v-else width="15" height="15" aria-hidden="true" />
                  {{ copiedKey === "dm" ? L("已复制", "Copied") : L("复制链接", "Copy Link") }}
                </UiButton>
              </div>
            </div>

            <div class="flex flex-col justify-between gap-3 rounded-card border border-line bg-surface-soft p-4">
              <div class="min-w-0">
                <div class="flex items-center justify-between gap-2">
                  <p class="flex items-center text-sm font-semibold text-ink">
                    <IconPhChatCircleDotsFill class="mr-2 shrink-0 text-success" width="18" height="18" aria-hidden="true" />
                    {{ L("TG 群聊", "Telegram Group") }}
                  </p>
                  <UiBadge tone="info">@CFSTGUI</UiBadge>
                </div>
                <p class="mt-2 text-xs text-ink-muted">{{ L("加入 Telegram 交流群组，获取版本发布动态、测速策略与配置答疑。", "Join the Telegram group for release announcements, probe tips, and community support.") }}</p>
                <p class="mt-2 break-all font-mono text-xs text-ink-secondary">{{ COMMUNITY_LINKS.telegramGroupUrl }}</p>
              </div>
              <div class="flex flex-wrap gap-2">
                <UiButton variant="primary" size="sm" @click="openExternalUrl(COMMUNITY_LINKS.telegramGroupUrl)">
                  <IconPhArrowSquareOut width="15" height="15" aria-hidden="true" />
                  {{ L("加入群聊", "Join Group") }}
                </UiButton>
                <UiButton variant="ghost" size="sm" @click="copyContactLink('tg', COMMUNITY_LINKS.telegramGroupUrl)">
                  <IconPhCheck v-if="copiedKey === 'tg'" width="15" height="15" aria-hidden="true" />
                  <IconPhCopy v-else width="15" height="15" aria-hidden="true" />
                  {{ copiedKey === "tg" ? L("已复制", "Copied") : L("复制链接", "Copy Link") }}
                </UiButton>
              </div>
            </div>
          </div>

          <div class="grid gap-3 md:grid-cols-2">
            <div class="flex flex-col justify-between gap-3 rounded-card border border-line bg-surface p-4">
              <div class="min-w-0">
                <div class="flex items-center justify-between gap-2">
                  <p class="flex items-center text-sm font-semibold text-ink">
                    <IconPhScalesFill class="mr-2 shrink-0 text-warning" width="18" height="18" aria-hidden="true" />
                    {{ L("许可证", "License") }}
                  </p>
                  <UiBadge tone="info">{{ LICENSE_METADATA.spdxId }}</UiBadge>
                </div>
                <p class="mt-2 text-sm font-medium text-ink-secondary">{{ LICENSE_METADATA.title }}</p>
                <p class="mt-1 font-mono text-xs text-ink-muted">{{ LICENSE_METADATA.copyright }}</p>
                <p class="mt-2 text-xs text-ink-muted">{{ L("本项目以 GNU GPL v3.0 协议开源，随构建产物完整附带根目录 LICENSE 原文。", "Open-sourced under GNU GPL v3.0. The verbatim LICENSE file is bundled with every distribution.") }}</p>
              </div>
              <div>
                <UiButton variant="ghost" size="sm" @click="openLegalDialog('license')">
                  <IconPhFileText width="15" height="15" aria-hidden="true" />
                  {{ L("查看许可证全文", "View License Text") }}
                </UiButton>
              </div>
            </div>

            <div class="flex flex-col justify-between gap-3 rounded-card border border-line bg-surface p-4">
              <div class="min-w-0">
                <div class="flex items-center justify-between gap-2">
                  <p class="flex items-center text-sm font-semibold text-ink">
                    <IconPhFileTextFill class="mr-2 shrink-0 text-ink-secondary" width="18" height="18" aria-hidden="true" />
                    {{ L("第三方许可证", "Third-Party Licenses") }}
                  </p>
                  <UiBadge tone="info">THIRD-PARTY-NOTICES.md</UiBadge>
                </div>
                <p class="mt-2 text-xs text-ink-muted">{{ L("收录前端 npm 依赖、Tailwind CSS、移动端原生运行时、Go 模块依赖及上游源码的版权与许可证声明。", "Covers frontend npm packages, Tailwind CSS, mobile native runtimes, resolved Go modules, and upstream source notices.") }}</p>
              </div>
              <div>
                <UiButton variant="ghost" size="sm" @click="openLegalDialog('notices')">
                  <IconPhFileText width="15" height="15" aria-hidden="true" />
                  {{ L("查看第三方许可证", "View Third-Party Notices") }}
                </UiButton>
              </div>
            </div>
          </div>

          <div class="space-y-3 rounded-card border border-line bg-surface-soft p-4">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div class="min-w-0">
                <h4 class="flex items-center text-sm font-semibold text-ink">
                  <IconPhStackFill class="mr-2 shrink-0 text-primary" width="18" height="18" aria-hidden="true" />
                  {{ L("当前版本所使用的技术栈", "Tech Stack (Current Version)") }}
                </h4>
                <p class="mt-1 text-xs text-ink-muted">
                  {{ L("版本 {version} · 平台 {platform} · 安装模式 {mode}", "Version {version} · Platform {platform} · Install mode {mode}", { mode: appInfo.install_mode || "-", platform: platformDisplay, version: appInfo.current_version || "1.0" }) }}
                </p>
              </div>
              <UiButton variant="ghost" size="sm" @click="openExternalUrl(releasePageUrl)">
                <IconPhArrowSquareOut width="15" height="15" aria-hidden="true" />
                {{ L("GitHub 发行页", "GitHub Releases") }}
              </UiButton>
            </div>

            <div class="grid gap-3 md:grid-cols-2">
              <div v-for="group in techStackGroups" :key="group.id" class="rounded-card border border-line bg-surface p-3.5">
                <p class="text-xs font-semibold text-ink-secondary">{{ group.title }}</p>
                <ul class="mt-2.5 space-y-2">
                  <li v-for="item in group.items" :key="item.name" class="border-t border-line-subtle pt-2 first:border-t-0 first:pt-0">
                    <div class="flex flex-wrap items-baseline justify-between gap-2">
                      <span class="text-xs font-semibold text-ink">{{ item.name }}</span>
                      <span class="font-mono text-[11px] text-ink-muted">{{ item.version }}</span>
                    </div>
                    <p class="mt-0.5 text-[11px] text-ink-muted">{{ item.detail }}</p>
                  </li>
                </ul>
              </div>
            </div>
          </div>
        </div>
      </details>
    </div>

    <AboutLegalDialog :kind="legalDialogKind" :open="legalDialogOpen" @close="legalDialogOpen = false" />
  </section>
</template>
