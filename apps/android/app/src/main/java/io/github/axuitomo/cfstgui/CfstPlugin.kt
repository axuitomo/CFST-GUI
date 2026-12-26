package io.github.axuitomo.cfstgui

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Intent
import android.util.Log
import androidx.activity.result.ActivityResult
import androidx.activity.result.ActivityResultLauncher
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.app.NotificationCompat
import androidx.core.content.ContextCompat
import com.getcapacitor.JSObject
import com.getcapacitor.Plugin
import com.getcapacitor.PluginCall
import com.getcapacitor.PluginMethod
import com.getcapacitor.annotation.CapacitorPlugin
import com.getcapacitor.annotation.Permission
import com.getcapacitor.annotation.PermissionCallback
import java.io.File
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors
import org.json.JSONObject

@CapacitorPlugin(
    name = "Cfst",
    permissions =
        [
            Permission(alias = "notifications", strings = [Manifest.permission.POST_NOTIFICATIONS]),
        ],
)
class CfstPlugin : Plugin() {
    private val executor: ExecutorService = Executors.newSingleThreadExecutor()
    private val controlExecutor: ExecutorService = Executors.newSingleThreadExecutor()
    private val coloExecutor: ExecutorService = Executors.newSingleThreadExecutor()
    private val sourceExecutor: ExecutorService = Executors.newFixedThreadPool(2)
    private val updateExecutor: ExecutorService = Executors.newSingleThreadExecutor()
    private var selectPathLauncher: ActivityResultLauncher<Intent>? = null
    private var pendingSelectPathCall: PluginCall? = null

