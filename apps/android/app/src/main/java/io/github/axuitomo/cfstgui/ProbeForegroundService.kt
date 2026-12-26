package io.github.axuitomo.cfstgui

import android.app.ForegroundServiceStartNotAllowedException
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import android.util.Log
import androidx.core.app.NotificationCompat
import java.util.concurrent.Executor
import org.json.JSONArray
import org.json.JSONObject

class ProbeForegroundService : Service() {
    private val notificationListener = CfstRuntime.ProbeEventListener { eventJSON ->
        handleProbeEvent(eventJSON)
    }

    private val taskStateLock = Any()
    private val wakeLockLock = Any()
    private var currentTaskId = ""

    private var wakeLock: PowerManager.WakeLock? = null

    // 阶段汇总是「刚结束那一段」的结论，而下一条进度事件在毫秒内就会到达；只闪一下等于看不到，
    // 所以把它挂在后续进度/测速通知的第二行，直到下一个阶段汇总替换它；新任务启动时清空。
    private var lastStageSummary = ""

    private data class StartReservation(
        val accepted: Boolean,
        val keepExistingForeground: Boolean,
        val generation: Long,
    )

    override fun onCreate() {
        super.onCreate()
        AndroidLocalization.initialize(this)
        ensureNotificationChannel()
        CfstRuntime.registerAuxiliaryListener(notificationListener)
    }

    override fun onDestroy() {
        val wasActive: Boolean
        val activeTaskId: String
        synchronized(startLock) {
            wasActive = executionActive
            activeTaskId = synchronized(taskStateLock) { currentTaskId }
            foregroundRunning = false
            executionActive = false
            pendingStart = false
            latestStartId = 0
            executionGeneration += 1
        }
        if (wasActive) {
            emitForegroundServiceInterrupted(
                activeTaskId,
                AndroidLocalization.text(
                    "Android 后台探测服务已被系统终止，任务未能继续。",
                    "The Android background probe service was terminated by the system; the task could not continue.",
                ),
            )
        }
        releaseWakeLock()
        CfstRuntime.unregisterAuxiliaryListener(notificationListener)
        super.onDestroy()
    }

    override fun onTimeout(startId: Int, fgsType: Int) {
        Log.w(
            TAG,
            "Android stopped probe foreground service after reaching system time limit (fgsType=$fgsType).",
        )
        val wasActive: Boolean
        val activeTaskId: String
        synchronized(startLock) {
            wasActive = executionActive
            activeTaskId = synchronized(taskStateLock) { currentTaskId }
            foregroundRunning = false
            executionActive = false
            pendingStart = false
            latestStartId = 0
            executionGeneration += 1
        }
        CfstRuntime.unregisterAuxiliaryListener(notificationListener)
        if (wasActive) {
            emitForegroundServiceInterrupted(
                activeTaskId,
                AndroidLocalization.text(
                    "Android 前台服务达到系统运行时长上限，任务已自动停止。",
                    "The Android foreground service reached the system runtime limit; the task" +
                        "was stopped automatically.",
                ),
            )
            serviceRuntime.executor().execute {
                try {
                    serviceRuntime.invoke("probe.cancel", "{}")
                } catch (_: IllegalStateException) {
                    // Runtime already tearing down or stopped.
                }
            }
        }
        releaseWakeLock()
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf(startId)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val action = intent?.action.orEmpty()
        if (action != ACTION_START && action != ACTION_START_SCHEDULED) {
            return handleInvalidStartAction(startId)
        }
        val manual =
            action == ACTION_START_SCHEDULED && intent?.getBooleanExtra(EXTRA_MANUAL, false) == true
        val reservation = reserveExecutionLocked(action, startId, manual)
        if (!reservation.accepted) {
            return handleRejectedStart(action, startId, reservation, manual)
        }
        val taskIdForRun =
            if (action == ACTION_START) {
                extractTaskId(intent?.getStringExtra(EXTRA_PAYLOAD))
            } else {
                ""
            }
        if (!promoteToForeground(action, taskIdForRun, startId, reservation.generation)) {
            return START_NOT_STICKY
        }
        if (action == ACTION_START) {
            executeManualForegroundRun(
                intent?.getStringExtra(EXTRA_PAYLOAD),
                intent?.getStringExtra(EXTRA_EXPORT_URI),
                taskIdForRun,
                startId,
                reservation.generation,
            )
        } else {
            executeScheduledForegroundRun(
                taskIdForRun,
                intent?.getStringExtra(EXTRA_PAYLOAD),
                startId,
                reservation.generation,
            )
        }
        return START_NOT_STICKY
    }

