package io.github.axuitomo.cfstgui

import android.app.DownloadManager
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.util.Log
import androidx.core.content.FileProvider
import androidx.core.content.edit
import java.io.File
import java.util.Locale

object AndroidUpdateInstaller {
    private const val APK_MIME_TYPE = "application/vnd.android.package-archive"
    private const val DEFAULT_APK_NAME = "cfst-gui-android-release.apk"
    private const val UPDATE_DOWNLOAD_DIRECTORY_NAME = "update_downloads"
    private val DISPLAY_UPDATE_DIRECTORY: String
        get() = AndroidLocalization.text("应用内更新", "In-app update")

    private const val PREFS_NAME = "cfst_android_update_downloads"
    private const val KEY_DOWNLOAD_IDS = "download_ids"
    private const val KEY_FILE_PATHS = "file_paths"
    private const val KEY_PENDING_INSTALL_PATH = "pending_install_path"
    private const val KEY_PENDING_AWAITING_PERMISSION = "pending_awaiting_permission"
    private const val TAG = "AndroidUpdateInstaller"

    @Volatile private var appInForeground = false

    @JvmStatic
    fun setAppForeground(inForeground: Boolean) {
        appInForeground = inForeground
    }

    @JvmStatic fun isAppForeground(): Boolean = appInForeground

    @JvmStatic
    fun canRequestPackageInstalls(context: Context): Boolean {
        return Build.VERSION.SDK_INT < Build.VERSION_CODES.O ||
            context.packageManager.canRequestPackageInstalls()
    }

    @JvmStatic
    fun manageUnknownAppSourcesIntent(context: Context): Intent {
        return Intent(
                Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                Uri.parse("package:${context.packageName}"),
            )
            .apply { addFlags(Intent.FLAG_ACTIVITY_NEW_TASK) }
    }

    @JvmStatic
    fun openUnknownAppSourcesSettings(context: Context) {
        try {
            context.startActivity(manageUnknownAppSourcesIntent(context))
        } catch (error: ActivityNotFoundException) {
            Log.w(TAG, "Failed to open unknown app sources settings.", error)
        }
    }

