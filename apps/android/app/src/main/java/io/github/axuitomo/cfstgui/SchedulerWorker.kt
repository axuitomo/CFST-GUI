package io.github.axuitomo.cfstgui

import android.content.Context
import android.util.Log
import androidx.work.ExistingWorkPolicy
import androidx.work.OneTimeWorkRequest
import androidx.work.WorkManager
import androidx.work.Worker
import androidx.work.WorkerParameters
import java.time.Duration
import java.time.Instant
import java.time.OffsetDateTime
import java.util.concurrent.TimeUnit
import org.json.JSONObject

class SchedulerWorker(context: Context, workerParams: WorkerParameters) :
    Worker(context, workerParams) {
    override fun doWork(): Result {
        val context = applicationContext
        AndroidLocalization.initialize(context)
        var runtimeInitialized = false
        return try {
            // Do NOT call setForegroundAsync() here: on Android 14+ / targetSdk 34+
            // WorkManager's SystemForegroundService can start with an empty
            // foregroundServiceType on a cold start, which the system rejects with
            // InvalidForegroundServiceTypeException. The scheduled probe instead runs
            // inside our own ProbeForegroundService, which declares dataSync and calls
            // startForeground with the correct type. The worker only needs to survive
            // long enough to hand off to that service.
            ensureRuntimeInitialized(context)
            runtimeInitialized = true
            val serviceIntent = ProbeForegroundService.startScheduledIntent(context)
            context.startForegroundService(serviceIntent)
            Result.success()
        } catch (error: IllegalStateException) {
            val message =
                if (AndroidProbeStart.isForegroundServiceStartNotAllowedError(error)) {
                    Log.w(
                        TAG,
                        "Android blocked scheduled foreground service start in background; " +
                            "battery optimization exemption is recommended.",
                        error,
                    )
                    AndroidLocalization.text(
                        "Android 拦截了后台定时任务启动（可能是未放行省电策略，或 Android 15+ 当日 dataSync 配额已耗尽）。",
                        "Android blocked starting the scheduled background task (battery " +
                            "optimization may be restricted, or the Android 15+ daily dataSync " +
                            "quota may be exhausted).",
                    )
                } else {
                    Log.e(TAG, "Android scheduled probe failed due to illegal service state", error)
                    AndroidLocalization.text(
                        "Android 定时任务服务状态异常，无法启动：",
                        "Android scheduled task service state error: ",
                    ) + error.message.orEmpty()
                }
            if (runtimeInitialized) {
                rearmSchedulerAfterFailure(context, message)
            }
            Result.failure()
        } catch (error: SecurityException) {
            Log.e(TAG, "Android scheduled probe denied foreground service permission", error)
            val message =
                AndroidLocalization.text(
                    "Android 拒绝了前台服务权限，定时任务未能启动。",
                    "Android denied foreground service permission; scheduled task could not start.",
                )
            if (runtimeInitialized) {
                rearmSchedulerAfterFailure(context, message)
            }
            Result.failure()
        } catch (error: Exception) {
            Log.e(TAG, "Android scheduled probe failed", error)
            val message =
                AndroidLocalization.text(
                    "Android 定时任务启动失败：",
                    "Android scheduled task failed to start: ",
                ) + (error.message ?: error.javaClass.simpleName)
            if (runtimeInitialized) {
                rearmSchedulerAfterFailure(context, message)
            }
            Result.failure()
        }
    }

    private fun rearmSchedulerAfterFailure(context: Context, failureMessage: String) {
        try {
            val attempt = incrementStartFailureRetries(context)
            val retryDelay = retryDelayForAttempt(attempt)
            val response =
                CfstRuntime.service()
                    .invoke(
                        "scheduler.refresh",
                        failureRefreshPayload(
                            failureMessage,
                            preserveDue = retryDelay != null,
                        ),
                    )
            if (retryDelay == null && isOkResponse(response)) {
                clearStartFailureRetries(context)
            }
            scheduleFromStatus(
                context,
                response,
                minDelayMs = FAILURE_RETRY_MIN_DELAY_MS,
                overrideDelayMs = retryDelay,
            )
        } catch (_: Exception) {
            // Keep WorkManager failure handling simple; scheduler can be rearmed on next config
            // save/app launch.
            Log.w(TAG, "Failed to re-arm Android scheduler after probe failure")
        }
    }

    internal sealed interface SchedulePlan {
        data object Cancel : SchedulePlan

        data object Keep : SchedulePlan

        data class Delay(val millis: Long) : SchedulePlan
    }

    companion object {
        private const val TAG = "SchedulerWorker"
        private const val UNIQUE_WORK_NAME = "cfst-android-scheduler"
        private const val PREFS_NAME = "cfst_android_scheduler"
        private const val KEY_RETRY_COUNT = "start_failure_retry_count"
        internal const val FAILURE_RETRY_MIN_DELAY_MS = 60_000L
        private val START_FAILURE_RETRY_BACKOFF_MS = longArrayOf(60_000L, 5 * 60_000L, 15 * 60_000L)
        internal const val START_FAILED_STAGE = "start_failed"
        internal const val SKIPPED_STAGE = "skipped"

        internal fun isOkResponse(raw: String?): Boolean =
            try {
                !raw.isNullOrBlank() && JSONObject(raw).optBoolean("ok", false)
            } catch (_: Exception) {
                false
            }

        internal fun retryDelayForAttempt(attempt: Int): Long? =
            if (attempt in 1..START_FAILURE_RETRY_BACKOFF_MS.size) {
                START_FAILURE_RETRY_BACKOFF_MS[attempt - 1]
            } else {
                null
            }

        private fun incrementStartFailureRetries(context: Context): Int =
            synchronized(this) {
                val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
                val next = prefs.getInt(KEY_RETRY_COUNT, 0) + 1
                prefs.edit().putInt(KEY_RETRY_COUNT, next).commit()
                next
            }

        @JvmStatic
        fun clearStartFailureRetries(context: Context) {
            synchronized(this) {
                context
                    .getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
                    .edit()
                    .remove(KEY_RETRY_COUNT)
                    .commit()
            }
        }

        internal fun failureRefreshPayload(
            message: String,
            stage: String = START_FAILED_STAGE,
            preserveDue: Boolean = true,
        ): String {
            val obj = JSONObject().put("failure_stage", stage).put("failure_message", message)
            if (!preserveDue) {
                obj.put("preserve_due", false)
            }
            return obj.toString()
        }

        internal fun resolveSchedulePlan(
            response: String?,
            now: Instant = Instant.now(),
            requireOk: Boolean = false,
            minDelayMs: Long = 0L,
            overrideDelayMs: Long? = null,
        ): SchedulePlan =
            resolvePlanForStatus(
                extractSchedulerStatus(response, requireOk),
                now,
                minDelayMs,
                overrideDelayMs,
            )

        private fun ensureRuntimeInitialized(context: Context) {
            CfstRuntime.ensureInitialized(
                context,
                AndroidStorageState.defaultRuntimeDir(context).absolutePath,
            )
        }

        @JvmStatic
        fun refresh(context: Context): String {
            ensureRuntimeInitialized(context)
            val response = CfstRuntime.service().invoke("scheduler.refresh", "{}")
            scheduleFromStatus(context, response)
            return response
        }

        @JvmStatic
        fun cancel(context: Context) {
            WorkManager.getInstance(context).cancelUniqueWork(UNIQUE_WORK_NAME)
        }

        private fun enqueue(context: Context, delayMs: Long) {
            val request =
                OneTimeWorkRequest.Builder(SchedulerWorker::class.java)
                    .setInitialDelay(delayMs, TimeUnit.MILLISECONDS)
                    .build()
            WorkManager.getInstance(context)
                .enqueueUniqueWork(UNIQUE_WORK_NAME, ExistingWorkPolicy.REPLACE, request)
        }

        @JvmStatic
        @JvmOverloads
        fun scheduleFromStatus(
            context: Context,
            response: String?,
            requireOk: Boolean = false,
            minDelayMs: Long = 0L,
            overrideDelayMs: Long? = null,
        ) {
            try {
                val now = Instant.now()
                val status = extractSchedulerStatus(response, requireOk)
                if (status != null) {
                    val enabled = status.optBoolean("enabled", false)
                    AndroidKeepAliveState.recordSchedulerStatus(
                        context,
                        enabled,
                        effectiveNextRunAtForStatus(status, now, overrideDelayMs),
                        status.optString("next_run_level", ""),
                    )
                    if (requireOk && enabled) {
                        AndroidKeepAliveState.startIfAllowed(context)
                    }
                }
                val plan =
                    resolvePlanForStatus(
                        status,
                        now,
                        minDelayMs,
                        overrideDelayMs,
                    )
                when (plan) {
                    SchedulePlan.Keep -> return
                    SchedulePlan.Cancel -> cancel(context)
                    is SchedulePlan.Delay -> enqueue(context, plan.millis)
                }
            } catch (error: org.json.JSONException) {
                Log.e(
                    TAG,
                    "Failed to parse Android scheduler status; keeping existing schedule",
                    error,
                )
            } catch (error: java.time.DateTimeException) {
                Log.e(TAG, "Failed to parse Android scheduler next_run_at", error)
                if (!requireOk) {
                    cancel(context)
                }
            } catch (error: Exception) {
                Log.e(TAG, "Failed to schedule Android worker; keeping existing schedule", error)
            }
        }
    }
}