    private fun handleInvalidStartAction(startId: Int): Int {
        val keepRunning =
            synchronized(startLock) {
                if (executionActive || foregroundRunning) {
                    latestStartId = startId
                    true
                } else {
                    pendingStart = false
                    false
                }
            }
        if (!keepRunning) {
            stopSelf(startId)
        }
        return START_NOT_STICKY
    }

    private fun handleRejectedStart(
        action: String,
        startId: Int,
        reservation: StartReservation,
        manual: Boolean,
    ): Int {
        val logMessage =
            if (action == ACTION_START_SCHEDULED) {
                "Ignored scheduled background task because another task start is already queued or active."
            } else {
                "Ignored duplicated background task start request because another task is already queued or active."
            }
        Log.w(TAG, logMessage)
        if (action == ACTION_START_SCHEDULED && !manual) {
            rearmSchedulerSafely(
                AndroidLocalization.text(
                    "已有探测任务运行或暂停，本次定时任务已跳过。",
                    "A probe task is already running or paused; skipped this scheduled run.",
                ),
                SchedulerWorker.SKIPPED_STAGE,
                minDelayMs = SchedulerWorker.FAILURE_RETRY_MIN_DELAY_MS,
            )
        }
        if (!reservation.keepExistingForeground) {
            try {
                startForegroundCompat()
                stopForeground(STOP_FOREGROUND_REMOVE)
            } catch (_: SecurityException) {
                // Service could not enter foreground; still stop cleanly.
            } catch (_: IllegalStateException) {
                // ForegroundServiceStartNotAllowedException or invalid state; still stop cleanly.
            }
            stopSelf(startId)
        }
        return START_NOT_STICKY
    }

    private fun promoteToForeground(
        action: String,
        taskIdForRun: String,
        startId: Int,
        generation: Long,
    ): Boolean {
        return try {
            synchronized(startLock) {
                synchronized(taskStateLock) {
                    currentTaskId = taskIdForRun
                    lastStageSummary = ""
                }
                startForegroundCompat()
                foregroundRunning = true
            }
            acquireWakeLock()
            true
        } catch (error: SecurityException) {
            releaseWakeLock()
            val stopTargetId = releaseExecutionLocked(generation)
            handleForegroundPromotionFailure(
                action,
                taskIdForRun,
                if (stopTargetId > 0) stopTargetId else startId,
                AndroidLocalization.text(
                    "Android 前台服务启动失败，请检查应用通知/前台服务权限后重试。",
                    "Failed to start the Android foreground service. Check" +
                        "notification/foreground service permissions and try again.",
                ),
                error,
            )
            false
        } catch (error: IllegalStateException) {
            releaseWakeLock()
            val message =
                if (isForegroundStartNotAllowed(error)) {
                    AndroidLocalization.text(
                        "Android 当前受后台限制，无法启动前台服务，请放行省电策略或切回前台重试。",
                        "Android currently restricts starting a foreground service in the" +
                            "background. Allow battery optimization settings or return to the" +
                            "foreground and try again.",
                    )
                } else {
                    AndroidLocalization.text(
                        "Android 前台服务状态异常，无法继续启动任务。",
                        "The Android foreground service is in an unexpected state and cannot" +
                            "continue starting the task.",
                    )
                }
            val stopTargetId = releaseExecutionLocked(generation)
            handleForegroundPromotionFailure(
                action,
                taskIdForRun,
                if (stopTargetId > 0) stopTargetId else startId,
                message,
                error,
            )
            false
        }
    }

