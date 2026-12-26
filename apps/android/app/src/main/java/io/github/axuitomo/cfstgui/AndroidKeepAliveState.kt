package io.github.axuitomo.cfstgui

import android.content.Context
import android.util.Log
import androidx.core.content.edit
import com.getcapacitor.JSObject
import java.time.DateTimeException
import java.time.Instant
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter

object AndroidKeepAliveState {
    private const val PREFS_NAME = "cfst_android_keep_alive"
    private const val KEY_ENABLED = "enabled"
    private const val KEY_SCHEDULER_ENABLED = "scheduler_enabled"
    private const val KEY_NEXT_RUN_AT = "next_run_at"
    private const val KEY_NEXT_RUN_LEVEL = "next_run_level"
    private const val TAG = "AndroidKeepAliveState"
    private val SAME_DAY_FORMAT: DateTimeFormatter = DateTimeFormatter.ofPattern("HH:mm")
    private val CROSS_DAY_FORMAT: DateTimeFormatter = DateTimeFormatter.ofPattern("MM-dd HH:mm")

    @JvmStatic
    fun enabled(context: Context): Boolean {
        return context
            .getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            .getBoolean(KEY_ENABLED, true)
    }

    // 保留方法形态以维持现有调用契约；改用 specialUse 后全版本均可启用常驻通知栏。
    @Suppress("FunctionOnlyReturningConstant")
    @JvmStatic
    fun supported(): Boolean {
        return true
    }

