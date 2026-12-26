package io.github.axuitomo.cfstgui

import android.content.Context
import androidx.core.content.edit
import org.json.JSONObject

object AndroidUploadNotificationState {
    private const val PREFS_NAME = "cfst_android_upload_notification"
    private const val KEY_LAST_PAYLOAD = "last_payload"
    private const val MAX_PROVIDER_LABEL_LENGTH = 24
    private const val PROVIDER_LABEL_ELLIPSIS = "…"

    @JvmStatic
    fun recordFromEvent(context: Context, eventJSON: String?): Boolean {
        return try {
            val event = JSONObject(eventJSON ?: "{}")
            if (event.optString("event", "") != "upload.notification") {
                return false
            }
            val payload = event.optJSONObject("payload") ?: return false
            context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE).edit {
                putString(KEY_LAST_PAYLOAD, payload.toString())
            }
            true
        } catch (_: Exception) {
            false
        }
    }

    @JvmStatic
    fun notificationText(context: Context): String {
        val raw =
            context
                .getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
                .getString(KEY_LAST_PAYLOAD, "")
        if (raw.isNullOrBlank()) {
            return defaultNotificationText()
        }
        return try {
            formatPayload(JSONObject(raw))
        } catch (_: Exception) {
            defaultNotificationText()
        }
    }

    private fun defaultNotificationText(): String =
        AndroidLocalization.text(
            "常驻通知栏运行中，定时任务和后台测速更稳定。",
            "Persistent notification bar is running. Scheduled tasks and background speed tests are more stable.",
        )

    @JvmStatic
    fun hasRecordedUpload(context: Context): Boolean =
        !context
            .getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            .getString(KEY_LAST_PAYLOAD, "")
            .isNullOrBlank()

    @JvmStatic
    fun clear(context: Context) {
        context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE).edit { clear() }
    }

    private fun formatPayload(payload: JSONObject): String {
        val source = sourceLabel(payload.optString("source", ""))
        val status = statusLabel(payload.optString("status", ""))
        val parts = providerParts(payload)
        val providerText =
            if (parts.isEmpty()) {
                ""
            } else {
                AndroidLocalization.text("；", "; ") +
                    parts.joinToString(AndroidLocalization.text("，", ", "))
            }
        return AndroidLocalization.text("最近上传：", "Last upload: ") + "$source $status$providerText"
    }

    private fun providerParts(payload: JSONObject): List<String> {
        val parts = ArrayList<String>()
        val providers = payload.optJSONArray("providers")
        if (providers != null) {
            for (index in 0 until providers.length()) {
                val item = providers.optJSONObject(index)
                val providerStatus = item?.optString("status", "").orEmpty()
                if (item == null || providerStatus.isBlank()) {
                    continue
                }
                parts.add(
                    AndroidLocalization.textf(
                        "%s %s %d条",
                        "%s %s %d items",
                        providerLabel(item),
                        statusLabel(providerStatus),
                        item.optInt("upload_count", 0),
                    ),
                )
            }
        }
        if (parts.isNotEmpty()) {
            return parts
        }
        // 旧负载只有 Cloudflare/GitHub 字段，继续兼容已保存的通知。
        val cloudflare = payload.optString("cloudflare_status", "")
        val github = payload.optString("github_status", "")
        if (cloudflare.isNotBlank()) {
            parts.add(
                AndroidLocalization.textf(
                    "CF %s %d条",
                    "CF %s %d items",
                    statusLabel(cloudflare),
                    payload.optInt("cloudflare_upload_count", 0),
                ),
            )
        }
        if (github.isNotBlank()) {
            parts.add(
                AndroidLocalization.textf(
                    "GitHub %s %d条",
                    "GitHub %s %d items",
                    statusLabel(github),
                    payload.optInt("github_upload_count", 0),
                ),
            )
        }
        return parts
    }

    private fun providerLabel(item: JSONObject): String {
        val label = item.optString("label", "").trim()
        if (label.isNotBlank()) {
            return if (label.length > MAX_PROVIDER_LABEL_LENGTH) {
                label.take(MAX_PROVIDER_LABEL_LENGTH - 1) + PROVIDER_LABEL_ELLIPSIS
            } else {
                label
            }
        }
        return when (item.optString("provider", "").trim()) {
            "dnshe" -> "DNSHE"
            "aliyun" -> AndroidLocalization.text("阿里云", "Aliyun")
            "dnspod" -> "DNSPod"
            "github" -> "GitHub"
            else -> "CF"
        }
    }

    private fun sourceLabel(source: String): String {
        return when (source.trim()) {
            "manual_push" -> AndroidLocalization.text("手动推送", "Manual push")
            "post_probe_push" -> AndroidLocalization.text("测速后自动上传", "Auto upload after speed test")
            "scheduled_probe" ->
                AndroidLocalization.text("定时任务自动上传", "Auto upload from scheduled task")
            else -> AndroidLocalization.text("上传任务", "Upload task")
        }
    }

    private fun statusLabel(status: String): String {
        return when (status.trim()) {
            "completed" -> AndroidLocalization.text("完成", "Completed")
            "half_success" -> AndroidLocalization.text("半成功", "Half success")
            "failed" -> AndroidLocalization.text("失败", "Failed")
            "partial" -> AndroidLocalization.text("部分完成", "Partially completed")
            "aborted" -> AndroidLocalization.text("熔断/终止", "Aborted / stopped")
            "unsupported" -> AndroidLocalization.text("暂不支持", "Not supported")
            else -> AndroidLocalization.text("跳过", "Skipped")
        }
    }
}