    private fun acquireWakeLock() {
        val manager = getSystemService(Context.POWER_SERVICE) as? PowerManager ?: return
        synchronized(wakeLockLock) {
            releaseWakeLockLocked()
            try {
                val lock =
                    manager.newWakeLock(
                        PowerManager.PARTIAL_WAKE_LOCK,
                        "$TAG:ProbeTask",
                    )
                lock.setReferenceCounted(false)
                lock.acquire(PROBE_WAKE_LOCK_TIMEOUT_MS)
                wakeLock = lock
            } catch (error: SecurityException) {
                Log.w(TAG, "Unable to acquire probe wake lock.", error)
            }
        }
    }

    private fun releaseWakeLock() {
        synchronized(wakeLockLock) { releaseWakeLockLocked() }
    }

    @Suppress("TooGenericExceptionCaught")
    private fun releaseWakeLockLocked() {
        val lock = wakeLock ?: return
        wakeLock = null
        try {
            if (lock.isHeld) {
                lock.release()
            }
        } catch (error: RuntimeException) {
            Log.w(TAG, "Unable to release probe wake lock.", error)
        }
    }

    private fun handleForegroundPromotionFailure(
        action: String,
        taskIdForRun: String,
        stopTargetId: Int,
        message: String,
        error: Throwable,
    ) {
        Log.e(TAG, "Failed to promote probe service to foreground", error)
        emitForegroundServiceInterrupted(taskIdForRun, message)
        if (action == ACTION_START_SCHEDULED) {
            rearmSchedulerSafely(message, minDelayMs = SchedulerWorker.FAILURE_RETRY_MIN_DELAY_MS)
        }
        stopSelf(stopTargetId)
    }

    private fun emitForegroundServiceInterrupted(taskId: String?, message: String) {
        val payload = JSONObject()
        try {
            payload.put("message", message)
            payload.put("recoverable", false)
        } catch (_: org.json.JSONException) {
            // Ignore JSON fallback failure and still stop the service safely.
        }
        serviceRuntime.emitSyntheticProbeEvent(taskId, "probe.failed", payload)
    }

    private fun isForegroundStartNotAllowed(error: Throwable): Boolean {
        return Build.VERSION.SDK_INT >= Build.VERSION_CODES.S &&
            error is ForegroundServiceStartNotAllowedException
    }

    private fun executeManualForegroundRun(
        payload: String?,
        exportURI: String?,
        taskIdForRun: String,
        startId: Int,
        generation: Long,
    ) {
        serviceRuntime.executor().execute {
            try {
                var response = serviceRuntime.invoke("probe.run", payload ?: "{}")
                if (!exportURI.isNullOrBlank()) {
                    response =
                        serviceRuntime.copyProbeExportToURI(
                            applicationContext,
                            response.orEmpty(),
                            exportURI,
                        )
                    recordAndroidExportResult(taskIdForRun, response, exportURI)
                }
                if (response.isNullOrBlank()) {
                    Log.w(TAG, "Foreground task finished without command response.")
                }
            } catch (error: Exception) {
                Log.e(TAG, "Foreground task execution failed", error)
                emitForegroundTaskFailure(taskIdForRun, error)
            } finally {
                finishForegroundExecution(generation, startId)
            }
        }
    }

    private fun executeScheduledForegroundRun(
        taskIdForRun: String,
        payload: String?,
        startId: Int,
        generation: Long,
    ) {
        serviceRuntime.executor().execute {
            try {
                SchedulerWorker.clearStartFailureRetries(applicationContext)
                val response =
                    serviceRuntime.invoke("scheduler.run", payload.orEmpty().ifBlank { "{}" })
                if (response.isNullOrBlank()) {
                    Log.w(TAG, "Scheduled foreground task finished without command response.")
                    rearmSchedulerSafely(
                        AndroidLocalization.text(
                            "Android 定时任务未返回调度状态。",
                            "Android scheduled task returned no scheduler status.",
                        ),
                        minDelayMs = SchedulerWorker.FAILURE_RETRY_MIN_DELAY_MS,
                    )
                } else {
                    serviceRuntime.scheduleFromStatus(applicationContext, response)
                    serviceRuntime.emitSyntheticProbeEvent("", "scheduler.updated", JSONObject())
                }
            } catch (error: Exception) {
                Log.e(TAG, "Scheduled foreground task execution failed", error)
                emitForegroundTaskFailure(taskIdForRun, error)
                val message =
                    error.message?.takeIf { it.isNotBlank() } ?: error.javaClass.simpleName
                rearmSchedulerSafely(
                    message,
                    minDelayMs = SchedulerWorker.FAILURE_RETRY_MIN_DELAY_MS,
                )
            } finally {
                finishForegroundExecution(generation, startId)
            }
        }
    }

