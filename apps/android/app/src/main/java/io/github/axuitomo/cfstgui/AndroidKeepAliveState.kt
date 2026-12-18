package io.github.axuitomo.cfstgui

import android.content.Context
import android.os.Build
import android.util.Log
import androidx.core.content.edit
import com.getcapacitor.JSObject

object AndroidKeepAliveState {
    private const val PREFS_NAME = "cfst_android_keep_alive"
    private const val KEY_ENABLED = "enabled"
    private const val TAG = "AndroidKeepAliveState"

    @JvmStatic
    fun enabled(context: Context): Boolean {
        return context
            .getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            .getBoolean(KEY_ENABLED, true)
    }

    @JvmStatic
    fun supported(): Boolean = Build.VERSION.SDK_INT < Build.VERSION_CODES.VANILLA_ICE_CREAM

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
        if (!supported()) {
            stop(context)
            return false
        }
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
    fun statusPayload(context: Context): JSObject {
        val supported = supported()
        val enabled = enabled(context)
        val notificationGranted = AndroidNotificationPermissions.granted(context)
        val running = supported && AndroidKeepAliveForegroundService.isRunning()
        val data = JSObject()
        data.put("supported", supported)
        data.put("enabled", enabled)
        data.put("running", running)
        data.put("notification_permission_granted", notificationGranted)
        data.put("message", statusMessage(supported, enabled, running, notificationGranted))
        return data
    }

    private fun statusMessage(
        supported: Boolean,
        enabled: Boolean,
        running: Boolean,
        notificationGranted: Boolean,
    ): String {
        if (!supported) {
            return AndroidLocalization.text(
                "Android 15 及以上由 WorkManager 和系统调度后台任务，不启动常驻 dataSync 保活服务。",
                "Android 15 and later schedules background tasks with WorkManager and the" +
                    "system, so the persistent dataSync keep-alive service is not started.",
            )
        }
        if (!enabled) {
            return AndroidLocalization.text(
                "通知栏保活已关闭；定时任务仍可运行，但更容易受系统后台策略影响。",
                "Notification-bar keep-alive is off. Scheduled tasks can still run, but are more" +
                    "likely to be affected by system background policies.",
            )
        }
        if (!notificationGranted) {
            return AndroidLocalization.text(
                "通知栏保活已启用，等待通知权限后自动显示常驻通知。",
                "Notification-bar keep-alive is enabled. The persistent notification will appear" +
                    "after notification permission is granted.",
            )
        }
        return if (running) {
            AndroidLocalization.text(
                "通知栏保活运行中；这能提升后台任务稳定性，但仍受厂商省电策略影响。",
                "Notification-bar keep-alive is running. This improves background task" +
                    "stability, but manufacturer battery policies still apply.",
            )
        } else {
            AndroidLocalization.text(
                "通知栏保活已启用，正在等待系统启动常驻服务。",
                "Notification-bar keep-alive is enabled and waiting for the system to start the persistent service.",
            )
        }
    }
}
