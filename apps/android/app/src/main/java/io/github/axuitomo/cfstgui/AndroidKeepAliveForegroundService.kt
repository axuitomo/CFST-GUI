package io.github.axuitomo.cfstgui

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
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat

class AndroidKeepAliveForegroundService : Service() {
    private val uploadNotificationListener = CfstRuntime.ProbeEventListener { eventJSON ->
        if (AndroidUploadNotificationState.recordFromEvent(applicationContext, eventJSON)) {
            refreshIfRunning(applicationContext)
        }
    }

    override fun onCreate() {
        super.onCreate()
        AndroidLocalization.initialize(this)
        ensureNotificationChannel()
        CfstRuntime.registerAuxiliaryListener(uploadNotificationListener)
    }

    override fun onDestroy() {
        synchronized(notificationLock) { running = false }
        CfstRuntime.unregisterAuxiliaryListener(uploadNotificationListener)
        super.onDestroy()
    }

    override fun onTimeout(startId: Int, fgsType: Int) {
        Log.w(
            TAG,
            "Android stopped the keep-alive service after its foreground-service time limit.",
        )
        synchronized(notificationLock) { running = false }
        CfstRuntime.unregisterAuxiliaryListener(uploadNotificationListener)
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf(startId)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val shouldStart =
            if (intent == null) {
                AndroidKeepAliveState.enabled(this) && AndroidNotificationPermissions.granted(this)
            } else {
                intent.action == ACTION_START
            }
        if (!shouldStart) {
            stopSelf(startId)
            return START_NOT_STICKY
        }
        return try {
            synchronized(notificationLock) {
                startForegroundCompat()
                running = true
            }
            START_STICKY
        } catch (error: SecurityException) {
            Log.e(TAG, "Failed to start Android keep-alive foreground service.", error)
            synchronized(notificationLock) { running = false }
            stopSelf(startId)
            START_NOT_STICKY
        } catch (error: IllegalStateException) {
            Log.e(TAG, "Failed to start Android keep-alive foreground service.", error)
            synchronized(notificationLock) { running = false }
            stopSelf(startId)
            START_NOT_STICKY
        }
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun ensureNotificationChannel() {
        val manager = getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager
        if (manager == null) {
            return
        }
        val existing = manager.getNotificationChannel(CHANNEL_ID)
        if (existing != null) {
            existing.setName(AndroidNotificationChannels.keepAliveName())
            existing.setDescription(AndroidNotificationChannels.keepAliveDescription())
            manager.createNotificationChannel(existing)
            return
        }
        val channel =
            NotificationChannel(
                CHANNEL_ID,
                AndroidNotificationChannels.keepAliveName(),
                NotificationManager.IMPORTANCE_LOW,
            )
        channel.description = AndroidNotificationChannels.keepAliveDescription()
        manager.createNotificationChannel(channel)
    }

    private fun startForegroundCompat() {
        val foregroundServiceType =
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
            } else {
                0
            }
        ServiceCompat.startForeground(
            this,
            NOTIFICATION_ID,
            buildNotification(applicationContext),
            foregroundServiceType,
        )
    }

    companion object {
        private const val ACTION_START = "io.github.axuitomo.cfstgui.action.START_KEEP_ALIVE"
        private const val CHANNEL_ID = "cfst_keep_alive"
        private const val NOTIFICATION_ID = 7030
        private const val TAG = "AndroidKeepAlive"
        private val notificationLock = Any()

        @Volatile private var running = false

        @JvmStatic fun isRunning(): Boolean = running

        @JvmStatic
        fun startIntent(context: Context): Intent =
            Intent(context, AndroidKeepAliveForegroundService::class.java).apply {
                action = ACTION_START
            }

        @JvmStatic
        fun refreshIfRunning(context: Context) {
            val appContext = context.applicationContext
            synchronized(notificationLock) {
                if (!running) {
                    return
                }
                updateNotification(appContext)
            }
        }

        private fun updateNotification(context: Context) {
            val manager =
                context.getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager
                    ?: return
            manager.notify(NOTIFICATION_ID, buildNotification(context))
        }

        private fun buildNotification(context: Context): Notification {
            val content = AndroidKeepAliveState.notificationContent(context)
            val openAppIntent = openAppIntent(context)
            return NotificationCompat.Builder(context, CHANNEL_ID)
                .setContentTitle(AndroidKeepAliveState.notificationTitle(context))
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
                .setPriority(NotificationCompat.PRIORITY_LOW)
                .setSmallIcon(android.R.drawable.stat_notify_sync)
                .build()
        }

        private fun openAppIntent(context: Context): PendingIntent {
            // 显式 setClass 指定目标组件，避免隐式 Intent 被其他应用劫持
            // （CodeQL java/android/implicit-pendingintents 只识别 setClass 这类显式写法）。
            val intent = Intent()
            intent.setClass(context, MainActivity::class.java)
            intent.apply {
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP)
                addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
            }
            return PendingIntent.getActivity(
                context,
                NOTIFICATION_ID,
                intent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
        }
    }
}