    private fun rearmSchedulerSafely(
        failureMessage: String? = null,
        failureStage: String = SchedulerWorker.START_FAILED_STAGE,
        minDelayMs: Long = 0L,
    ) {
        try {
            val payload =
                if (failureMessage.isNullOrBlank()) {
                    "{}"
                } else {
                    SchedulerWorker.failureRefreshPayload(failureMessage, failureStage)
                }
            val refreshed = serviceRuntime.invoke("scheduler.refresh", payload).orEmpty()
            if (refreshed.isNotBlank()) {
                serviceRuntime.scheduleFromStatus(applicationContext, refreshed, minDelayMs)
                serviceRuntime.emitSyntheticProbeEvent("", "scheduler.updated", JSONObject())
            }
        } catch (error: Exception) {
            Log.w(TAG, "Failed to rearm scheduler after foreground task", error)
        }
    }

    private fun reserveExecutionLocked(
        action: String,
        startId: Int,
        manualScheduled: Boolean = false,
    ): StartReservation =
        synchronized(startLock) {
            if (executionActive) {
                latestStartId = startId
                return StartReservation(
                    accepted = false,
                    keepExistingForeground = true,
                    generation = 0L,
                )
            }
            if (action == ACTION_START_SCHEDULED && pendingStart && !manualScheduled) {
                latestStartId = startId
                return StartReservation(
                    accepted = false,
                    keepExistingForeground = foregroundRunning,
                    generation = 0L,
                )
            }
            if (
                (action == ACTION_START_SCHEDULED || !pendingStart) &&
                    serviceRuntime.hasRunningOrPausedTask()
            ) {
                return StartReservation(
                    accepted = false,
                    keepExistingForeground = foregroundRunning,
                    generation = 0L,
                )
            }
            if (action == ACTION_START || manualScheduled) {
                pendingStart = false
            }
            executionActive = true
            latestStartId = startId
            executionGeneration += 1
            StartReservation(
                accepted = true,
                keepExistingForeground = foregroundRunning,
                generation = executionGeneration,
            )
        }

    private fun releaseExecutionLocked(generation: Long): Int =
        synchronized(startLock) {
            if (generation != executionGeneration) {
                return 0
            }
            val stopTargetId = latestStartId
            executionActive = false
            foregroundRunning = false
            stopTargetId
        }

    private fun finishForegroundExecution(generation: Long, fallbackStartId: Int) {
        synchronized(startLock) {
            if (generation != executionGeneration) {
                return
            }
            val stopTargetId = if (latestStartId > 0) latestStartId else fallbackStartId
            executionActive = false
            foregroundRunning = false
            releaseWakeLock()
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf(stopTargetId)
        }
    }

    private fun recordAndroidExportResult(
        fallbackTaskId: String?,
        responseJSON: String?,
        exportURI: String?,
    ) {
        try {
            val command = JSONObject(responseJSON ?: "{}")
            val data = command.optJSONObject("data") ?: return
            val status =
                firstNonEmpty(
                    data.optString("android_export_status", ""),
                    data.optString("androidExportStatus", ""),
                )
            if (status.isEmpty()) {
                return
            }
            val targetURI =
                firstNonEmpty(
                    data.optString("android_export_uri", ""),
                    data.optString("androidExportUri", ""),
                    exportURI,
                )
            val sourcePath =
                firstNonEmpty(
                    data.optString("android_export_source_path", ""),
                    data.optString("androidExportSourcePath", ""),
                )
            var message =
                firstNonEmpty(
                    data.optString("android_export_error", ""),
                    data.optString("androidExportError", ""),
                )
            val written = status == "written"
            if (message.isEmpty()) {
                message =
                    if (written) {
                        AndroidLocalization.text(
                            "Android 系统导出文件已写入。",
                            "Android system export file written.",
                        )
                    } else {
                        AndroidLocalization.text(
                            "Android 系统导出文件失败。",
                            "Android system export file failed.",
                        )
                    }
            }

            val payload = JSONObject()
            payload.put("ok", written)
            payload.put("message", message)
            payload.put("source_path", sourcePath)
            payload.put("status", status)
            payload.put("target_uri", targetURI)
            payload.put("task_id", firstNonEmpty(command.optString("task_id", ""), fallbackTaskId))
            payload.put("written", exportedCountFromProbeData(data))
            serviceRuntime.invoke("probe.record_export", payload.toString())
        } catch (error: Exception) {
            Log.e(TAG, "Failed to record Android export result", error)
            emitAndroidExportFailure(fallbackTaskId, exportURI, error.message)
        }
    }

