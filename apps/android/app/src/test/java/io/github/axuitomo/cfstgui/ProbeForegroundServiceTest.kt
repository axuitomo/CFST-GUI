package io.github.axuitomo.cfstgui

import android.app.Notification
import android.app.NotificationManager
import android.content.Context
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executor
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

// 常驻通知的阶段汇总行为:立即显示、作为第二行黏在后续进度/测速通知上、
// 被下一段汇总替换、换任务时清空。事件走 CfstRuntime,与真机同一条分发路径。
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class ProbeForegroundServiceTest {
    @Test
    fun stageSummaryShowsFunnelWithStageTitle() {
        withRunningForegroundService("task-1") {
            val firstStagePayload =
                stageSummaryPayload("stage1_tcp", 4, 6, reasonEntry("TCP 无响应", 6), 12_000L)
            emit("task-1", "probe.stage_summary", firstStagePayload)

            assertEquals("TCP测延迟汇总", lastTitle())
            assertEquals("输入 10 → 通过 4 / 淘汰 6（TCP 无响应 6），耗时 12 秒。", lastText())
        }
    }

    @Test
    fun stageSummarySticksAsSecondLineUntilTheNextSummary() {
        withRunningForegroundService("task-1") {
            val firstStagePayload =
                stageSummaryPayload("stage1_tcp", 4, 6, reasonEntry("TCP 无响应", 6), 12_000L)
            emit("task-1", "probe.stage_summary", firstStagePayload)
            val firstSummary = lastText()

            // 阶段汇总的下一条事件是下一阶段的进度(毫秒级),不黏住就等于看不到汇总。
            emit("task-1", "probe.progress", progressPayload("stage2_trace"))
            assertEquals("已处理 5/10，通过 3，失败 2。\n上一阶段：$firstSummary", lastText())

            // 展开态(BigTextStyle)必须能看到同一行汇总,否则折叠态只剩实时进度。
            assertEquals(lastText(), lastBigText())

            emit("task-1", "probe.speed", speedPayload())
            assertEquals("1.1.1.1 当前 12.35 MB/s，均速 8.90 MB/s。\n上一阶段：$firstSummary", lastText())

            // 下一段汇总替换上一段,之后黏的是新汇总。
            val nextStagePayload =
                stageSummaryPayload("stage2_trace", 2, 2, reasonEntry("状态码不匹配", 2), 3_000L)
            emit("task-1", "probe.stage_summary", nextStagePayload)
            val secondSummary = lastText()
            assertEquals("追踪探测汇总", lastTitle())
            assertEquals("输入 4 → 通过 2 / 淘汰 2（状态码不匹配 2），耗时 3 秒。", secondSummary)

            emit("task-1", "probe.progress", progressPayload("stage3_get"))
            assertEquals("已处理 5/10，通过 3，失败 2。\n上一阶段：$secondSummary", lastText())

            // 终态通知只报结果,不再拖第二行。
            emit("task-1", "probe.completed", JSONObject().put("result_count", 7))
            assertEquals("任务完成，可用结果 7 条。", lastText())
        }
    }

    @Test
    fun newTaskDropsThePreviousStageSummary() {
        withRunningForegroundService("task-1") {
            val firstStagePayload =
                stageSummaryPayload("stage1_tcp", 4, 6, reasonEntry("TCP 无响应", 6), 12_000L)
            emit("task-1", "probe.stage_summary", firstStagePayload)

            emit("task-2", "probe.progress", progressPayload("stage1_tcp"))
            assertEquals("已处理 5/10，通过 3，失败 2。", lastText())
            assertFalse(lastText().contains("上一阶段"))

            // 新任务自己的汇总照常显示并黏住。
            val taskTwoStagePayload =
                stageSummaryPayload("stage1_tcp", 1, 7, reasonEntry("TCP 无响应", 7), 9_000L)
            emit("task-2", "probe.stage_summary", taskTwoStagePayload)
            emit("task-2", "probe.speed", speedPayload())
            assertEquals(
                "1.1.1.1 当前 12.35 MB/s，均速 8.90 MB/s。\n上一阶段：输入 8 → 通过 1 / 淘汰 7（TCP 无响应 7），耗时 9 秒。",
                lastText(),
            )
        }
    }

    @Test
    fun overlappingStartsDoNotClobberTaskOrStopActiveForegroundService() {
        val context = RuntimeEnvironment.getApplication()
        val firstStarted = CountDownLatch(1)
        val allowFinish = CountDownLatch(1)
        val firstDone = CountDownLatch(1)
        val executor = Executors.newSingleThreadExecutor()
        val invokedCommands = CopyOnWriteArrayList<Pair<String, String>>()
        val rearmedCount = CopyOnWriteArrayList<String>()

        ProbeForegroundService.serviceRuntime =
            object : ProbeForegroundService.ServiceRuntime {
                override fun hasRunningOrPausedTask(): Boolean = false

                override fun executor(): Executor = executor

                override fun invoke(command: String, payloadJSON: String): String {
                    invokedCommands.add(command to payloadJSON)
                    if (command == "probe.run") {
                        firstStarted.countDown()
                        assertTrue(allowFinish.await(TEST_TIMEOUT_SECONDS, TimeUnit.SECONDS))
                        return """{"ok":true,"task_id":"task-1",""" +
                            """"data":{"android_export_status":"written","results":[]}}"""
                    }
                    return """{"ok":true}"""
                }

                override fun copyProbeExportToURI(
                    context: Context,
                    responseJSON: String,
                    exportURI: String,
                ): String = responseJSON

                override fun emitSyntheticProbeEvent(
                    taskId: String?,
                    event: String,
                    payload: JSONObject?,
                ) = Unit

                override fun scheduleFromStatus(
                    context: Context,
                    statusResponse: String,
                    minDelayMs: Long,
                ) {
                    rearmedCount.add(statusResponse)
                }
            }

        val controller = Robolectric.buildService(ProbeForegroundService::class.java).create()
        val service = controller.get()
        try {
            assertTrue(ProbeForegroundService.markStartQueuedIfIdle())
            service.onStartCommand(
                ProbeForegroundService.startIntent(
                    context,
                    """{"task_id":"task-1"}""",
                    "content://tree/primary/export",
                ),
                0,
                1,
            )
            assertTrue(firstStarted.await(TEST_TIMEOUT_SECONDS, TimeUnit.SECONDS))
            emit("task-1", "probe.progress", progressPayload("stage1_tcp"))
            val liveTextBeforeOverlap = lastText()
            assertTrue(ProbeForegroundService.isForegroundRunning())

            // Overlapping manual/scheduled starts must be ignored without stopping foreground.
            assertFalse(ProbeForegroundService.markStartQueuedIfIdle())
            service.onStartCommand(
                ProbeForegroundService.startIntent(context, """{"task_id":"task-2"}""", ""),
                0,
                2,
            )
            service.onStartCommand(
                ProbeForegroundService.startScheduledIntent(context, manual = true),
                0,
                SCHEDULED_OVERLAP_START_ID + 1,
            )
            service.onStartCommand(
                ProbeForegroundService.startScheduledIntent(context),
                0,
                SCHEDULED_OVERLAP_START_ID,
            )

            assertTrue(ProbeForegroundService.isForegroundRunning())
            assertFalse(shadowOf(service).isStoppedBySelf)
            assertFalse(shadowOf(service).isForegroundStopped)
            assertEquals(liveTextBeforeOverlap, lastText())
            assertEquals(1, invokedCommands.count { it.first == "probe.run" })
            assertEquals(0, invokedCommands.count { it.first == "scheduler.run" })
            assertEquals(1, rearmedCount.size)
            val skipRefresh =
                invokedCommands.firstOrNull { it.first == "scheduler.refresh" }
                    ?: error("expected scheduler.refresh on skipped scheduled start")
            val skipPayload = JSONObject(skipRefresh.second)
            assertEquals(SchedulerWorker.SKIPPED_STAGE, skipPayload.getString("failure_stage"))
            assertTrue(skipPayload.getString("failure_message").isNotBlank())

            allowFinish.countDown()
            executor.submit { firstDone.countDown() }
            assertTrue(firstDone.await(TEST_TIMEOUT_SECONDS, TimeUnit.SECONDS))

            assertFalse(ProbeForegroundService.isForegroundRunning())
            assertTrue(shadowOf(service).isStoppedBySelf)
            val recordExport =
                invokedCommands.firstOrNull { it.first == "probe.record_export" }
                    ?: error("expected probe.record_export to be invoked")
            assertEquals("task-1", JSONObject(recordExport.second).getString("task_id"))
        } finally {
            allowFinish.countDown()
            executor.shutdownNow()
            controller.destroy()
            ProbeForegroundService.serviceRuntime = ProbeForegroundService.defaultRuntime
        }
    }

    @Test
    fun onTimeoutStopsForegroundEmitsFailureAndCancelsRuntime() {
        val context = RuntimeEnvironment.getApplication()
        val firstStarted = CountDownLatch(1)
        val allowFinish = CountDownLatch(1)
        val cancelInvoked = CountDownLatch(1)
        val executor = Executors.newSingleThreadExecutor()
        val syntheticEvents = CopyOnWriteArrayList<Triple<String?, String, JSONObject?>>()

        ProbeForegroundService.serviceRuntime =
            object : ProbeForegroundService.ServiceRuntime {
                override fun hasRunningOrPausedTask(): Boolean = false

                override fun executor(): Executor = executor

                override fun invoke(command: String, payloadJSON: String): String {
                    if (command == "probe.run") {
                        firstStarted.countDown()
                        allowFinish.await(TEST_TIMEOUT_SECONDS, TimeUnit.SECONDS)
                        return """{"ok":true}"""
                    }
                    if (command == "probe.cancel") {
                        cancelInvoked.countDown()
                    }
                    return """{"ok":true}"""
                }

                override fun copyProbeExportToURI(
                    context: Context,
                    responseJSON: String,
                    exportURI: String,
                ): String = responseJSON

                override fun emitSyntheticProbeEvent(
                    taskId: String?,
                    event: String,
                    payload: JSONObject?,
                ) {
                    syntheticEvents.add(Triple(taskId, event, payload))
                }

                override fun scheduleFromStatus(
                    context: Context,
                    statusResponse: String,
                    minDelayMs: Long,
                ) = Unit
            }

        val controller = Robolectric.buildService(ProbeForegroundService::class.java).create()
        val service = controller.get()
        try {
            assertTrue(ProbeForegroundService.markStartQueuedIfIdle())
            service.onStartCommand(
                ProbeForegroundService.startIntent(context, """{"task_id":"task-timeout"}""", ""),
                0,
                1,
            )
            assertTrue(firstStarted.await(TEST_TIMEOUT_SECONDS, TimeUnit.SECONDS))
            assertTrue(ProbeForegroundService.isForegroundRunning())

            service.onTimeout(1, android.content.pm.ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)

            assertFalse(ProbeForegroundService.isForegroundRunning())
            assertTrue(shadowOf(service).isStoppedBySelf)
            assertTrue(shadowOf(service).isForegroundStopped)
            val manager =
                RuntimeEnvironment.getApplication()
                    .getSystemService(NotificationManager::class.java)
                    ?: error("Robolectric 没有提供 NotificationManager")
            val notificationsAfterTimeout = shadowOf(manager).allNotifications.size
            emit("task-timeout", "probe.progress", progressPayload("stage1_tcp"))
            assertEquals(notificationsAfterTimeout, shadowOf(manager).allNotifications.size)
            assertTrue(
                syntheticEvents.any { it.first == "task-timeout" && it.second == "probe.failed" },
            )
            allowFinish.countDown()
            assertTrue(cancelInvoked.await(TEST_TIMEOUT_SECONDS, TimeUnit.SECONDS))
        } finally {
            allowFinish.countDown()
            executor.shutdownNow()
            controller.destroy()
            ProbeForegroundService.serviceRuntime = ProbeForegroundService.defaultRuntime
        }
    }

    @Test
    fun manualScheduledRunForwardsPayloadAndRearmsWithBackoffOnException() {
        val context = RuntimeEnvironment.getApplication()
        val done = CountDownLatch(1)
        val executor = Executors.newSingleThreadExecutor()
        val invokedCommands = CopyOnWriteArrayList<Pair<String, String>>()
        val scheduledMinDelays = CopyOnWriteArrayList<Long>()
        val syntheticEvents = CopyOnWriteArrayList<String>()

        ProbeForegroundService.serviceRuntime =
            object : ProbeForegroundService.ServiceRuntime {
                override fun hasRunningOrPausedTask(): Boolean = false

                override fun executor(): Executor = executor

                override fun invoke(command: String, payloadJSON: String): String {
                    invokedCommands.add(command to payloadJSON)
                    if (command == "scheduler.run") {
                        error("boom")
                    }
                    return """{"ok":true}"""
                }

                override fun copyProbeExportToURI(
                    context: Context,
                    responseJSON: String,
                    exportURI: String,
                ): String = responseJSON

                override fun emitSyntheticProbeEvent(
                    taskId: String?,
                    event: String,
                    payload: JSONObject?,
                ) {
                    syntheticEvents.add(event)
                }

                override fun scheduleFromStatus(
                    context: Context,
                    statusResponse: String,
                    minDelayMs: Long,
                ) {
                    scheduledMinDelays.add(minDelayMs)
                }
            }

        val controller = Robolectric.buildService(ProbeForegroundService::class.java).create()
        val service = controller.get()
        try {
            assertTrue(ProbeForegroundService.markStartQueuedIfIdle())
            service.onStartCommand(
                ProbeForegroundService.startScheduledIntent(
                    context,
                    """{"level":"level1"}""",
                    manual = true,
                ),
                0,
                1,
            )
            executor.submit { done.countDown() }
            assertTrue(done.await(TEST_TIMEOUT_SECONDS, TimeUnit.SECONDS))

            val runCall =
                invokedCommands.firstOrNull { it.first == "scheduler.run" }
                    ?: error("expected scheduler.run")
            assertEquals("level1", JSONObject(runCall.second).getString("level"))
            val refreshCall =
                invokedCommands.firstOrNull { it.first == "scheduler.refresh" }
                    ?: error("expected scheduler.refresh on failure")
            assertEquals("boom", JSONObject(refreshCall.second).getString("failure_message"))
            assertEquals(listOf(SchedulerWorker.FAILURE_RETRY_MIN_DELAY_MS), scheduledMinDelays)
            assertTrue(syntheticEvents.contains("scheduler.updated"))
        } finally {
            executor.shutdownNow()
            controller.destroy()
            ProbeForegroundService.serviceRuntime = ProbeForegroundService.defaultRuntime
        }
    }

    private companion object {
        private const val TEST_TIMEOUT_SECONDS = 5L
        private const val SCHEDULED_OVERLAP_START_ID = 3
    }

    private fun withRunningForegroundService(taskId: String, block: () -> Unit) {
        val context = RuntimeEnvironment.getApplication()
        val started = CountDownLatch(1)
        val allowFinish = CountDownLatch(1)
        val executor = Executors.newSingleThreadExecutor()
        ProbeForegroundService.serviceRuntime =
            object : ProbeForegroundService.ServiceRuntime {
                override fun hasRunningOrPausedTask(): Boolean = false

                override fun executor(): Executor = executor

                override fun invoke(command: String, payloadJSON: String): String {
                    if (command == "probe.run") {
                        started.countDown()
                        allowFinish.await(TEST_TIMEOUT_SECONDS, TimeUnit.SECONDS)
                    }
                    return """{"ok":true}"""
                }

                override fun copyProbeExportToURI(
                    context: Context,
                    responseJSON: String,
                    exportURI: String,
                ): String = responseJSON

                override fun emitSyntheticProbeEvent(
                    taskId: String?,
                    event: String,
                    payload: JSONObject?,
                ) = Unit

                override fun scheduleFromStatus(
                    context: Context,
                    statusResponse: String,
                    minDelayMs: Long,
                ) = Unit
            }
        val controller = Robolectric.buildService(ProbeForegroundService::class.java).create()
        try {
            assertTrue(ProbeForegroundService.markStartQueuedIfIdle())
            controller
                .get()
                .onStartCommand(
                    ProbeForegroundService.startIntent(context, """{"task_id":"$taskId"}""", ""),
                    0,
                    1,
                )
            assertTrue(started.await(TEST_TIMEOUT_SECONDS, TimeUnit.SECONDS))
            block()
        } finally {
            allowFinish.countDown()
            executor.shutdownNow()
            controller.destroy()
            ProbeForegroundService.serviceRuntime = ProbeForegroundService.defaultRuntime
        }
    }

    private fun emit(taskId: String, event: String, payload: JSONObject) {
        CfstRuntime.emitSyntheticProbeEvent(taskId, event, payload)
    }

    // 夹具里 counts 的 input/total 恒等于 passed + failed，失败数即差额。
    private fun stageSummaryPayload(
        stage: String,
        passed: Int,
        failed: Int,
        reason: JSONObject,
        durationMS: Long,
    ): JSONObject {
        val total = passed + failed
        val counts =
            JSONObject()
                .put("input", total)
                .put("total", total)
                .put("passed", passed)
                .put("failed", failed)
        return JSONObject()
            .put("stage", stage)
            .put("duration_ms", durationMS)
            .put("counts", counts)
            .put("reasons", JSONArray().put(reason))
    }

    private fun reasonEntry(label: String, count: Int): JSONObject {
        return JSONObject().put("label", label).put("count", count)
    }

    private fun progressPayload(stage: String): JSONObject {
        return JSONObject()
            .put("stage", stage)
            .put("processed", 5)
            .put("total", 10)
            .put("passed", 3)
            .put("failed", 2)
    }

    private fun speedPayload(): JSONObject {
        return JSONObject()
            .put("ip", "1.1.1.1")
            .put("current_speed_mb_s", 12.345)
            .put("average_speed_mb_s", 8.9)
            .put("current_ready", true)
            .put("average_ready", true)
    }

    private fun lastTitle(): String {
        return lastNotification()
            .extras
            .getCharSequence(Notification.EXTRA_TITLE)
            ?.toString()
            .orEmpty()
    }

    private fun lastBigText(): String {
        return lastNotification()
            .extras
            .getCharSequence(Notification.EXTRA_BIG_TEXT)
            ?.toString()
            .orEmpty()
    }

    private fun lastText(): String {
        return lastNotification()
            .extras
            .getCharSequence(Notification.EXTRA_TEXT)
            ?.toString()
            .orEmpty()
    }

    private fun lastNotification(): Notification {
        val manager =
            RuntimeEnvironment.getApplication().getSystemService(NotificationManager::class.java)
                ?: error("Robolectric 没有提供 NotificationManager")
        return shadowOf(manager).allNotifications.lastOrNull() ?: error("前台服务没有更新通知")
    }
}