    @JvmStatic
    fun setEnabled(context: Context, enabled: Boolean): JSObject {
        context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE).edit {
            putBoolean(KEY_ENABLED, enabled)
        }
        if (enabled) {
            startIfAllowed(context)
        } else {
            stop(context)
        }
        return statusPayload(context)
    }

    @JvmStatic
    fun startIfAllowed(context: Context): Boolean {
        if (!enabled(context) || !AndroidNotificationPermissions.granted(context)) {
            return false
        }
        return try {
            context.startForegroundService(AndroidKeepAliveForegroundService.startIntent(context))
            true
        } catch (error: SecurityException) {
            Log.e(TAG, "Android keep-alive service could not be started.", error)
            false
        } catch (error: IllegalStateException) {
            Log.e(TAG, "Android keep-alive service could not be started.", error)
            false
        }
    }

    @JvmStatic
    fun stop(context: Context): Boolean {
        return context.stopService(AndroidKeepAliveForegroundService.startIntent(context))
    }

    @JvmStatic
    fun recordSchedulerStatus(
        context: Context,
        schedulerEnabled: Boolean,
        nextRunAt: String,
        nextRunLevel: String,
    ) {
        val normalizedNextRunAt = if (schedulerEnabled) nextRunAt.trim() else ""
        val normalizedNextRunLevel = if (schedulerEnabled) nextRunLevel.trim() else ""
        val changed =
            synchronized(this) {
                val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
                val updated =
                    prefs.getBoolean(KEY_SCHEDULER_ENABLED, false) != schedulerEnabled ||
                        prefs.getString(KEY_NEXT_RUN_AT, "").orEmpty() != normalizedNextRunAt ||
                        prefs.getString(KEY_NEXT_RUN_LEVEL, "").orEmpty() !=
                            normalizedNextRunLevel
                if (updated) {
                    prefs.edit {
                        putBoolean(KEY_SCHEDULER_ENABLED, schedulerEnabled)
                        putString(KEY_NEXT_RUN_AT, normalizedNextRunAt)
                        putString(KEY_NEXT_RUN_LEVEL, normalizedNextRunLevel)
                    }
                }
                updated
            }
        if (changed) {
            AndroidKeepAliveForegroundService.refreshIfRunning(context)
        }
    }

    @JvmStatic
    fun notificationTitle(context: Context): String {
        val schedulerEnabled =
            context
                .getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
                .getBoolean(KEY_SCHEDULER_ENABLED, false)
        return if (schedulerEnabled) {
            AndroidLocalization.text("CFST 自动运维运行中", "CFST automation is running")
        } else {
            AndroidLocalization.text("CFST 后台保活已开启", "CFST background keep-alive is on")
        }
    }

    @JvmStatic
    @JvmOverloads
    fun notificationContent(
        context: Context,
        now: Instant = Instant.now(),
        zoneId: ZoneId = ZoneId.systemDefault(),
    ): String {
        val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        if (!prefs.getBoolean(KEY_SCHEDULER_ENABLED, false)) {
            return AndroidUploadNotificationState.notificationText(context)
        }
        val nextRunSummary =
            formatNextRunSummary(
                prefs.getString(KEY_NEXT_RUN_AT, "").orEmpty(),
                prefs.getString(KEY_NEXT_RUN_LEVEL, "").orEmpty(),
                now,
                zoneId,
            )
        val hasUpload = AndroidUploadNotificationState.hasRecordedUpload(context)
        return when {
            nextRunSummary.isNotEmpty() && hasUpload ->
                "$nextRunSummary\n${AndroidUploadNotificationState.notificationText(context)}"
            nextRunSummary.isNotEmpty() -> nextRunSummary
            hasUpload -> AndroidUploadNotificationState.notificationText(context)
            else ->
                AndroidLocalization.text(
                    "自动运维已开启，等待下次调度。",
                    "Automation is enabled and waiting for the next run.",
                )
        }
    }

    private fun formatNextRunSummary(
        nextRunAt: String,
        nextRunLevel: String,
        now: Instant,
        zoneId: ZoneId,
    ): String {
        if (nextRunAt.isBlank()) {
            return ""
        }
        return try {
            val zoned = OffsetDateTime.parse(nextRunAt).atZoneSameInstant(zoneId)
            val formatter =
                if (zoned.toLocalDate() == now.atZone(zoneId).toLocalDate()) {
                    SAME_DAY_FORMAT
                } else {
                    CROSS_DAY_FORMAT
                }
            val levelName =
                when (nextRunLevel.trim()) {
                    "level1" -> AndroidLocalization.text("快速巡检", "Fast Check")
                    "level2" -> AndroidLocalization.text("线上测速", "Live Speed Test")
                    "level3" -> AndroidLocalization.text("全量补货", "Full Replenish")
                    else -> AndroidLocalization.text("自动任务", "Scheduled task")
                }
            AndroidLocalization.textf(
                "下次%s %s",
                "Next %s %s",
                levelName,
                zoned.format(formatter),
            )
        } catch (_: DateTimeException) {
            ""
        }
    }

    @JvmStatic
    fun statusPayload(context: Context): JSObject {
        val supported = supported()
        val enabled = enabled(context)
        val notificationGranted = AndroidNotificationPermissions.granted(context)
        val running = AndroidKeepAliveForegroundService.isRunning()
        val data = JSObject()
        data.put("supported", supported)
        data.put("enabled", enabled)
        data.put("running", running)
        data.put("notification_permission_granted", notificationGranted)
        data.put("message", statusMessage(enabled, running, notificationGranted))
        return data
    }

    private fun statusMessage(
        enabled: Boolean,
        running: Boolean,
        notificationGranted: Boolean,
    ): String =
        when {
            !enabled ->
                AndroidLocalization.text(
                    "通知栏保活已关闭；定时任务仍可运行，但更容易受系统后台策略影响。",
                    "Notification-bar keep-alive is off. Scheduled tasks can still run, but are more " +
                        "likely to be affected by system background policies.",
                )
            !notificationGranted ->
                AndroidLocalization.text(
                    "通知栏保活已启用，等待通知权限后自动显示常驻通知。",
                    "Notification-bar keep-alive is enabled. The persistent notification will appear " +
                        "after notification permission is granted.",
                )
            running ->
                AndroidLocalization.text(
                    "通知栏保活运行中；自动运维可常驻通知栏（使用 specialUse 类型，不占用 dataSync 配额），仍受厂商省电策略影响。",
                    "Notification-bar keep-alive is running. Automation stays in the notification " +
                        "bar using specialUse without consuming dataSync quota; manufacturer " +
                        "battery policies still apply.",
                )
            else ->
                AndroidLocalization.text(
                    "通知栏保活已启用，正在等待系统启动常驻服务。",
                    "Notification-bar keep-alive is enabled and waiting for the system to start " +
                        "the persistent service.",
                )
        }
}
