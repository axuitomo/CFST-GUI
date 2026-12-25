package io.github.axuitomo.cfstgui

import android.app.ForegroundServiceStartNotAllowedException
import android.content.Context
import android.content.Intent
import android.os.Build
import androidx.annotation.RequiresApi
import com.getcapacitor.JSObject

object AndroidProbeStart {
    fun interface StartGate {
        fun markStartQueuedIfIdle(): Boolean
    }

    fun interface ForegroundServiceStarter {
        fun startForegroundService(intent: Intent)
    }

    fun interface ExportTargetValidator {
        fun requireWritableTarget(context: Context, exportURI: String)
    }

    @JvmStatic
    fun startProbe(context: Context, payload: String, taskId: String): JSObject {
        return startProbe(
            context,
            payload,
            taskId,
            StartGate { ProbeForegroundService.markStartQueuedIfIdle() },
            ExportTargetValidator { targetContext, exportURI ->
                AndroidStorageBridge.ensureWritablePersistentExportTarget(targetContext, exportURI)
            },
            ForegroundServiceStarter { intent -> context.startForegroundService(intent) },
        )
    }

    @JvmStatic
    fun startProbe(
        context: Context,
        payload: String,
        taskId: String,
        startGate: StartGate,
        starter: ForegroundServiceStarter,
    ): JSObject {
        return startProbe(
            context,
            payload,
            taskId,
            startGate,
            ExportTargetValidator { targetContext, exportURI ->
                AndroidStorageBridge.ensureWritablePersistentExportTarget(targetContext, exportURI)
            },
            starter,
        )
    }

    @JvmStatic
    fun startProbe(
        context: Context,
        payload: String,
        taskId: String,
        startGate: StartGate,
        targetValidator: ExportTargetValidator,
        starter: ForegroundServiceStarter,
    ): JSObject {
        val result: JSObject =
            if (!startGate.markStartQueuedIfIdle()) {
                commandForAlreadyRunning(taskId)
            } else {
                try {
                    val exportURI = AndroidPayloads.extractExportTargetURI(payload)
                    targetValidator.requireWritableTarget(context, exportURI)
                    val normalizedPayload = AndroidPayloads.withAndroidExportURI(payload, exportURI)
                    val startIntent =
                        ProbeForegroundService.startIntent(context, normalizedPayload, exportURI)
                    starter.startForegroundService(startIntent)
                    commandForAccepted(taskId, exportURI)
                } catch (error: Exception) {
                    ProbeForegroundService.clearQueuedStart()
                    if (isForegroundServiceStartNotAllowedError(error)) {
                        commandForForegroundStartBlocked(taskId)
                    } else {
                        throw error
                    }
                }
            }
        return result
    }

    @JvmStatic
    fun startScheduledProbe(context: Context, payload: String): JSObject {
        if (!ProbeForegroundService.markStartQueuedIfIdle()) {
            return commandForAlreadyRunning("")
        }
        return try {
            context.startForegroundService(
                ProbeForegroundService.startScheduledIntent(context, payload, manual = true),
            )
            commandForAccepted("", "")
        } catch (error: Exception) {
            ProbeForegroundService.clearQueuedStart()
            if (isForegroundServiceStartNotAllowedError(error)) {
                commandForForegroundStartBlocked("")
            } else {
                throw error
            }
        }
    }

    @JvmStatic
    fun isForegroundServiceStartNotAllowedError(error: Throwable): Boolean =
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.S &&
            isForegroundServiceStartNotAllowedApi31(error)

    @RequiresApi(Build.VERSION_CODES.S)
    private fun isForegroundServiceStartNotAllowedApi31(error: Throwable): Boolean =
        error is ForegroundServiceStartNotAllowedException

    @JvmStatic
    fun commandForForegroundStartBlocked(taskId: String?): JSObject {
        val data = JSObject()
        data.put("accepted", false)
        data.put("task_id", taskId.orEmpty())
        return AndroidPluginCommands.command(
            "PROBE_FGS_NOT_ALLOWED",
            data,
            AndroidLocalization.text(
                "Android 系统限制了后台启动前台服务，请切回应用前台或放行省电策略后重试。",
                "Android blocked starting the foreground service in the background. Return to the" +
                    "app or allow battery optimization settings and try again.",
            ),
            false,
        )
    }

    @JvmStatic
    fun commandForAlreadyRunning(taskId: String?): JSObject {
        val data = JSObject()
        data.put("accepted", false)
        data.put("task_id", taskId.orEmpty())
        return AndroidPluginCommands.command(
            "PROBE_ALREADY_RUNNING",
            data,
            AndroidLocalization.text(
                "当前已有探测任务运行或暂停，请完成后再启动新任务。",
                "A probe task is already running or paused. Finish it before starting a new task.",
            ),
            false,
        )
    }

    @JvmStatic
    fun commandForAccepted(taskId: String?, exportURI: String?): JSObject {
        val data = JSObject()
        data.put("accepted", true)
        data.put("export_path", exportURI.orEmpty())
        data.put("task_id", taskId.orEmpty())
        return AndroidPluginCommands.command(
            "PROBE_ACCEPTED",
            data,
            AndroidLocalization.text(
                "移动端探测任务已提交到前台服务。",
                "Mobile probe task submitted to the foreground service.",
            ),
            true,
        )
    }
}