    @JvmStatic
    fun savePendingInstall(context: Context, apkPath: String, awaitingPermission: Boolean) {
        context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE).edit {
            putString(KEY_PENDING_INSTALL_PATH, apkPath)
            putBoolean(KEY_PENDING_AWAITING_PERMISSION, awaitingPermission)
        }
    }

    @JvmStatic
    fun clearPendingInstall(context: Context) {
        context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE).edit {
            remove(KEY_PENDING_INSTALL_PATH)
            remove(KEY_PENDING_AWAITING_PERMISSION)
        }
    }

    @JvmStatic
    fun resumePendingInstallIfReady(context: Context): Boolean {
        val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        val pendingPath = prefs.getString(KEY_PENDING_INSTALL_PATH, "")?.trim().orEmpty()
        val awaitingPermission = prefs.getBoolean(KEY_PENDING_AWAITING_PERMISSION, false)
        var resumedInstall = false
        if (pendingPath.isNotEmpty()) {
            // 严格一次性消费挂起标记：若用户取消授权返回，不反复弹窗骚扰。
            clearPendingInstall(context)
            val apkFile = File(pendingPath)
            if (apkFile.isFile && canRequestPackageInstalls(context)) {
                resumedInstall =
                    try {
                        startInstall(context, contentUriForFile(context, apkFile))
                        true
                    } catch (error: ActivityNotFoundException) {
                        Log.e(TAG, "Failed to resume pending APK installation.", error)
                        false
                    } catch (error: SecurityException) {
                        Log.e(TAG, "Security error while resuming pending APK installation.", error)
                        false
                    }
            } else if (apkFile.isFile && awaitingPermission) {
                Log.w(
                    TAG,
                    "Returned from install permission settings without package install approval.",
                )
            }
        }
        return resumedInstall
    }

    @JvmStatic
    fun displayDownloadPath(fileName: String): String =
        "$DISPLAY_UPDATE_DIRECTORY/${safePackageFileName(fileName)}"

    @JvmStatic
    fun safePackageFileName(assetName: String?): String {
        val leafName = assetName?.replace('\\', '/')?.substringAfterLast('/')?.trim().orEmpty()
        val normalized =
            leafName
                .map { character ->
                    if (
                        character.isLetterOrDigit() ||
                            character == '.' ||
                            character == '_' ||
                            character == '-'
                    ) {
                        character
                    } else {
                        '_'
                    }
                }
                .joinToString("")
                .trim('.', '_', '-')
        val safeName = normalized.ifEmpty { DEFAULT_APK_NAME }
        return if (safeName.lowercase(Locale.ROOT).endsWith(".apk")) {
            safeName
        } else {
            "$safeName.apk"
        }
    }

    @JvmStatic
    fun updateDownloadDirectory(context: Context): File =
        File(context.filesDir, UPDATE_DOWNLOAD_DIRECTORY_NAME)

    @JvmStatic
    fun updatePackageFile(context: Context, fileName: String): File =
        File(updateDownloadDirectory(context), safePackageFileName(fileName))

    @JvmStatic
    fun prepareUpdateDirectory(context: Context): File {
        val updateDir = updateDownloadDirectory(context)
        if (!updateDir.isDirectory && !updateDir.mkdirs()) {
            error(
                AndroidLocalization.text(
                    "无法创建应用内更新下载目录。",
                    "Failed to create the in-app update download directory.",
                ),
            )
        }
        return updateDir
    }

    @JvmStatic
    fun deleteUpdatePartFiles(context: Context): Int {
        val updateDir = updateDownloadDirectory(context)
        val files = updateDir.listFiles() ?: return 0
        var deleted = 0
        for (file in files) {
            val normalizedName = file.name.lowercase(Locale.ROOT)
            if (file.isFile && normalizedName.endsWith(".part") && file.delete()) {
                deleted++
            }
        }
        return deleted
    }

    @JvmStatic
    fun fileProviderAuthority(context: Context): String = context.packageName + ".fileprovider"

    @JvmStatic
    fun contentUriForFile(context: Context, file: File): Uri {
        return FileProvider.getUriForFile(context, fileProviderAuthority(context), file)
    }

    @JvmStatic
    fun installIntentForUri(uri: Uri): Intent {
        return Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, APK_MIME_TYPE)
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
        }
    }

    @JvmStatic
    fun startInstall(context: Context, uri: Uri) {
        context.startActivity(installIntentForUri(uri))
    }

    @JvmStatic
    fun recordDownloadedPackage(
        context: Context,
        updatePackage: AndroidUpdateDownloads.DownloadedUpdatePackage,
    ) {
        val paths = downloadedPackagePaths(context).toMutableSet()
        paths.add(updatePackage.file.absolutePath)
        context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE).edit {
            putStringSet(KEY_FILE_PATHS, paths)
        }
    }

    @JvmStatic
    fun removeDownloadedPackage(
        context: Context,
        updatePackage: AndroidUpdateDownloads.DownloadedUpdatePackage,
    ): Int {
        val removed = deleteFile(updatePackage.file) + deleteUpdatePartFiles(context)
        forgetDownloadedPackage(context, updatePackage.file)
        return removed
    }

    @JvmStatic
    fun cleanupDownloadedPackages(context: Context): Int {
        val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        var removed = 0
        for (path in downloadedPackagePaths(context)) {
            removed += deleteFile(File(path))
        }
        removed += deleteUpdateDirectoryFiles(context)
        removed += removeLegacyDownloadManagerIds(context)
        prefs.edit {
            remove(KEY_FILE_PATHS)
            remove(KEY_DOWNLOAD_IDS)
        }
        return removed
    }

    @JvmStatic
    fun schedulePackageCleanup(
        context: Context,
        updatePackage: AndroidUpdateDownloads.DownloadedUpdatePackage,
    ) {
        // 不再起 10 分钟休眠守护线程，仅清理解压/下载残留的 .part 临时文件；
        // 完整 APK 交由 UpdatePackageCleanupReceiver（MY_PACKAGE_REPLACED）及下次启动时清理。
        if (updatePackage.file.name.isNotBlank()) {
            deleteUpdatePartFiles(context)
        }
    }

    private fun downloadedPackagePaths(context: Context): Set<String> {
        return context
            .getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            .getStringSet(KEY_FILE_PATHS, emptySet())
            ?.toSet()
            .orEmpty()
    }

    private fun legacyDownloadedPackageIds(context: Context): Set<String> {
        return context
            .getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            .getStringSet(KEY_DOWNLOAD_IDS, emptySet())
            ?.toSet()
            .orEmpty()
    }

    private fun forgetDownloadedPackage(context: Context, file: File) {
        val paths = downloadedPackagePaths(context).toMutableSet()
        paths.remove(file.absolutePath)
        context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE).edit {
            if (paths.isEmpty()) {
                remove(KEY_FILE_PATHS)
            } else {
                putStringSet(KEY_FILE_PATHS, paths)
            }
        }
    }

    private fun deleteUpdateDirectoryFiles(context: Context): Int {
        val updateDir = updateDownloadDirectory(context)
        val files = updateDir.listFiles() ?: return 0
        var deleted = 0
        for (file in files) {
            val normalizedName = file.name.lowercase(Locale.ROOT)
            if (
                file.isFile &&
                    (normalizedName.endsWith(".apk") || normalizedName.endsWith(".part")) &&
                    file.delete()
            ) {
                deleted++
            }
        }
        return deleted
    }

    private fun deleteFile(file: File): Int {
        return if (file.isFile && file.delete()) 1 else 0
    }

    private fun removeLegacyDownloadManagerIds(context: Context): Int {
        val ids = legacyDownloadedPackageIds(context).mapNotNull { value -> value.toLongOrNull() }
        if (ids.isEmpty()) {
            return 0
        }
        val manager =
            context.getSystemService(Context.DOWNLOAD_SERVICE) as? DownloadManager ?: return 0
        return manager.remove(*ids.toLongArray())
    }
}
