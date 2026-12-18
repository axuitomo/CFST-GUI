package io.github.axuitomo.cfstgui

import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context

/** Android 通知渠道的固定 ID 与随应用语言切换的渠道名称/描述。 */
object AndroidNotificationChannels {
    const val PROBE_CHANNEL_ID = "cfst_probe"
    const val KEEP_ALIVE_CHANNEL_ID = "cfst_keep_alive"
    const val RESULTS_CHANNEL_ID = "cfst_results"

    @JvmStatic
    fun probeName(): String = AndroidLocalization.text("CFST 后台任务", "CFST background tasks")

    @JvmStatic
    fun probeDescription(): String =
        AndroidLocalization.text(
            "保持 CFST Android 长任务在前台服务中执行。",
            "Keeps long-running CFST Android tasks running in a foreground service.",
        )

    @JvmStatic
    fun keepAliveName(): String =
        AndroidLocalization.text("CFST 后台保活", "CFST background keep-alive")

    @JvmStatic
    fun keepAliveDescription(): String =
        AndroidLocalization.text(
            "保持 CFST Android 后台服务常驻，提高定时任务稳定性。",
            "Keeps the CFST Android background service alive to improve scheduled task reliability.",
        )

    @JvmStatic fun resultsName(): String = AndroidLocalization.text("CFST 通知", "CFST notifications")

    @JvmStatic
    fun refreshAll(context: Context) {
        val manager = context.getSystemService(NotificationManager::class.java) ?: return
        updateExisting(
            manager,
            PROBE_CHANNEL_ID,
            probeName(),
            probeDescription(),
        )
        updateExisting(
            manager,
            KEEP_ALIVE_CHANNEL_ID,
            keepAliveName(),
            keepAliveDescription(),
        )
        updateExisting(manager, RESULTS_CHANNEL_ID, resultsName(), null)
    }

    private fun updateExisting(
        manager: NotificationManager,
        channelId: String,
        name: String,
        description: String?,
    ) {
        val channel: NotificationChannel = manager.getNotificationChannel(channelId) ?: return
        channel.setName(name)
        if (description != null) {
            channel.setDescription(description)
        }
        manager.createNotificationChannel(channel)
    }
}