    // SDK and gomobile initialization errors must not escape the plugin executor.
    @Suppress("TooGenericExceptionCaught")
    override fun load() {
        AndroidLocalization.initialize(context)
        selectPathLauncher =
            bridge.registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
                result ->
                val call =
                    synchronized(this) {
                        val current = pendingSelectPathCall
                        pendingSelectPathCall = null
                        current
                    }
                handleSelectPathResult(call, result)
            }
        val sink = CfstRuntime.ProbeEventListener { eventJSON ->
            val normalizedEventJSON = AndroidPluginCommands.normalizeJSON(eventJSON)
            try {
                notifyListeners("probe:event", JSObject(normalizedEventJSON))
            } catch (error: Exception) {
                logPluginError(
                    "Failed to decode normalized probe event, retrying with the raw payload.",
                    error,
                )
                try {
                    notifyListeners("probe:event", JSObject(eventJSON))
                } catch (rawError: Exception) {
                    logPluginError("Failed to dispatch raw probe event.", rawError)
                    val fallback = JSObject()
                    fallback.put("event", "probe.failed")
                    fallback.put("schema_version", "cfst-gui-event-v2")
                    fallback.put("task_id", "")
                    fallback.put("seq", 0)
                    fallback.put("ts", "")
                    val payload = JSObject()
                    payload.put("bridge_error", error.message)
                    payload.put(
                        "message",
                        AndroidLocalization.text(
                            "Android 原生事件桥接失败：",
                            "Android native event bridge failed: ",
                        ) + rawError.message,
                    )
                    fallback.put("payload", payload)
                    notifyListeners("probe:event", fallback)
                }
            }
        }
        executor.execute {
            try {
                AndroidUpdateInstaller.cleanupDownloadedPackages(context)
                AndroidPrivateFiles.cleanupExportCache(context)
                val runtimeDir =
                    AndroidStorageState.resolveRuntimeDirectory(
                        context,
                        AndroidStorageState.readStorageBootstrap(context),
                    )
                CfstRuntime.setPluginListener(sink)
                CfstRuntime.ensureInitialized(context, runtimeDir)
            } catch (error: Exception) {
                logPluginError(
                    "Failed to initialize storage-backed runtime directory, falling back to default private storage.",
                    error,
                )
                CfstRuntime.setPluginListener(sink)
                try {
                    CfstRuntime.ensureInitialized(context, defaultRuntimeDir().absolutePath)
                } catch (fallbackError: Exception) {
                    logPluginError("Failed to initialize fallback runtime.", fallbackError)
                    return@execute
                }
            }
            rearmSchedulerOnStartup()
            startKeepAliveIfAllowed()
        }
    }

    @PluginMethod
    fun Init(call: PluginCall) {
        runAsync(call) { initializeServiceFromStorage() }
    }

    @PluginMethod
    fun Invoke(call: PluginCall) {
        val command = call.getString("command", "")?.trim()?.lowercase().orEmpty()
        val payload =
            AndroidPluginCommands.normalizeJSON(
                call.getString("payload_json", "{}")?.ifBlank { "{}" } ?: "{}",
            )
        if (AndroidPluginCommands.usesDedicatedExecutor(command)) {
            dispatchDedicatedCommand(call, command, payload)
            return
        }
        if (AndroidPluginCommands.usesSourceExecutor(command)) {
            dispatchSourceCommand(call, command, payload)
            return
        }
        when (command) {
            "probe.start" -> {
                try {
                    val taskId = JSONObject(payload).optString("task_id", "")
                    call.resolve(AndroidProbeStart.startProbe(context, payload, taskId))
                } catch (error: Exception) {
                    rejectWithLog(call, "Invoke(probe.start)", error)
                }
            }
            "probe.pause",
            "probe.cancel" -> {
                controlExecutor.execute {
                    try {
                        call.resolve(
                            JSObject(
                                AndroidPluginCommands.finalizeServiceResponse(
                                    context,
                                    CfstRuntime.service().invoke(command, payload),
                                ),
                            ),
                        )
                    } catch (error: Exception) {
                        rejectWithLog(call, "Invoke($command)", error)
                    }
                }
            }
            "bridge.trace" -> {
                executor.execute {
                    try {
                        call.resolve(JSObject(CfstRuntime.service().invoke(command, payload)))
                    } catch (error: Exception) {
                        rejectWithLog(call, "Invoke(bridge.trace)", error)
                    }
                }
            }
            "config.export",
            "archive.export",
            "results.export_csv",
            "debug.export",
            "diagnostics.export" -> {
                executor.execute {
                    try {
                        val response =
                            when (command) {
                                "config.export" ->
                                    AndroidExportFlow.exportConfig(context, payload) { request ->
                                        CfstRuntime.service().invoke(command, request)
                                    }
                                "archive.export" ->
                                    AndroidExportFlow.exportConfigArchive(context, payload) {
                                        request ->
                                        CfstRuntime.service().invoke(command, request)
                                    }
                                "results.export_csv" ->
                                    AndroidExportFlow.exportResultsCSV(context, payload) { request
                                        ->
                                        CfstRuntime.service().invoke(command, request)
                                    }
                                "debug.export" ->
                                    AndroidExportFlow.exportDebugLog(context, payload) { request ->
                                        CfstRuntime.service().invoke(command, request)
                                    }
                                else ->
                                    AndroidExportFlow.exportDiagnosticPackage(context, payload) {
                                        request ->
                                        CfstRuntime.service().invoke(command, request)
                                    }
                            }
                        call.resolve(JSObject(response))
                    } catch (error: Exception) {
                        rejectWithLog(call, "Invoke($command)", error)
                    }
                }
            }
            "storage.set" -> {
                executor.execute {
                    try {
                        call.resolve(
                            AndroidStorageDirectory.commandForDeprecatedChange(context) { runtimeDir
                                ->
                                CfstRuntime.service().initialize(runtimeDir)
                            },
                        )
                    } catch (error: Exception) {
                        rejectWithLog(call, "Invoke(storage.set)", error)
                    }
                }
            }
            "scheduler.run" -> {
                try {
                    call.resolve(AndroidProbeStart.startScheduledProbe(context, payload))
                } catch (error: Exception) {
                    rejectWithLog(call, "Invoke(scheduler.run)", error)
                }
            }
            "scheduler.refresh" -> runAsync(call) { SchedulerWorker.refresh(context) }
            else -> {
                runAsync(call, "Invoke($command)") {
                    val response = CfstRuntime.service().invoke(command, payload)
                    when (command) {
                        "config.save",
                        "archive.import",
                        "webdav.backup",
                        "webdav.restore",
                        "source_profiles.update_current",
                        "source_profiles.switch" ->
                            SchedulerWorker.scheduleFromStatus(context, response, requireOk = true)
                        "source_profiles.save",
                        "source_profiles.delete" -> {
                            try {
                                if (JSONObject(response).optBoolean("ok", false)) {
                                    SchedulerWorker.refresh(context)
                                }
                            } catch (_: Exception) {
                                // Keep profile mutation response untouched if status refresh fails.
                            }
                        }
                    }
                    response
                }
            }
        }
    }

    private fun dispatchDedicatedCommand(call: PluginCall, command: String, payload: String) {
        // Preserve service initialization order, then release the bridge queue before long COLO
        // work.
        executor.execute {
            coloExecutor.execute {
                try {
                    val response = CfstRuntime.service().invoke(command, payload)
                    call.resolve(
                        JSObject(AndroidPluginCommands.finalizeServiceResponse(context, response)),
                    )
                } catch (error: Exception) {
                    rejectWithLog(call, "Invoke($command)", error)
                }
            }
        }
    }

    private fun dispatchSourceCommand(call: PluginCall, command: String, payload: String) {
        // Offload slow network source preview/fetch so single-thread config/profile saves never
        // stall.
        executor.execute {
            sourceExecutor.execute {
                try {
                    val response = CfstRuntime.service().invoke(command, payload)
                    call.resolve(
                        JSObject(AndroidPluginCommands.finalizeServiceResponse(context, response)),
                    )
                } catch (error: Exception) {
                    rejectWithLog(call, "Invoke($command)", error)
                }
            }
        }
    }

    private fun rearmSchedulerOnStartup() {
        executor.execute {
            try {
                SchedulerWorker.refresh(context)
            } catch (error: Exception) {
                logPluginError("Failed to rearm Android scheduler on startup.", error)
            }
        }
    }

    @PluginMethod
    fun GetAppInfo(call: PluginCall) {
        call.resolve(
            AndroidPluginCommands.command(
                "APP_INFO_READY",
                AndroidAppInfo.appInfoPayload(context),
                AndroidLocalization.text("应用信息已读取。", "App information loaded."),
                true,
            ),
        )
    }

    @PluginMethod
    fun GetAndroidRuntimeStatus(call: PluginCall) {
        executor.execute {
            try {
                call.resolve(
                    JSObject(
                        AndroidPluginCommands.commandJSON(
                            "ANDROID_RUNTIME_STATUS",
                            androidRuntimeStatusPayload(),
                            AndroidLocalization.text(
                                "Android 运行时状态已读取。",
                                "Android runtime status loaded.",
                            ),
                            true,
                        ),
                    ),
                )
            } catch (error: Exception) {
                rejectWithLog(call, "GetAndroidRuntimeStatus", error)
            }
        }
    }

    @PluginMethod
    fun CheckBatteryOptimization(call: PluginCall) {
        executor.execute {
            try {
                call.resolve(
                    JSObject(
                        AndroidPluginCommands.commandJSON(
                            "ANDROID_BATTERY_STATUS",
                            batteryOptimizationPayload(),
                            AndroidLocalization.text(
                                "省电策略状态已读取。",
                                "Battery optimization status loaded.",
                            ),
                            true,
                        ),
                    ),
                )
            } catch (error: Exception) {
                rejectWithLog(call, "CheckBatteryOptimization", error)
            }
        }
    }

    @PluginMethod
    fun CheckKeepAliveStatus(call: PluginCall) {
        startKeepAliveIfAllowed()
        call.resolve(
            AndroidPluginCommands.command(
                "ANDROID_KEEP_ALIVE_STATUS",
                keepAlivePayload(),
                AndroidLocalization.text(
                    "通知栏保活状态已读取。",
                    "Notification-bar keep-alive status loaded.",
                ),
                true,
            ),
        )
    }

    @PluginMethod
    @Suppress("FunctionNaming", "LongMethod")
    fun ShowNotification(call: PluginCall) {
        val title = call.getString("title", "CFST") ?: "CFST"
        val body = call.getString("body", "").orEmpty()
        val manager = context.getSystemService(NotificationManager::class.java)
        if (manager == null) {
            call.resolve(
                AndroidPluginCommands.command(
                    "ANDROID_NOTIFICATION_UNAVAILABLE",
                    JSObject(),
                    AndroidLocalization.text(
                        "系统通知服务不可用。",
                        "System notification service is unavailable.",
                    ),
                    false,
                ),
            )
            return
        }
        val channelId = AndroidNotificationChannels.RESULTS_CHANNEL_ID
        val channel =
            NotificationChannel(
                channelId,
                AndroidNotificationChannels.resultsName(),
                NotificationManager.IMPORTANCE_HIGH,
            )
        val attributes =
            android.media.AudioAttributes.Builder()
                .setUsage(android.media.AudioAttributes.USAGE_NOTIFICATION)
                .build()
        channel.setSound(android.provider.Settings.System.DEFAULT_NOTIFICATION_URI, attributes)
        manager.createNotificationChannel(channel)
        val isTiramisuOrNewer =
            android.os.Build.VERSION.SDK_INT >= android.os.Build.VERSION_CODES.TIRAMISU
        // 短路求值：POST_NOTIFICATIONS 仅存在于 API 33+，低于该版本就不必查询。
        val lacksNotificationPermission =
            isTiramisuOrNewer &&
                ContextCompat.checkSelfPermission(
                    context,
                    Manifest.permission.POST_NOTIFICATIONS,
                ) != android.content.pm.PackageManager.PERMISSION_GRANTED
        if (lacksNotificationPermission) {
            val permissionRequired =
                AndroidPluginCommands.command(
                    "ANDROID_NOTIFICATION_PERMISSION_REQUIRED",
                    notificationPermissionPayload(),
                    AndroidLocalization.text(
                        "请先允许通知权限。",
                        "Please allow notification permission first.",
                    ),
                    false,
                )
            call.resolve(permissionRequired)
            return
        }
        val notification =
            NotificationCompat.Builder(context, channelId)
                .setSmallIcon(android.R.drawable.stat_notify_sync)
                .setContentTitle(title)
                .setContentText(body)
                .setStyle(NotificationCompat.BigTextStyle().bigText(body))
                .setAutoCancel(true)
                .setPriority(NotificationCompat.PRIORITY_HIGH)
                .build()
        manager.notify(
            (System.currentTimeMillis() and Int.MAX_VALUE.toLong()).toInt(),
            notification,
        )
        call.resolve(
            AndroidPluginCommands.command(
                "ANDROID_NOTIFICATION_SENT",
                JSObject(),
                AndroidLocalization.text("通知已发送。", "Notification sent."),
                true,
            ),
        )
    }

    @PluginMethod
    fun CheckNotificationPermission(call: PluginCall) {
        call.resolve(
            AndroidPluginCommands.command(
                "ANDROID_NOTIFICATION_PERMISSION",
                notificationPermissionPayload(),
                AndroidLocalization.text(
                    "通知权限状态已读取。",
                    "Notification permission status loaded.",
                ),
                true,
            ),
        )
    }

    @PluginMethod
    fun RequestNotificationPermission(call: PluginCall) {
        if (!notificationPermissionSupported() || notificationPermissionGranted()) {
            call.resolve(
                AndroidPluginCommands.command(
                    "ANDROID_NOTIFICATION_PERMISSION",
                    notificationPermissionPayload(),
                    AndroidLocalization.text("通知权限已允许。", "Notification permission granted."),
                    true,
                ),
            )
            return
        }
        val payload = notificationPermissionPayload()
        if (payload.getBoolean("can_request", false) != true) {
            call.resolve(
                AndroidPluginCommands.command(
                    "ANDROID_NOTIFICATION_PERMISSION",
                    payload,
                    payload.optString(
                        "message",
                        AndroidLocalization.text(
                            "通知权限未允许。",
                            "Notification permission not granted.",
                        ),
                    ),
                    false,
                ),
            )
            return
        }
        requestPermissionForAlias(
            AndroidNotificationPermissions.ALIAS,
            call,
            "notificationPermissionCallback",
        )
    }

    @PermissionCallback
    private fun notificationPermissionCallback(call: PluginCall?) {
        if (call == null) {
            return
        }
        val granted = notificationPermissionGranted()
        AndroidNotificationPermissions.recordRequestResult(context, granted)
        if (granted) {
            startKeepAliveIfAllowed()
        }
        call.resolve(
            AndroidPluginCommands.command(
                "ANDROID_NOTIFICATION_PERMISSION",
                notificationPermissionPayload(),
                if (granted) {
                    AndroidLocalization.text(
                        "通知权限已允许。",
                        "Notification permission granted.",
                    )
                } else {
                    AndroidLocalization.text(
                        "通知权限未允许，后台任务通知可能不可见。",
                        "Notification permission not granted; background task notifications may be hidden.",
                    )
                },
                granted,
            ),
        )
    }

    @PluginMethod
    fun OpenNotificationSettings(call: PluginCall) {
        try {
            AndroidNotificationPermissions.openSettings(context)
            call.resolve(
                AndroidPluginCommands.command(
                    "ANDROID_NOTIFICATION_SETTINGS_OPENED",
                    notificationPermissionPayload(),
                    AndroidLocalization.text(
                        "已打开 Android 通知权限设置。",
                        "Android notification settings opened.",
                    ),
                    true,
                ),
            )
        } catch (error: Exception) {
            rejectWithLog(call, "OpenNotificationSettings", error)
        }
    }

    @PluginMethod
    fun SetKeepAliveEnabled(call: PluginCall) {
        try {
            val enabled = call.getBoolean("enabled", true) == true
            val data = AndroidKeepAliveState.setEnabled(context, enabled)
            call.resolve(
                AndroidPluginCommands.command(
                    "ANDROID_KEEP_ALIVE_UPDATED",
                    data,
                    data.optString(
                        "message",
                        AndroidLocalization.text(
                            "通知栏保活状态已更新。",
                            "Notification-bar keep-alive status updated.",
                        ),
                    ),
                    true,
                ),
            )
        } catch (error: Exception) {
            rejectWithLog(call, "SetKeepAliveEnabled", error)
        }
    }

    @Suppress("FunctionNaming")
    @PluginMethod
    fun GetSystemTheme(call: PluginCall) {
        val data = JSObject().apply { put("dark", AndroidSurfaceTheme.isSystemDark(context)) }
        call.resolve(
            AndroidPluginCommands.command(
                "ANDROID_SYSTEM_THEME",
                data,
                AndroidLocalization.text(
                    "系统主题状态已读取。",
                    "System theme status loaded.",
                ),
                true,
            ),
        )
    }

    fun notifySystemThemeChanged(dark: Boolean) {
        val data = JSObject().apply { put("dark", dark) }
        notifyListeners("system:theme_changed", data)
    }

    @PluginMethod
    fun SetSurfaceTheme(call: PluginCall) {
        try {
            val dark = call.getBoolean("dark", false) == true
            val followSystem = call.getBoolean("followSystem")
            if (followSystem != null) {
                AndroidSurfaceTheme.setSurfaceTheme(context, dark, followSystem)
            } else {
                AndroidSurfaceTheme.setDark(context, dark)
            }
            bridge.executeOnMainThread { (activity as? MainActivity)?.refreshSurfaceColors() }
            val message =
                AndroidLocalization.text(
                    "原生窗口底色已同步当前主题。",
                    "Native window background synced with the current theme.",
                )
            val data =
                AndroidPluginCommands.command(
                    "ANDROID_SURFACE_THEME_UPDATED",
                    JSObject(),
                    message,
                    true,
                )
            call.resolve(data)
        } catch (error: Exception) {
            rejectWithLog(call, "SetSurfaceTheme", error)
        }
    }

    @Suppress("FunctionNaming")
    @PluginMethod
    fun SetLanguage(call: PluginCall) {
        try {
            val locale =
                call.getString("locale") ?: call.getString("language") ?: call.getString("mode")
            AndroidLocalization.setLocale(context, locale)
            AndroidNotificationChannels.refreshAll(context)
            AndroidKeepAliveForegroundService.refreshIfRunning(context)
            val data = JSObject()
            data.put("locale", AndroidLocalization.currentLocale())
            data.put("english", AndroidLocalization.isEnglish())
            call.resolve(
                AndroidPluginCommands.command(
                    "ANDROID_LANGUAGE_UPDATED",
                    data,
                    AndroidLocalization.text("原生界面语言已同步。", "Native language synced."),
                    true,
                ),
            )
        } catch (error: Exception) {
            rejectWithLog(call, "SetLanguage", error)
        }
    }

    @Suppress("FunctionNaming")
    @PluginMethod
    fun SetIdleTimerDisabled(call: PluginCall) {
        try {
            val enabled = call.getBoolean("enabled", false) == true
            bridge.executeOnMainThread {
                (activity as? MainActivity)?.setKeepScreenOnEnabled(enabled)
            }
            val data = JSObject().apply { put("enabled", enabled) }
            call.resolve(
                AndroidPluginCommands.command(
                    "ANDROID_IDLE_TIMER_UPDATED",
                    data,
                    AndroidLocalization.text(
                        "屏幕常亮状态已同步。",
                        "Screen keep-awake state synced.",
                    ),
                    true,
                ),
            )
        } catch (error: Exception) {
            rejectWithLog(call, "SetIdleTimerDisabled", error)
        }
    }

    @Suppress("FunctionNaming")
    @PluginMethod
    fun SetBackIntercept(call: PluginCall) {
        val enabled = call.getBoolean("enabled", false) == true
        (activity as? MainActivity)?.setCanInterceptBack(enabled)
        val data = JSObject().apply { put("enabled", enabled) }
        call.resolve(
            AndroidPluginCommands.command(
                "ANDROID_BACK_INTERCEPT_UPDATED",
                data,
                AndroidLocalization.text("返回拦截状态已同步。", "Back interception state synced."),
                true,
            ),
        )
    }

    @PluginMethod
    fun OpenBatteryOptimizationSettings(call: PluginCall) {
        executor.execute {
            try {
                val mode = call.getString("mode", "request")
                openBatteryOptimizationSettings(mode)
                val data = batteryOptimizationPayload()
                data.put("mode", mode?.trim().orEmpty())
                call.resolve(
                    AndroidPluginCommands.command(
                        "ANDROID_BATTERY_SETTINGS_OPENED",
                        data,
                        AndroidLocalization.text(
                            "已打开 Android 省电策略设置。",
                            "Android battery optimization settings opened.",
                        ),
                        true,
                    ),
                )
            } catch (error: Exception) {
                rejectWithLog(call, "OpenBatteryOptimizationSettings", error)
            }
        }
    }

    @PluginMethod
    fun CheckForUpdates(call: PluginCall) {
        sourceExecutor.execute {
            try {
                val response =
                    AndroidPluginCommands.commandJSON(
                        "UPDATE_CHECK_OK",
                        AndroidUpdateRelease.checkForUpdatesPayload(appVersion()),
                        AndroidLocalization.text("更新检查完成。", "Update check completed."),
                        true,
                    )
                call.resolve(
                    JSObject(AndroidPluginCommands.finalizeServiceResponse(context, response)),
                )
            } catch (error: Exception) {
                rejectWithLog(call, "CheckForUpdates", error)
            }
        }
    }

    @PluginMethod
    fun DownloadAndInstallUpdate(call: PluginCall) {
        updateExecutor.execute {
            try {
                val listener =
                    AndroidUpdateDownloads.DownloadProgressListener { bytesRead, totalBytes, percent
                        ->
                        val payload = JSObject()
                        payload.put("bytes_read", bytesRead)
                        payload.put("total_bytes", totalBytes)
                        payload.put("percent", percent)
                        val envelope = JSObject()
                        envelope.put("event", "update.progress")
                        envelope.put("schema_version", "cfst-gui-event-v2")
                        envelope.put("task_id", "")
                        envelope.put("seq", 0)
                        envelope.put("ts", "")
                        envelope.put("payload", payload)
                        notifyListeners("probe:event", envelope)
                    }
                call.resolve(
                    AndroidUpdateInstallFlow.commandForDownloadAndInstall(
                        context,
                        appVersion(),
                        listener,
                    ),
                )
            } catch (error: Exception) {
                call.reject(error.message, error)
            }
        }
    }

    @PluginMethod
    fun OpenReleasePage(call: PluginCall) {
        try {
            call.resolve(AndroidExternalNavigation.openReleasePageCommand(context))
        } catch (error: Exception) {
            call.reject(error.message, error)
        }
    }

    @PluginMethod
    @Suppress("FunctionNaming", "LongMethod")
    fun OpenLogDirectory(call: PluginCall) {
        try {
            val payload = JSONObject(call.data.toString())
            val config =
                payload.optJSONObject("config")
                    ?: payload.optJSONObject("config_snapshot")
                    ?: payload.optJSONObject("configSnapshot")
            val exportConfig = config?.optJSONObject("export")
            val targetUri =
                listOf(
                        payload.optString("target_uri"),
                        payload.optString("targetUri"),
                        payload.optString("uri"),
                        exportConfig?.optString("target_uri").orEmpty(),
                        exportConfig?.optString("targetUri").orEmpty(),
                    )
                    .firstOrNull { it.isNotBlank() }
                    .orEmpty()
            if (targetUri.isBlank()) {
                call.resolve(
                    AndroidPluginCommands.command(
                        "LOG_DIRECTORY_EXPORT_TARGET_REQUIRED",
                        null,
                        AndroidLocalization.text(
                            "请先选择 Android SAF 导出目录或导出诊断包。",
                            "Select an Android SAF export directory or export a diagnostics package first.",
                        ),
                        false,
                    ),
                )
            } else {
                val permissionError =
                    AndroidStorageBridge.checkExportTreePermissionError(context, targetUri)
                if (permissionError != null) {
                    call.resolve(
                        AndroidPluginCommands.command(
                            "LOG_DIRECTORY_EXPORT_TARGET_PERMISSION_LOST",
                            null,
                            permissionError,
                            false,
                        ),
                    )
                    return
                }
                val data =
                    JSObject().apply {
                        put("target_uri", targetUri)
                        put("uri", targetUri)
                    }
                call.resolve(
                    AndroidPluginCommands.command(
                        "LOG_DIRECTORY_EXPORT_TARGET",
                        data,
                        AndroidLocalization.text(
                            "已定位 Android SAF 导出目录。",
                            "Android SAF export directory located.",
                        ),
                        true,
                    ),
                )
            }
        } catch (error: Exception) {
            rejectWithLog(call, "OpenLogDirectory", error)
        }
    }

    @PluginMethod
    fun OpenPath(call: PluginCall) {
        executor.execute {
            try {
                call.resolve(
                    AndroidExternalNavigation.openPathCommand(
                        context,
                        call.getString("targetPath", ""),
                    ),
                )
            } catch (error: Exception) {
                call.reject(error.message, error)
            }
        }
    }

    @PluginMethod
    @Suppress("FunctionNaming", "LongMethod")
    fun SelectPath(call: PluginCall) {
        val mode = AndroidPathSelection.normalizeMode(call.getString("mode", ""))
        if (AndroidPathSelection.isStorageDirMode(mode)) {
            val data = JSObject()
            data.put("canceled", false)
            data.put("mode", mode)
            data.put("path", defaultRuntimeDir().absolutePath)
            data.put("directory", defaultRuntimeDir().absolutePath)
            call.resolve(
                AndroidPluginCommands.command(
                    "PATH_SELECTION_DEPRECATED",
                    data,
                    AndroidLocalization.text(
                        "当前版本不再支持自定义储存目录，Android 固定使用应用私有目录。",
                        "Custom storage directories are no longer supported in this version;" +
                            "Android always uses the app-private directory.",
                    ),
                    true,
                ),
            )
            return
        }
        val intent =
            AndroidPathSelection.pickerIntent(
                mode,
                call.getString(
                    "defaultFileName",
                    call.getString("default_file_name", "result.csv"),
                ),
                AndroidPayloads.firstNonEmpty(
                    call.getString("current_path", ""),
                    call.getString("currentPath", ""),
                ),
            )
        synchronized(this) {
            if (pendingSelectPathCall != null) {
                call.reject(
                    AndroidLocalization.text(
                        "已有系统文件选择正在进行。",
                        "A system file selection is already in progress.",
                    ),
                )
                return
            }
            pendingSelectPathCall = call
        }
        try {
            val launcher =
                selectPathLauncher
                    ?: error(
                        AndroidLocalization.text(
                            "系统文件选择器尚未初始化。",
                            "The system file picker is not initialized yet.",
                        ),
                    )
            launcher.launch(intent)
        } catch (error: Exception) {
            synchronized(this) {
                if (pendingSelectPathCall === call) {
                    pendingSelectPathCall = null
                }
            }
            call.reject(error.message, error)
        }
    }

    fun handleSelectPathResult(call: PluginCall?, result: ActivityResult) {
        if (call == null) {
            return
        }
        executor.execute {
            try {
                call.resolve(
                    AndroidPathSelectionResults.commandForResult(
                        context,
                        call.getString("mode", ""),
                        result.resultCode,
                        result.data,
                    ),
                )
            } catch (error: Exception) {
                call.reject(error.message, error)
            }
        }
    }

    private fun initializeServiceFromStorage(): String {
        val bootstrap = AndroidStorageState.readStorageBootstrap(context)
        val runtimeDir = AndroidStorageState.resolveRuntimeDirectory(context, bootstrap)
        return CfstRuntime.service().initialize(runtimeDir)
    }

    private fun androidRuntimeStatusPayload(): JSObject {
        return AndroidRuntimeStatus.payload(
            CfstRuntime.service(),
            isProbeForegroundServiceRunning(),
            batteryOptimizationPayload(),
            keepAlivePayload(),
        )
    }

    private fun batteryOptimizationPayload(): JSObject {
        return AndroidBatterySettings.statusPayload(context)
    }

    private fun keepAlivePayload(): JSObject {
        return AndroidKeepAliveState.statusPayload(context)
    }

    private fun notificationPermissionPayload(): JSObject {
        if (notificationPermissionGranted()) {
            AndroidNotificationPermissions.clearRequestHistory(context)
        }
        return AndroidNotificationPermissions.statusPayload(
            context,
            getPermissionState(AndroidNotificationPermissions.ALIAS).toString(),
            activity,
        )
    }

    private fun notificationPermissionSupported(): Boolean {
        return AndroidNotificationPermissions.supported()
    }

    private fun notificationPermissionGranted(): Boolean {
        return AndroidNotificationPermissions.granted(context)
    }

    private fun defaultRuntimeDir(): File {
        return AndroidStorageState.defaultRuntimeDir(context)
    }

    private fun openBatteryOptimizationSettings(mode: String?) {
        AndroidBatterySettings.openSettings(context, mode)
    }

    private fun startKeepAliveIfAllowed() {
        AndroidKeepAliveState.startIfAllowed(context)
    }

    private fun isProbeForegroundServiceRunning(): Boolean {
        return ProbeForegroundService.isForegroundRunning()
    }

    private fun runAsync(call: PluginCall, traceAction: String = "runAsync", action: () -> String) {
        executor.execute {
            try {
                call.resolve(
                    JSObject(AndroidPluginCommands.finalizeServiceResponse(context, action())),
                )
            } catch (error: Exception) {
                rejectWithLog(call, traceAction, error)
            }
        }
    }

    private fun rejectWithLog(call: PluginCall, action: String, error: Exception) {
        logPluginError("Plugin action failed: $action", error)
        if (action != "Invoke(bridge.trace)") {
            bridgeTrace(
                "invoke.reject",
                mapOf("action" to action, "error_type" to error.javaClass.simpleName),
            )
        }
        call.reject(error.message, error)
    }

    private fun bridgeTrace(event: String, fields: Map<String, String>) {
        if (!BRIDGE_TRACE_ENABLED || !CfstRuntime.hasService) {
            return
        }
        try {
            val entry = JSONObject()
            entry.put("source", "android")
            entry.put("event", event)
            for ((key, value) in fields) {
                entry.put(key, value)
            }
            CfstRuntime.service().invoke("bridge.trace", entry.toString())
        } catch (_: Exception) {
            // 桥接追踪必须弱失败：绝不阻断主命令链路。
        }
    }

    private fun logPluginError(message: String, error: Throwable) {
        Log.e(TAG, message, error)
    }

    private fun appVersion(): String {
        return AndroidAppInfo.appVersion(context)
    }

    companion object {
        private const val TAG = "CfstPlugin"
        const val BRIDGE_TRACE_ENABLED = true
        val EXPORT_DIRECTORY_PERMISSION_LOST_MESSAGE: String
            get() = AndroidTargetOpener.EXPORT_DIRECTORY_PERMISSION_LOST_MESSAGE

        val EXPORT_DIRECTORY_OPEN_ERROR_MESSAGE: String
            get() = AndroidTargetOpener.EXPORT_DIRECTORY_OPEN_ERROR_MESSAGE
    }
}
