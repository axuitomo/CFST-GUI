package io.github.axuitomo.cfstgui

import android.content.Context
import android.net.Uri
import com.getcapacitor.JSObject

object AndroidUpdateInstallFlow {
    fun interface UpdatePayloadReader {
        fun updateInstallPayload(appVersion: String?): JSObject
    }

    fun interface ApkDownloader {
        fun download(
            context: Context,
            rawURL: String?,
            fileName: String,
            expectedSHA256: String?,
            appVersion: String?,
        ): AndroidUpdateDownloads.DownloadedUpdatePackage
    }

    fun interface ApkInstaller {
        fun startInstall(context: Context, uri: Uri)
    }

    fun interface CleanupScheduler {
        fun schedule(
            context: Context,
            updatePackage: AndroidUpdateDownloads.DownloadedUpdatePackage,
        )
    }

    fun interface InstallPermissionChecker {
        fun canRequestPackageInstalls(context: Context): Boolean
    }

    fun interface ForegroundChecker {
        fun isForeground(): Boolean
    }

    fun interface PermissionSettingsOpener {
        fun openSettings(context: Context)
    }

    @JvmStatic
    fun commandForDownloadAndInstall(context: Context, appVersion: String?): JSObject {
        return commandForDownloadAndInstall(context, appVersion, null)
    }

    @JvmStatic
    fun commandForDownloadAndInstall(
        context: Context,
        appVersion: String?,
        progressListener: AndroidUpdateDownloads.DownloadProgressListener?,
    ): JSObject {
        return commandForDownloadAndInstall(
            context,
            appVersion,
            UpdatePayloadReader { version -> AndroidUpdateRelease.updateInstallPayload(version) },
            ApkDownloader { downloadContext, rawURL, fileName, expectedSHA256, version ->
                AndroidUpdateDownloads.downloadUpdatePackage(
                    downloadContext,
                    rawURL,
                    fileName,
                    expectedSHA256,
                    version,
                    progressListener,
                )
            },
            ApkInstaller { targetContext, uri ->
                AndroidUpdateInstaller.startInstall(targetContext, uri)
            },
            CleanupScheduler { cleanupContext, updatePackage ->
                AndroidUpdateInstaller.schedulePackageCleanup(cleanupContext, updatePackage)
            },
            InstallPermissionChecker { targetContext ->
                AndroidUpdateInstaller.canRequestPackageInstalls(targetContext)
            },
            ForegroundChecker { AndroidUpdateInstaller.isAppForeground() },
            PermissionSettingsOpener { targetContext ->
                AndroidUpdateInstaller.openUnknownAppSourcesSettings(targetContext)
            },
        )
    }

    @JvmStatic
    fun commandForDownloadAndInstall(
        context: Context,
        appVersion: String?,
        payloadReader: UpdatePayloadReader,
        downloader: ApkDownloader,
        installer: ApkInstaller,
        cleanupScheduler: CleanupScheduler,
    ): JSObject {
        return commandForDownloadAndInstall(
            context,
            appVersion,
            payloadReader,
            downloader,
            installer,
            cleanupScheduler,
            InstallPermissionChecker { true },
            ForegroundChecker { true },
            PermissionSettingsOpener {},
        )
    }

    @JvmStatic
    @Suppress("LongParameterList")
    fun commandForDownloadAndInstall(
        context: Context,
        appVersion: String?,
        payloadReader: UpdatePayloadReader,
        downloader: ApkDownloader,
        installer: ApkInstaller,
        cleanupScheduler: CleanupScheduler,
        permissionChecker: InstallPermissionChecker,
        foregroundChecker: ForegroundChecker,
        permissionSettingsOpener: PermissionSettingsOpener,
    ): JSObject {
        val info = payloadReader.updateInstallPayload(appVersion)
        if (info.getBoolean("update_available", false) != true) {
            return AndroidPluginCommands.command(
                "UPDATE_NOT_AVAILABLE",
                info,
                AndroidLocalization.text("当前已是最新版本。", "You are already on the latest version."),
                true,
            )
        }

        val assetName =
            info.getString("asset_name", "cfst-gui-android-release.apk").orEmpty().ifEmpty {
                "cfst-gui-android-release.apk"
            }
        val fileName = AndroidUpdateInstaller.safePackageFileName(assetName)
        val expectedSHA256 = AndroidUpdateIntegrity.requireSHA256(info.getString("sha256", ""))
        val updatePackage =
            downloader.download(
                context,
                info.getString("download_url", "").orEmpty(),
                fileName,
                expectedSHA256,
                appVersion,
            )
        AndroidUpdateInstaller.recordDownloadedPackage(context, updatePackage)
        cleanupScheduler.schedule(context, updatePackage)
        info.put("downloaded_path", updatePackage.displayPath)

        val (nextAction, message, installStarted) =
            when {
                !permissionChecker.canRequestPackageInstalls(context) -> {
                    AndroidUpdateInstaller.savePendingInstall(
                        context,
                        updatePackage.file.absolutePath,
                        true,
                    )
                    permissionSettingsOpener.openSettings(context)
                    Triple(
                        "android_install_permission",
                        AndroidLocalization.text(
                            "APK 已下载，请先允许“安装未知应用”权限，返回应用后将自动继续安装。",
                            "The APK has been downloaded. Allow \"Install unknown apps\"" +
                                "permission first; installation will continue automatically when you" +
                                "return to the app.",
                        ),
                        false,
                    )
                }
                !foregroundChecker.isForeground() -> {
                    AndroidUpdateInstaller.savePendingInstall(
                        context,
                        updatePackage.file.absolutePath,
                        false,
                    )
                    Triple(
                        "android_install_on_resume",
                        AndroidLocalization.text(
                            "APK 已在后台下载完成，切回应用前台后将自动拉起安装确认。",
                            "The APK finished downloading in the background. The system" +
                                "installation prompt will open automatically when you return to the" +
                                "app.",
                        ),
                        false,
                    )
                }
                else -> {
                    AndroidUpdateInstaller.clearPendingInstall(context)
                    installer.startInstall(context, updatePackage.uri)
                    Triple(
                        "android_install_confirmation",
                        AndroidLocalization.text(
                            "APK 已下载，请在系统安装确认中继续。",
                            "The APK has been downloaded. Continue in the system installation prompt.",
                        ),
                        true,
                    )
                }
            }
        info.put("install_started", installStarted)
        info.put("next_action", nextAction)
        return AndroidPluginCommands.command("UPDATE_INSTALL_READY", info, message, true)
    }
}