    private fun exportedCountFromProbeData(data: JSONObject): Int {
        val results: JSONArray? = data.optJSONArray("results")
        if (results != null) {
            return results.length()
        }
        val summary = data.optJSONObject("summary")
        if (summary != null) {
            return maxOf(summary.optInt("passed", 0), summary.optInt("total", 0))
        }
        return data.optInt("exported", 0)
    }

    private fun emitAndroidExportFailure(taskId: String?, exportURI: String?, message: String?) {
        try {
            val payload = JSONObject()
            payload.put(
                "message",
                if (message.isNullOrBlank()) {
                    AndroidLocalization.text(
                        "Android 系统导出状态记录失败。",
                        "Failed to record the Android system export status.",
                    )
                } else {
                    message
                },
            )
            payload.put("recoverable", true)
            payload.put("stage", "export")
            payload.put("target_path", exportURI?.trim().orEmpty())
            serviceRuntime.emitSyntheticProbeEvent(taskId, "probe.export_failed", payload)
        } catch (_: Exception) {
            // Synthetic event fallback should never crash foreground cleanup.
        }
    }

    private fun emitForegroundTaskFailure(taskId: String?, error: Exception?) {
        try {
            val payload = JSONObject()
            var message = error?.message.orEmpty()
            if (message.trim().isEmpty()) {
                message = AndroidLocalization.text("后台任务执行失败。", "Background task execution failed.")
            }
            payload.put("message", message)
            payload.put("recoverable", false)
            serviceRuntime.emitSyntheticProbeEvent(taskId, "probe.failed", payload)
        } catch (_: Exception) {
            // Synthetic event fallback should never crash foreground cleanup.
        }
    }

    private fun firstNonEmpty(vararg values: String?): String {
        for (value in values) {
            if (!value.isNullOrBlank()) {
                return value.trim()
            }
        }
        return ""
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun ensureNotificationChannel() {
        val manager = getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager
        if (manager == null) {
            return
        }
        val existing = manager.getNotificationChannel(CHANNEL_ID)
        if (existing != null) {
            existing.setName(AndroidNotificationChannels.probeName())
            existing.setDescription(AndroidNotificationChannels.probeDescription())
            manager.createNotificationChannel(existing)
            return
        }
        val channel =
            NotificationChannel(
                CHANNEL_ID,
                AndroidNotificationChannels.probeName(),
                NotificationManager.IMPORTANCE_LOW,
            )
        channel.description = AndroidNotificationChannels.probeDescription()
        manager.createNotificationChannel(channel)
    }

    private fun buildNotification(title: String, content: String): Notification {
        val openAppIntent = openAppIntent()
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setContentTitle(title)
            .setContentText(content)
            .setStyle(NotificationCompat.BigTextStyle().bigText(content))
            .setContentIntent(openAppIntent)
            .addAction(
                android.R.drawable.ic_menu_view,
                AndroidLocalization.text("打开", "Open"),
                openAppIntent,
            )
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setOnlyAlertOnce(true)
            .setOngoing(true)
            .setSmallIcon(android.R.drawable.stat_sys_download_done)
            .build()
    }

    private fun openAppIntent(): PendingIntent {
        // 显式 setClass 指定目标组件，避免隐式 Intent 被其他应用劫持
        // （CodeQL java/android/implicit-pendingintents 只识别 setClass 这类显式写法）。
        val intent = Intent()
        intent.setClass(this, MainActivity::class.java)
        intent.apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP)
            addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
        }
        return PendingIntent.getActivity(
            this,
            NOTIFICATION_ID,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    private fun startForegroundCompat() {
        val notification =
            buildNotification(
                AndroidLocalization.text("任务运行中", "Task running"),
                AndroidLocalization.text(
                    "CFST 正在执行后台任务。",
                    "CFST is running a background task.",
                ),
            )
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(
                NOTIFICATION_ID,
                notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC,
            )
            return
        }
        startForeground(NOTIFICATION_ID, notification)
    }