internal fun extractSchedulerStatus(
    response: String?,
    requireOk: Boolean = false,
): JSONObject? {
    if (response.isNullOrBlank()) {
        return null
    }
    val command = JSONObject(AndroidPluginCommands.normalizeJSON(response))
    val data = command.optJSONObject("data")
    val status =
        when {
            data != null && data.has("scheduler_status") -> data.optJSONObject("scheduler_status")
            requireOk -> null
            else -> data
        }
    return if (requireOk && !command.optBoolean("ok", false)) null else status
}

internal fun effectiveNextRunAtForStatus(
    status: JSONObject,
    now: Instant,
    overrideDelayMs: Long?,
): String {
    val nextRunAt = status.optString("next_run_at", "")
    return if (
        status.optBoolean("enabled", false) && overrideDelayMs != null && nextRunAt.isNotBlank()
    ) {
        now.plusMillis(overrideDelayMs).toString()
    } else {
        nextRunAt
    }
}

private fun resolvePlanForStatus(
    status: JSONObject?,
    now: Instant,
    minDelayMs: Long,
    overrideDelayMs: Long?,
): SchedulerWorker.SchedulePlan {
    val nextRunAt = status?.optString("next_run_at", "")?.trim().orEmpty()
    return when {
        status == null -> SchedulerWorker.SchedulePlan.Keep
        !status.optBoolean("enabled", false) || nextRunAt.isEmpty() ->
            SchedulerWorker.SchedulePlan.Cancel
        overrideDelayMs != null -> SchedulerWorker.SchedulePlan.Delay(overrideDelayMs)
        else -> {
            val effectiveMinDelayMs =
                if (
                    minDelayMs == 0L &&
                        status.optString("workflow_stage", "") == SchedulerWorker.START_FAILED_STAGE
                ) {
                    SchedulerWorker.FAILURE_RETRY_MIN_DELAY_MS
                } else {
                    minDelayMs
                }
            SchedulerWorker.SchedulePlan.Delay(
                maxOf(
                    effectiveMinDelayMs,
                    Duration.between(now, OffsetDateTime.parse(nextRunAt).toInstant()).toMillis(),
                ),
            )
        }
    }
}
