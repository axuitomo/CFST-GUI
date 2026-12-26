package io.github.axuitomo.cfstgui

import android.Manifest
import android.app.NotificationManager
import android.app.Service
import android.content.Context
import android.content.pm.ServiceInfo
import java.time.Instant
import java.time.ZoneId
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class AndroidKeepAliveStateTest {
    @Before
    fun resetPreferences() {
        val context = RuntimeEnvironment.getApplication()
        context
            .getSharedPreferences("cfst_android_keep_alive", Context.MODE_PRIVATE)
            .edit()
            .clear()
            .commit()
        AndroidUploadNotificationState.clear(context)
        AndroidLocalization.resetForTest()
    }

    @Test
    fun keepAliveIsSupportedOnAndroid15AndEnabledByDefault() {
        val context = RuntimeEnvironment.getApplication()

        val payload = AndroidKeepAliveState.statusPayload(context)

        assertTrue(AndroidKeepAliveState.enabled(context))
        assertTrue(AndroidKeepAliveState.supported())
        assertTrue(payload.getBoolean("supported"))
        assertTrue(payload.getBoolean("enabled"))
        assertFalse(payload.getBoolean("running"))
        assertEquals(
            "通知栏保活已启用，等待通知权限后自动显示常驻通知。",
            payload.getString("message"),
        )
    }

    @Test
    fun disabledKeepAliveIsPersistedAndReportedStopped() {
        val context = RuntimeEnvironment.getApplication()

        val payload = AndroidKeepAliveState.setEnabled(context, false)

        assertFalse(AndroidKeepAliveState.enabled(context))
        assertFalse(payload.getBoolean("enabled"))
        assertFalse(payload.getBoolean("running"))
        assertEquals(
            "通知栏保活已关闭；定时任务仍可运行，但更容易受系统后台策略影响。",
            payload.getString("message"),
        )
    }

    @Test
    fun enabledKeepAliveWithoutNotificationPermissionDoesNotStartService() {
        val context = RuntimeEnvironment.getApplication()

        val started = AndroidKeepAliveState.startIfAllowed(context)
        val payload = AndroidKeepAliveState.statusPayload(context)

        assertFalse(started)
        assertTrue(payload.getBoolean("enabled"))
        assertFalse(payload.getBoolean("notification_permission_granted"))
        assertFalse(payload.getBoolean("running"))
        assertNull(Shadows.shadowOf(context).nextStartedService)
    }

    @Test
    fun enabledKeepAliveWithNotificationPermissionStartsServiceOnAndroid15() {
        val context = RuntimeEnvironment.getApplication()
        Shadows.shadowOf(context).grantPermissions(Manifest.permission.POST_NOTIFICATIONS)

        val started = AndroidKeepAliveState.startIfAllowed(context)
        val intent = Shadows.shadowOf(context).nextStartedService

        assertTrue(AndroidKeepAliveState.supported())
        assertTrue(started)
        assertEquals(
            AndroidKeepAliveForegroundService::class.java.name,
            intent.component?.className,
        )
    }

    @Test
    @Config(sdk = [34])
    fun enabledKeepAliveWithNotificationPermissionStartsServiceOnAndroid14() {
        val context = RuntimeEnvironment.getApplication()
        Shadows.shadowOf(context).grantPermissions(Manifest.permission.POST_NOTIFICATIONS)

        val started = AndroidKeepAliveState.startIfAllowed(context)
        val intent = Shadows.shadowOf(context).nextStartedService

        assertTrue(AndroidKeepAliveState.supported())
        assertTrue(started)
        assertEquals(
            AndroidKeepAliveForegroundService::class.java.name,
            intent.component?.className,
        )
    }

    @Test
    fun notificationReflectsAutomationScheduleAndLastUpload() {
        val context = RuntimeEnvironment.getApplication()
        val now = Instant.parse("2026-12-26T05:00:00Z")
        val zone = ZoneId.of("Asia/Shanghai")

        AndroidKeepAliveState.recordSchedulerStatus(
            context,
            schedulerEnabled = true,
            nextRunAt = "2026-12-26T06:05:00Z",
            nextRunLevel = "level1",
        )
        assertEquals("CFST 自动运维运行中", AndroidKeepAliveState.notificationTitle(context))
        assertEquals(
            "下次快速巡检 14:05",
            AndroidKeepAliveState.notificationContent(context, now, zone),
        )

        AndroidUploadNotificationState.recordFromEvent(
            context,
            """{"event":"upload.notification","payload":{"source":"scheduled_probe","status":"completed"}}""",
        )
        assertEquals(
            "下次快速巡检 14:05\n最近上传：定时任务自动上传 完成",
            AndroidKeepAliveState.notificationContent(context, now, zone),
        )

        AndroidKeepAliveState.recordSchedulerStatus(
            context,
            schedulerEnabled = true,
            nextRunAt = "2026-12-27T01:00:00Z",
            nextRunLevel = "level3",
        )
        assertEquals(
            "下次全量补货 12-27 09:00\n最近上传：定时任务自动上传 完成",
            AndroidKeepAliveState.notificationContent(context, now, zone),
        )

        AndroidKeepAliveState.recordSchedulerStatus(
            context,
            schedulerEnabled = true,
            nextRunAt = "invalid-timestamp",
            nextRunLevel = "level2",
        )
        assertEquals(
            "最近上传：定时任务自动上传 完成",
            AndroidKeepAliveState.notificationContent(context, now, zone),
        )

        AndroidKeepAliveState.recordSchedulerStatus(
            context,
            schedulerEnabled = false,
            nextRunAt = "2026-12-27T01:00:00Z",
            nextRunLevel = "level3",
        )
        assertEquals("CFST 后台保活已开启", AndroidKeepAliveState.notificationTitle(context))
        assertEquals(
            "最近上传：定时任务自动上传 完成",
            AndroidKeepAliveState.notificationContent(context, now, zone),
        )
    }

    @Test
    fun notificationShowsWaitingMessageWhenAutomationHasNoNextRunOrUpload() {
        val context = RuntimeEnvironment.getApplication()
        AndroidKeepAliveState.recordSchedulerStatus(
            context,
            schedulerEnabled = true,
            nextRunAt = "",
            nextRunLevel = "",
        )
        assertEquals("CFST 自动运维运行中", AndroidKeepAliveState.notificationTitle(context))
        assertEquals(
            "自动运维已开启，等待下次调度。",
            AndroidKeepAliveState.notificationContent(context),
        )
    }

    @Test
    fun keepAliveServiceHandlesNullStickyRestartAndTimeoutCleanup() {
        val context = RuntimeEnvironment.getApplication()
        Shadows.shadowOf(context).grantPermissions(Manifest.permission.POST_NOTIFICATIONS)
        val controller =
            Robolectric.buildService(AndroidKeepAliveForegroundService::class.java).create()
        val service = controller.get()
        try {
            assertEquals(Service.START_STICKY, service.onStartCommand(null, 0, 1))
            assertTrue(AndroidKeepAliveForegroundService.isRunning())

            service.onTimeout(1, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
            assertFalse(AndroidKeepAliveForegroundService.isRunning())
            assertTrue(Shadows.shadowOf(service).isStoppedBySelf)
            assertTrue(Shadows.shadowOf(service).isForegroundStopped)

            val manager = context.getSystemService(NotificationManager::class.java)
            val countAfterTimeout = Shadows.shadowOf(manager).allNotifications.size
            CfstRuntime.emitSyntheticProbeEvent(
                "",
                "upload.notification",
                org.json.JSONObject()
                    .put("source", "scheduled_probe")
                    .put("status", "completed"),
            )
            assertEquals(countAfterTimeout, Shadows.shadowOf(manager).allNotifications.size)
        } finally {
            controller.destroy()
        }
    }

    @Test
    fun keepAliveServiceRejectsNullRestartWhenDisabledOrPermissionMissing() {
        val context = RuntimeEnvironment.getApplication()
        val controller =
            Robolectric.buildService(AndroidKeepAliveForegroundService::class.java).create()
        val service = controller.get()
        try {
            assertEquals(Service.START_NOT_STICKY, service.onStartCommand(null, 0, 1))
            assertFalse(AndroidKeepAliveForegroundService.isRunning())

            Shadows.shadowOf(context).grantPermissions(Manifest.permission.POST_NOTIFICATIONS)
            AndroidKeepAliveState.setEnabled(context, false)
            assertEquals(Service.START_NOT_STICKY, service.onStartCommand(null, 0, 2))
            assertFalse(AndroidKeepAliveForegroundService.isRunning())
        } finally {
            controller.destroy()
        }
    }
}