    private fun updateNotification(title: String, content: String) {
        synchronized(startLock) {
            if (!foregroundRunning) {
                return
            }
            val manager =
                getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager ?: return
            manager.notify(NOTIFICATION_ID, buildNotification(title, content))
        }
    }

    private fun updateTaskStageSummary(taskId: String, stageSummaryText: String?): String =
        synchronized(taskStateLock) {
            if (taskId.isNotEmpty()) {
                if (taskId != currentTaskId) {
                    // 新任务的首个事件:上一轮的阶段汇总不再适用,清掉避免串到下一次任务。
                    lastStageSummary = ""
                }
                currentTaskId = taskId
            }
            if (stageSummaryText != null) {
                lastStageSummary = stageSummaryText
            }
            AndroidStageSummary.formatSuffix(lastStageSummary)
        }

    @Suppress("LongMethod")
    private fun handleProbeEvent(eventJSON: String) {
        try {
            val event = JSONObject(eventJSON)
            val taskId = event.optString("task_id", "").trim()
            val eventName = event.optString("event", "")
            val payload = event.optJSONObject("payload")
            val stageSummaryText =
                if (eventName == "probe.stage_summary") {
                    AndroidStageSummary.formatContent(payload)
                } else {
                    null
                }
            val summarySuffix = updateTaskStageSummary(taskId, stageSummaryText)
            when (eventName) {
                "probe.preprocessed" ->
                    updateNotification(
                        AndroidLocalization.text("正在准备任务", "Preparing task"),
                        formatPreprocessContent(payload),
                    )
                "probe.progress" ->
                    updateNotification(
                        stageTitle(payload?.optString("stage", "").orEmpty()),
                        formatProgressContent(payload) + summarySuffix,
                    )
                "probe.stage_summary" ->
                    updateNotification(
                        stageSummaryTitle(payload?.optString("stage", "").orEmpty()),
                        stageSummaryText.orEmpty(),
                    )
                "probe.speed" ->
                    updateNotification(
                        AndroidLocalization.text("文件测速中", "Speed testing files"),
                        formatSpeedContent(payload) + summarySuffix,
                    )
                "probe.partial_export" ->
                    updateNotification(
                        AndroidLocalization.text("结果已落盘", "Results saved"),
                        formatExportContent(payload),
                    )
                "probe.cooling" ->
                    updateNotification(
                        AndroidLocalization.text("任务冷却中", "Task cooling down"),
                        payload?.optString(
                            "reason",
                            AndroidLocalization.text(
                                "任务正在冷却。",
                                "Task is cooling down.",
                            ),
                        )
                            ?: AndroidLocalization.text(
                                "任务正在等待恢复或安全停止。",
                                "Task is waiting to resume or stop safely.",
                            ),
                    )
                "probe.completed" ->
                    updateNotification(
                        AndroidLocalization.text("任务已完成", "Task completed"),
                        formatCompletedContent(payload),
                    )
                "probe.failed" ->
                    updateNotification(
                        AndroidLocalization.text("任务失败", "Task failed"),
                        payload?.optString(
                            "message",
                            AndroidLocalization.text(
                                "后台探测任务失败。",
                                "Background probe task failed.",
                            ),
                        )
                            ?: AndroidLocalization.text(
                                "后台探测任务失败。",
                                "Background probe task failed.",
                            ),
                    )
            }
        } catch (error: Exception) {
            Log.e(TAG, "Failed to update notification from probe event", error)
        }
    }

