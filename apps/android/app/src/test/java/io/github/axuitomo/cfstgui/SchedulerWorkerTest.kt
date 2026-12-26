package io.github.axuitomo.cfstgui

import java.time.Instant
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class SchedulerWorkerTest {
    @Test
    fun resolvesDelayFromDirectAndNestedSchedulerStatus() {
        val now = Instant.parse("2026-12-25T10:00:00Z")
        val direct = """{"ok":true,"data":{"enabled":true,"next_run_at":"2026-12-25T10:05:00Z"}}"""
        val nested =
            """{"ok":true,"data":{"scheduler_status":{"enabled":true,"next_run_at":"2026-12-25T10:02:30Z"}}}"""
        val offset =
            """{"ok":true,"data":{"enabled":true,"next_run_at":"2026-12-25T18:05:00+08:00"}}"""

        assertEquals(
            SchedulerWorker.SchedulePlan.Delay(300_000L),
            SchedulerWorker.resolveSchedulePlan(direct, now),
        )
        assertEquals(
            SchedulerWorker.SchedulePlan.Delay(150_000L),
            SchedulerWorker.resolveSchedulePlan(nested, now),
        )
        assertEquals(
            SchedulerWorker.SchedulePlan.Delay(300_000L),
            SchedulerWorker.resolveSchedulePlan(offset, now),
        )
    }

    @Test
    fun keepsExistingScheduleOnFailedConfigSaveOrMissingNestedStatus() {
        val now = Instant.parse("2026-12-25T10:00:00Z")
        val failedSave = """{"ok":false,"code":"CONFIG_INVALID","data":null}"""
        val nullNested = """{"ok":true,"data":{"scheduler_status":null}}"""
        val omittedNested = """{"ok":true,"data":{"config_snapshot":{}}}"""

        assertEquals(
            SchedulerWorker.SchedulePlan.Keep,
            SchedulerWorker.resolveSchedulePlan(failedSave, now, requireOk = true),
        )
        assertEquals(
            SchedulerWorker.SchedulePlan.Keep,
            SchedulerWorker.resolveSchedulePlan(nullNested, now, requireOk = true),
        )
        assertEquals(
            SchedulerWorker.SchedulePlan.Keep,
            SchedulerWorker.resolveSchedulePlan(omittedNested, now, requireOk = true),
        )
        assertEquals(
            SchedulerWorker.SchedulePlan.Keep,
            SchedulerWorker.resolveSchedulePlan(null, now),
        )
        assertEquals(
            SchedulerWorker.SchedulePlan.Keep,
            SchedulerWorker.resolveSchedulePlan("", now),
        )
        assertEquals(
            SchedulerWorker.SchedulePlan.Keep,
            SchedulerWorker.resolveSchedulePlan(failedSave, now, requireOk = false),
        )
    }

    @Test
    fun cancelsWhenDisabledOrMissingNextRunAt() {
        val now = Instant.parse("2026-12-25T10:00:00Z")
        assertEquals(
            SchedulerWorker.SchedulePlan.Cancel,
            SchedulerWorker.resolveSchedulePlan(
                """{"ok":true,"data":{"enabled":false,"next_run_at":"2026-12-25T10:05:00Z"}}""",
                now,
            ),
        )
        assertEquals(
            SchedulerWorker.SchedulePlan.Cancel,
            SchedulerWorker.resolveSchedulePlan(
                """{"ok":true,"data":{"enabled":true,"next_run_at":""}}""",
                now,
            ),
        )
        assertEquals(
            SchedulerWorker.SchedulePlan.Delay(0L),
            SchedulerWorker.resolveSchedulePlan(
                """{"ok":true,"data":{"enabled":true,"next_run_at":"2026-12-25T09:59:00Z"}}""",
                now,
            ),
        )
        assertEquals(
            SchedulerWorker.SchedulePlan.Delay(60_000L),
            SchedulerWorker.resolveSchedulePlan(
                """{"ok":true,"data":{"enabled":true,"next_run_at":"2026-12-25T09:59:00Z"}}""",
                now,
                minDelayMs = 60_000L,
            ),
        )
        assertEquals(
            SchedulerWorker.SchedulePlan.Delay(SchedulerWorker.FAILURE_RETRY_MIN_DELAY_MS),
            SchedulerWorker.resolveSchedulePlan(
                """{"ok":true,"data":{"enabled":true,"workflow_stage":"start_failed",""" +
                    """"next_run_at":"2026-12-25T09:59:00Z"}}""",
                now,
                minDelayMs = 0L,
            ),
        )
    }

    @Test
    fun failureRefreshPayloadCarriesStartFailedOrSkippedStageAndMessage() {
        val obj = JSONObject(SchedulerWorker.failureRefreshPayload("blocked"))
        assertEquals(SchedulerWorker.START_FAILED_STAGE, obj.getString("failure_stage"))
        assertEquals("blocked", obj.getString("failure_message"))
        assertTrue(obj.length() == 2)

        val skipped =
            JSONObject(SchedulerWorker.failureRefreshPayload("busy", SchedulerWorker.SKIPPED_STAGE))
        assertEquals(SchedulerWorker.SKIPPED_STAGE, skipped.getString("failure_stage"))
        assertEquals("busy", skipped.getString("failure_message"))

        val exhausted =
            JSONObject(
                SchedulerWorker.failureRefreshPayload("blocked", preserveDue = false),
            )
        assertEquals(false, exhausted.getBoolean("preserve_due"))
    }

    @Test
    fun checksOkResponseForRetryReset() {
        assertTrue(SchedulerWorker.isOkResponse("""{"ok":true,"data":{}}"""))
        assertTrue(!SchedulerWorker.isOkResponse("""{"ok":false,"code":"ERR"}"""))
        assertTrue(!SchedulerWorker.isOkResponse(""))
        assertTrue(!SchedulerWorker.isOkResponse("{invalid"))
    }

    @Test
    fun retriesBlockedStartWithBoundedBackoffAndOverrideDelay() {
        assertEquals(60_000L, SchedulerWorker.retryDelayForAttempt(1))
        assertEquals(300_000L, SchedulerWorker.retryDelayForAttempt(2))
        assertEquals(900_000L, SchedulerWorker.retryDelayForAttempt(3))
        assertEquals(null, SchedulerWorker.retryDelayForAttempt(4))

        val now = Instant.parse("2026-12-25T10:00:00Z")
        val nextDay = """{"ok":true,"data":{"enabled":true,"next_run_at":"2026-12-26T06:00:00Z"}}"""
        assertEquals(
            SchedulerWorker.SchedulePlan.Delay(60_000L),
            SchedulerWorker.resolveSchedulePlan(nextDay, now, overrideDelayMs = 60_000L),
        )
        val status = JSONObject(nextDay).getJSONObject("data")
        assertEquals(
            now.plusMillis(60_000L).toString(),
            effectiveNextRunAtForStatus(status, now, overrideDelayMs = 60_000L),
        )
        assertEquals(
            "2026-12-26T06:00:00Z",
            effectiveNextRunAtForStatus(status, now, overrideDelayMs = null),
        )
        val blankStatus = JSONObject("""{"enabled":true,"next_run_at":""}""")
        assertEquals(
            "",
            effectiveNextRunAtForStatus(blankStatus, now, overrideDelayMs = 60_000L),
        )
    }

    @Test
    fun extractsSchedulerStatusRespectingRequireOk() {
        val nested =
            """{"ok":true,"data":{"scheduler_status":{"enabled":true,""" +
                """"next_run_at":"2026-12-26T06:05:00Z","next_run_level":"level1"}}}"""
        val failed =
            """{"ok":false,"data":{"scheduler_status":{"enabled":true,"next_run_at":"2026-12-26T06:05:00Z"}}}"""

        val extracted = extractSchedulerStatus(nested, requireOk = true)
        assertTrue(extracted?.optBoolean("enabled", false) == true)
        assertEquals("level1", extracted?.optString("next_run_level", ""))
        assertEquals(null, extractSchedulerStatus(failed, requireOk = true))
        assertEquals(null, extractSchedulerStatus("", requireOk = false))
    }
}
