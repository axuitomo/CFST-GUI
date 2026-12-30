<script setup vapor lang="ts">
import { computed } from "vue";
import IconPhArrowsClockwise from "~icons/ph/arrows-clockwise";
import IconPhBroadcast from "~icons/ph/broadcast";
import IconPhBroadcastFill from "~icons/ph/broadcast-fill";
import IconPhBuildings from "~icons/ph/buildings";
import IconPhCaretDown from "~icons/ph/caret-down";
import IconPhChatCircleText from "~icons/ph/chat-circle-text";
import IconPhEnvelopeSimple from "~icons/ph/envelope-simple";
import IconPhLink from "~icons/ph/link";
import IconPhQuestion from "~icons/ph/question";
import IconPhTelegramLogoFill from "~icons/ph/telegram-logo-fill";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { readNumberInput } from "../../lib/app/valueCoerce";
import { L } from "../../lib/i18n";
import { telegramRecipientModeText, type SettingsSectionController } from "./types";
import UiBadge from "../ui/UiBadge.vue";
import UiButton from "../ui/UiButton.vue";

const props = defineProps<{
  loading: boolean;
  sections: SettingsSectionController;
  settings: SettingsForm;
  telegramTesting: boolean;
}>();

defineEmits<{
  (event: "test-telegram-notification"): void;
}>();

const telegramChannelStatusLabel = computed(() => (props.settings.telegramNotificationEnabled ? L("已启用", "Enabled") : L("未启用", "Disabled")));
const telegramUploadRecipientModeLabel = computed(() => L("上传目标 {mode}", "Target: {mode}", { mode: telegramRecipientModeText(props.settings.telegramUploadRecipientMode) }));
const telegramTopNLabel = computed(() => (props.settings.telegramIncludeTopN ? L("Top {count} {mode}", "Top {count} {mode}", { count: props.settings.telegramTopN || 5, mode: telegramRecipientModeText(props.settings.telegramTopNRecipientMode) }) : L("未推送 Top N 列表", "Top N list disabled")));
</script>