    private fun formatPreprocessContent(payload: JSONObject?): String {
        if (payload == null) {
            return AndroidLocalization.text(
                "正在整理输入源与候选 IP。",
                "Preparing input sources and candidate IPs.",
            )
        }
        val accepted = payload.optInt("accepted", 0)
        val filtered = payload.optInt("filtered", 0)
        val invalid = payload.optInt("invalid", 0)
        return AndroidLocalization.textf(
            "候选 %d，通过 %d，过滤 %d。",
            "Candidates %d, accepted %d, filtered %d.",
            accepted + filtered + invalid,
            accepted,
            filtered + invalid,
        )
    }

    private fun formatProgressContent(payload: JSONObject?): String {
        if (payload == null) {
            return AndroidLocalization.text("探测任务正在执行。", "Probe task is running.")
        }
        val processed = payload.optInt("processed", 0)
        val total = payload.optInt("total", 0)
        val passed = payload.optInt("passed", 0)
        val failed = payload.optInt("failed", 0)
        if (total > 0) {
            return AndroidLocalization.textf(
                "已处理 %d/%d，通过 %d，失败 %d。",
                "Processed %d/%d, passed %d, failed %d.",
                processed,
                total,
                passed,
                failed,
            )
        }
        return AndroidLocalization.textf(
            "已处理 %d，通过 %d，失败 %d。",
            "Processed %d, passed %d, failed %d.",
            processed,
            passed,
            failed,
        )
    }

    private fun formatSpeedContent(payload: JSONObject?): String {
        return AndroidPayloads.formatProbeSpeedContent(payload)
    }

    private fun formatExportContent(payload: JSONObject?): String {
        if (payload == null) {
            return AndroidLocalization.text(
                "已有部分结果写入磁盘。",
                "Partial results have been written to disk.",
            )
        }
        val written = payload.optInt("written", 0)
        val target = payload.optString("target_path", "")
        return if (target.isEmpty()) {
            AndroidLocalization.textf(
                "已写出 %d 条结果。",
                "Wrote %d results.",
                written,
            )
        } else {
            AndroidLocalization.textf(
                "已写出 %d 条结果到导出文件。",
                "Wrote %d results to the export file.",
                written,
            )
        }
    }

    private fun formatCompletedContent(payload: JSONObject?): String {
        if (payload == null) {
            return AndroidLocalization.text(
                "后台探测任务已完成。",
                "Background probe task completed.",
            )
        }
        val results =
            payload.optInt("result_count", payload.optInt("passed", payload.optInt("exported", 0)))
        return if (results > 0) {
            AndroidLocalization.textf(
                "任务完成，可用结果 %d 条。",
                "Task completed with %d results available.",
                results,
            )
        } else {
            AndroidLocalization.text(
                "任务完成，但当前没有可用结果。",
                "Task completed, but no results are available.",
            )
        }
    }

    // fallback 交给调用方:进度事件用「任务运行中」,阶段汇总用「阶段」。
    private fun stageTitle(
        stage: String?,
        fallback: String = AndroidLocalization.text("任务运行中", "Task running"),
    ): String {
        return when (stage?.trim().orEmpty()) {
            "stage0_pool" -> AndroidLocalization.text("输入预处理", "Input preprocessing")
            "stage1_tcp" -> AndroidLocalization.text("TCP测延迟", "TCP latency test")
            "stage2_trace",
            "stage2_head" -> AndroidLocalization.text("追踪探测", "Trace probe")
            "stage3_get" -> AndroidLocalization.text("文件测速", "File speed test")
            "post_probe_push" -> AndroidLocalization.text("自动推送", "Auto push")
            else -> fallback
        }
    }

    private fun stageSummaryTitle(stage: String): String {
        val base = stageTitle(stage, AndroidLocalization.text("阶段", "Stage"))
        return AndroidLocalization.text("${base}汇总", "$base summary")
    }

    private fun extractTaskId(payloadJSON: String?): String {
        if (payloadJSON.isNullOrBlank()) {
            return ""
        }
        return try {
            val payload = JSONObject(payloadJSON)
            firstNonEmpty(
                payload.optString("task_id", ""),
                payload.optString("taskId", ""),
            )
        } catch (_: Exception) {
            ""
        }
    }

    internal interface ServiceRuntime {
        fun hasRunningOrPausedTask(): Boolean

        fun executor(): Executor

        fun invoke(command: String, payloadJSON: String): String?

        fun copyProbeExportToURI(context: Context, responseJSON: String, exportURI: String): String?

        fun emitSyntheticProbeEvent(taskId: String?, event: String, payload: JSONObject?)

        fun scheduleFromStatus(
            context: Context,
            statusResponse: String,
            minDelayMs: Long = 0L,
        )
    }

    companion object {
        private const val ACTION_START = "io.github.axuitomo.cfstgui.action.START_PROBE"
        private const val ACTION_START_SCHEDULED =
            "io.github.axuitomo.cfstgui.action.START_SCHEDULED_PROBE"
        private const val CHANNEL_ID = "cfst_probe"
        private const val NOTIFICATION_ID = 7010
        private const val EXTRA_PAYLOAD = "payload"
        private const val EXTRA_MANUAL = "manual"
        private const val EXTRA_EXPORT_URI = "export_uri"
        private const val TAG = "ProbeFgService"
        private const val PROBE_WAKE_LOCK_TIMEOUT_MS = 6L * 60L * 60L * 1000L
        private val startLock = Any()

        internal val defaultRuntime: ServiceRuntime =
            object : ServiceRuntime {
                override fun hasRunningOrPausedTask(): Boolean =
                    CfstRuntime.hasRunningOrPausedTask()

                override fun executor(): Executor = CfstRuntime.executor()

                override fun invoke(command: String, payloadJSON: String): String? =
                    CfstRuntime.service().invoke(command, payloadJSON)

                override fun copyProbeExportToURI(
                    context: Context,
                    responseJSON: String,
                    exportURI: String,
                ): String? =
                    AndroidStorageBridge.copyProbeExportToURI(context, responseJSON, exportURI)

                override fun emitSyntheticProbeEvent(
                    taskId: String?,
                    event: String,
                    payload: JSONObject?,
                ) = CfstRuntime.emitSyntheticProbeEvent(taskId, event, payload)

                override fun scheduleFromStatus(
                    context: Context,
                    statusResponse: String,
                    minDelayMs: Long,
                ) =
                    SchedulerWorker.scheduleFromStatus(
                        context,
                        statusResponse,
                        minDelayMs = minDelayMs,
                    )
            }

        @Volatile internal var serviceRuntime: ServiceRuntime = defaultRuntime

        @Volatile private var pendingStart = false

        @Volatile private var executionActive = false

        @Volatile private var foregroundRunning = false

        private var latestStartId = 0
        private var executionGeneration = 0L

        @JvmStatic
        fun markStartQueuedIfIdle(): Boolean =
            synchronized(startLock) {
                if (pendingStart || executionActive || serviceRuntime.hasRunningOrPausedTask()) {
                    false
                } else {
                    pendingStart = true
                    true
                }
            }

        @JvmStatic
        fun clearQueuedStart() {
            synchronized(startLock) { pendingStart = false }
        }

        @JvmStatic fun isForegroundRunning(): Boolean = foregroundRunning

        @JvmStatic
        fun startIntent(context: Context, payload: String?, exportURI: String?): Intent =
            Intent(context, ProbeForegroundService::class.java).apply {
                action = ACTION_START
                putExtra(EXTRA_PAYLOAD, payload)
                putExtra(EXTRA_EXPORT_URI, exportURI ?: "")
            }

        @JvmStatic
        @JvmOverloads
        fun startScheduledIntent(
            context: Context,
            payload: String? = null,
            manual: Boolean = false,
        ): Intent =
            Intent(context, ProbeForegroundService::class.java).apply {
                action = ACTION_START_SCHEDULED
                if (!payload.isNullOrBlank()) {
                    putExtra(EXTRA_PAYLOAD, payload)
                }
                if (manual) {
                    putExtra(EXTRA_MANUAL, true)
                }
            }
    }
}