<template>
  <section class="settings-domain">
    <div class="settings-domain-header">
      <div class="settings-domain-title-wrap" :class="{ pinned: sections.pinnedHelpSection === 'notify' }">
        <h3 class="settings-domain-title flex items-center">
          {{ L("通知配置", "Notifications") }}
          <button type="button" class="settings-help-btn" :aria-label="L('查看说明', 'Show description')" @click="sections.toggleHelp('notify')">
            <IconPhQuestion width="13" height="13" aria-hidden="true" />
          </button>
        </h3>
        <p class="settings-domain-copy">
          {{ L("Telegram、Webhook 和邮件可报告手动推送、测速后自动上传及定时任务的上传结论（含成功、半成功、部分成功、跳过、失败、熔断/终止）；也可提示任务失败。", "Telegram, Webhook, and Email report upload outcomes (Succeeded, Partial Success, Partially Succeeded, Skipped, Failed, Aborted) and task failures.") }}
        </p>
      </div>
    </div>
    <div class="overflow-hidden rounded-card border border-line bg-surface shadow-sm">
      <details id="settings-section-telegram" :open="sections.isOpen('telegram')" class="border-b border-line last:border-b-0" @toggle="sections.syncOpen('telegram', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-surface-soft px-4 py-2.5 transition hover:bg-surface-hover sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-ink sm:text-lg">
            <IconPhTelegramLogoFill class="mr-2 shrink-0 text-primary" width="20" height="20" aria-hidden="true" />
            Telegram
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <UiBadge tone="info">{{ telegramChannelStatusLabel }}</UiBadge>
            <UiBadge tone="info">{{ telegramUploadRecipientModeLabel }}</UiBadge>
            <IconPhCaretDown class="text-ink-faint transition" :class="sections.isOpen('telegram') ? 'rotate-180' : ''" width="18" height="18" aria-hidden="true" />
          </div>
        </summary>
        <div v-if="sections.isMounted('telegram')" class="border-t border-line-subtle">
          <div class="space-y-4 p-3 sm:p-4 lg:p-4">
            <label class="flex items-start gap-3">
              <input v-model="settings.telegramNotificationEnabled" type="checkbox" class="mt-1 h-4 w-4 rounded border-line-strong text-primary focus:ring-primary" />
              <span class="min-w-0">
                <span class="block text-sm font-medium text-ink-secondary">{{ L("Telegram 上传通知", "Telegram Upload Notifications") }}</span>
                <span class="mt-1 block text-xs text-ink-muted">{{ L("默认推送上传结论。", "Sends upload summary by default.") }}</span>
              </span>
            </label>

            <div class="grid gap-4 border-t border-line-subtle pt-4 lg:grid-cols-2 lg:gap-6">
              <div class="space-y-3">
                <h4 class="text-sm font-semibold text-ink-secondary">{{ L("基础连接", "Connection") }}</h4>
                <label class="block min-w-0">
                  <span class="ui-label">Bot Token</span>
                  <input v-model="settings.telegramBotToken" type="password" class="ui-field font-mono" autocomplete="off" />
                </label>
                <label class="block min-w-0">
                  <span class="ui-label">{{ L("API 地址（可选）", "API Base URL (Optional)") }}</span>
                  <input v-model="settings.telegramAPIBaseURL" class="ui-field font-mono" autocomplete="off" placeholder="https://api.telegram.org" />
                  <span class="mt-2 block text-xs text-ink-muted">{{ L("留空使用官方地址；可填自建反代或 Bot API 网关，省略协议头时按 https 处理。", "Leave blank for official API; supports custom reverse proxies or Bot API gateways.") }}</span>
                </label>
                <div class="grid gap-3 sm:grid-cols-2">
                  <label class="block min-w-0">
                    <span class="ui-label">{{ L("群组/频道 Chat ID", "Group/Channel Chat ID") }}</span>
                    <input v-model="settings.telegramChatId" class="ui-field font-mono" autocomplete="off" />
                  </label>
                  <label class="block min-w-0">
                    <span class="ui-label">{{ L("个人 Chat ID", "Personal Chat ID") }}</span>
                    <input v-model="settings.telegramPersonalChatId" class="ui-field font-mono" autocomplete="off" />
                  </label>
                </div>
              </div>

              <div class="space-y-4 border-t border-line-subtle pt-4 lg:border-t-0 lg:border-l lg:pt-0 lg:pl-6">
                <div class="space-y-3">
                  <h4 class="text-sm font-semibold text-ink-secondary">{{ L("上传结论", "Upload Summary") }}</h4>
                  <label class="block min-w-0">
                    <span class="ui-label">{{ L("上传目标模式", "Recipient Mode") }}</span>
                    <select v-model="settings.telegramUploadRecipientMode" class="ui-field">
                      <option value="chat">{{ L("群组/频道", "Group/Channel") }}</option>
                      <option value="personal">{{ L("仅个人", "Personal Only") }}</option>
                      <option value="both">{{ L("个人+群组/频道", "Personal + Group/Channel") }}</option>
                    </select>
                  </label>
                </div>

                <div class="space-y-3 border-t border-line-subtle pt-4">
                  <div class="flex flex-wrap items-center justify-between gap-2">
                    <h4 class="text-sm font-semibold text-ink-secondary">{{ L("Top N 列表", "Top N List") }}</h4>
                    <UiBadge v-if="settings.telegramIncludeTopN" tone="info">{{ telegramTopNLabel }}</UiBadge>
                  </div>
                  <label class="flex items-start gap-3">
                    <input v-model="settings.telegramIncludeTopN" type="checkbox" class="mt-1 h-4 w-4 rounded border-line-strong text-primary focus:ring-primary" />
                    <span class="min-w-0">
                      <span class="block text-sm font-medium text-ink-secondary">{{ L("推送 Top N 列表", "Include Top N List") }}</span>
                      <span class="text-xs text-ink-muted">{{ L("使用上传筛选后的结果。", "Uses upload-filtered results.") }}</span>
                    </span>
                  </label>
                  <div v-if="settings.telegramIncludeTopN" class="grid gap-3 sm:grid-cols-2">
                    <label class="block min-w-0">
                      <span class="ui-label">{{ L("Top N 数量", "Top N Count") }}</span>
                      <input :value="settings.telegramTopN" min="1" max="50" type="number" class="ui-field" @input="settings.telegramTopN = readNumberInput($event, settings.telegramTopN)" />
                    </label>
                    <label class="block min-w-0">
                      <span class="ui-label">{{ L("Top N 目标模式", "Top N Recipient Mode") }}</span>
                      <select v-model="settings.telegramTopNRecipientMode" class="ui-field">
                        <option value="chat">{{ L("群组/频道", "Group/Channel") }}</option>
                        <option value="personal">{{ L("仅个人", "Personal Only") }}</option>
                        <option value="both">{{ L("个人+群组/频道", "Personal + Group/Channel") }}</option>
                      </select>
                    </label>
                  </div>
                  <p v-else class="text-xs text-ink-muted">{{ L("未推送 Top N 列表", "Top N list disabled") }}</p>
                </div>
              </div>
            </div>

            <div class="flex flex-col gap-3 border-t border-line-subtle pt-4 sm:flex-row sm:items-center sm:justify-between">
              <p class="min-w-0 flex-1 text-xs text-ink-muted">{{ L("手动推送、测速后自动上传和定时任务自动上传共用此渠道。", "Shared across manual push, auto-push after probe, and scheduled runs.") }}</p>
              <UiButton variant="secondary" class="w-full shrink-0 sm:w-auto" :disabled="loading || telegramTesting" @click="$emit('test-telegram-notification')">
                <IconPhArrowsClockwise width="18" height="18" aria-hidden="true" />
                {{ telegramTesting ? L("测试中", "Testing") : L("测试 Telegram", "Test Telegram") }}
              </UiButton>
            </div>
          </div>
        </div>
      </details>

      <details id="settings-section-webhook" :open="sections.isOpen('webhook')" class="border-b border-line last:border-b-0" @toggle="sections.syncOpen('webhook', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-surface-soft px-4 py-2.5 transition hover:bg-surface-hover sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-ink sm:text-lg">
            <IconPhBroadcastFill class="mr-2 shrink-0 text-primary" width="20" height="20" aria-hidden="true" />
            {{ L("其他通知 Webhook", "Webhooks & Email") }}
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <UiBadge tone="info">{{ settings.webhookEnabled ? L("已启用", "Enabled") : L("未启用", "Disabled") }}</UiBadge>
            <IconPhCaretDown class="text-ink-faint transition" :class="sections.isOpen('webhook') ? 'rotate-180' : ''" width="18" height="18" aria-hidden="true" />
          </div>
        </summary>
        <div v-if="sections.isMounted('webhook')" class="border-t border-line-subtle">
          <div class="space-y-4 p-3 sm:p-4 lg:p-4">
            <label class="flex items-start gap-3 rounded-card border border-line bg-surface-soft p-4">
              <input v-model="settings.webhookEnabled" type="checkbox" class="mt-1 h-4 w-4 rounded border-line-strong text-primary focus:ring-primary" />
              <span class="min-w-0">
                <span class="block text-sm font-medium text-ink-secondary">{{ L("启用其他通知 Webhook", "Enable Webhook Notifications") }}</span>
                <span class="mt-1 block text-xs text-ink-muted">{{ L("可同时发送到通用地址、钉钉和企业微信。", "Sends simultaneously to custom webhooks, DingTalk, and WeCom.") }}</span>
              </span>
            </label>

            <div class="rounded-card border border-line bg-surface p-4">
              <div class="mb-3 flex items-center gap-2">
                <IconPhLink class="text-primary" width="18" height="18" aria-hidden="true" />
                <h4 class="text-sm font-semibold text-ink-secondary">{{ L("通用 Webhook", "Custom Webhooks") }}</h4>
              </div>
              <div class="grid gap-4 lg:grid-cols-2">
                <label class="block min-w-0">
                  <span class="ui-label">{{ L("Webhook 地址", "Webhook URLs") }}</span>
                  <textarea v-model="settings.webhookURLs" rows="3" class="ui-field font-mono" placeholder="https://example.com/webhook"></textarea>
                  <span class="mt-2 block text-xs text-ink-muted">{{ L("每行一个地址，可配置多个接收端。", "One URL per line.") }}</span>
                </label>
                <label class="block min-w-0">
                  <span class="ui-label">{{ L("自定义请求头（JSON）", "Custom Headers (JSON)") }}</span>
                  <textarea v-model="settings.webhookHeadersJSON" rows="3" class="ui-field font-mono" placeholder='{"Authorization":"Bearer ..."}'></textarea>
                  <span class="mt-2 block text-xs text-ink-muted">{{ L("可选；填写合法 JSON 对象，例如鉴权 Header。", "Optional valid JSON object, e.g., Authorization headers.") }}</span>
                </label>
              </div>
            </div>

            <div class="grid gap-4 lg:grid-cols-2">
              <div class="rounded-card border border-line bg-surface p-4">
                <div class="mb-3 flex items-center gap-2">
                  <IconPhBroadcast class="text-info" width="18" height="18" aria-hidden="true" />
                  <h4 class="text-sm font-semibold text-ink-secondary">{{ L("钉钉机器人", "DingTalk Bot") }}</h4>
                </div>
                <div class="space-y-3">
                  <label class="block min-w-0">
                    <span class="ui-label">{{ L("机器人地址", "Webhook URL") }}</span>
                    <input v-model="settings.webhookDingTalkURL" class="ui-field font-mono" autocomplete="off" placeholder="https://oapi.dingtalk.com/robot/send?..." />
                  </label>
                  <label class="block min-w-0">
                    <span class="ui-label">{{ L("加签密钥（可选）", "Signing Secret (Optional)") }}</span>
                    <input v-model="settings.webhookDingTalkSecret" type="password" class="ui-field font-mono" autocomplete="off" />
                  </label>
                </div>
              </div>
              <div class="flex flex-col rounded-card border border-line bg-surface p-4">
                <div class="mb-3 flex items-center gap-2">
                  <IconPhChatCircleText class="text-success" width="18" height="18" aria-hidden="true" />
                  <h4 class="text-sm font-semibold text-ink-secondary">{{ L("企业微信机器人", "WeCom Bot") }}</h4>
                </div>
                <label class="flex min-w-0 flex-1 flex-col">
                  <span class="ui-label">{{ L("机器人地址", "Webhook URLs") }}</span>
                  <textarea v-model="settings.webhookWeComURLs" rows="4" class="ui-field flex-1 font-mono" placeholder="https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=..."></textarea>
                  <span class="mt-2 block text-xs text-ink-muted">{{ L("每行一个地址。", "One URL per line.") }}</span>
                </label>
              </div>
            </div>

            <div class="rounded-card border border-line bg-surface p-4">
              <div class="mb-3 flex items-center gap-2">
                <IconPhBuildings class="text-success" width="18" height="18" aria-hidden="true" />
                <h4 class="text-sm font-semibold text-ink-secondary">{{ L("企业微信应用消息", "WeCom App Message") }}</h4>
                <span class="text-xs text-ink-muted">{{ L("手机号目标", "Mobile Targets") }}</span>
              </div>
              <div class="grid gap-4 sm:grid-cols-2">
                <label class="block min-w-0"><span class="ui-label">{{ L("企业 ID", "Corp ID") }}</span><input v-model="settings.webhookWeComCorpID" class="ui-field" /></label>
                <label class="block min-w-0"><span class="ui-label">{{ L("应用 AgentID", "Agent ID") }}</span><input v-model="settings.webhookWeComAgentID" class="ui-field" /></label>
                <label class="block min-w-0"><span class="ui-label">{{ L("应用 Secret", "App Secret") }}</span><input v-model="settings.webhookWeComSecret" type="password" class="ui-field" /></label>
                <label class="block min-w-0"><span class="ui-label">{{ L("手机号", "Mobile Numbers") }}</span><input v-model="settings.webhookWeComMobiles" class="ui-field" :placeholder="L('每行一个手机号', 'One mobile number per line')" /></label>
              </div>
            </div>

            <div class="rounded-card border border-line bg-surface p-4">
              <div class="mb-3 flex items-center gap-2">
                <IconPhEnvelopeSimple class="text-warning" width="18" height="18" aria-hidden="true" />
                <h4 class="text-sm font-semibold text-ink-secondary">{{ L("邮件通知", "Email Notifications") }}</h4>
              </div>
              <div class="grid gap-4 sm:grid-cols-2">
                <label class="flex items-center gap-2 text-sm font-medium text-ink-secondary sm:col-span-2"><input v-model="settings.emailEnabled" type="checkbox" class="h-4 w-4 rounded border-line-strong text-primary focus:ring-primary" />{{ L("启用邮件通知", "Enable Email Notifications") }}</label>
                <label class="block min-w-0"><span class="ui-label">{{ L("SMTP 主机", "SMTP Host") }}</span><input v-model="settings.emailHost" class="ui-field" /></label>
                <label class="block min-w-0"><span class="ui-label">{{ L("端口", "Port") }}</span><input :value="settings.emailPort" type="number" class="ui-field" @input="settings.emailPort = readNumberInput($event, settings.emailPort)" /></label>
                <label class="block min-w-0"><span class="ui-label">{{ L("用户名", "Username") }}</span><input v-model="settings.emailUsername" class="ui-field" /></label>
                <label class="block min-w-0"><span class="ui-label">{{ L("密码", "Password") }}</span><input v-model="settings.emailPassword" type="password" class="ui-field" /></label>
                <label class="block min-w-0"><span class="ui-label">{{ L("发件人", "From") }}</span><input v-model="settings.emailFrom" class="ui-field" /></label>
                <label class="block min-w-0"><span class="ui-label">{{ L("收件人", "To") }}</span><input v-model="settings.emailTo" class="ui-field" :placeholder="L('每行一个邮箱', 'One email per line')" /></label>
              </div>
            </div>
          </div>
        </div>
      </details>
    </div>
  </section>
</template>
