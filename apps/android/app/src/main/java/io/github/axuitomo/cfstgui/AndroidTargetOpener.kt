package io.github.axuitomo.cfstgui

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.DocumentsContract
import android.util.Log
import androidx.core.net.toUri
import java.io.File
import java.util.Locale

object AndroidTargetOpener {
    @JvmStatic
    fun directoryChooserIntent(uri: Uri): Intent {
        val viewIntent =
            Intent(Intent.ACTION_VIEW).apply {
                setDataAndType(uri, DocumentsContract.Document.MIME_TYPE_DIR)
                addFlags(
                    Intent.FLAG_ACTIVITY_NEW_TASK or
                        Intent.FLAG_GRANT_READ_URI_PERMISSION or
                        Intent.FLAG_GRANT_PREFIX_URI_PERMISSION,
                )
            }
        return Intent.createChooser(
                viewIntent,
                AndroidLocalization.text("选择工具打开目录", "Choose an app to open the directory"),
            )
            .apply {
                addFlags(
                    Intent.FLAG_ACTIVITY_NEW_TASK or
                        Intent.FLAG_GRANT_READ_URI_PERMISSION or
                        Intent.FLAG_GRANT_PREFIX_URI_PERMISSION,
                )
            }
    }

    val EXPORT_DIRECTORY_PERMISSION_LOST_MESSAGE: String
        get() =
            AndroidLocalization.text(
                "Android 未持有所选导出目录的持久化权限，请重新选择导出目录。",
                "Android does not hold persistent permission for the selected export directory." +
                    "Please select the export directory again.",
            )

    val EXPORT_DIRECTORY_OPEN_ERROR_MESSAGE: String
        get() =
            AndroidLocalization.text(
                "系统无法打开该导出目录，请安装或启用文件管理器后重试。",
                "The system cannot open the export directory. Install or enable a file manager and try again.",
            )

    fun interface IntentStarter {
        fun tryStart(intent: Intent): Boolean
    }

    @JvmStatic
    @JvmOverloads
    fun openTargetPath(
        context: Context,
        targetPath: String?,
        starter: IntentStarter = ContextIntentStarter(context),
    ) {
        val normalized = targetPath?.trim().orEmpty()
        require(normalized.isNotEmpty()) {
            AndroidLocalization.text("缺少可打开的目标路径。", "Missing target path to open.")
        }
        val uri = normalized.toUri()
        when (uri.scheme?.trim()?.lowercase(Locale.ROOT).orEmpty()) {
            "content" -> {
                if (DocumentsContract.isTreeUri(uri)) {
                    openTreeUri(context, uri, starter)
                    return
                }
                openContentUri(context, uri, starter)
                return
            }
            "http",
            "https" -> {
                startExternalIntent(
                    starter,
                    AndroidOpenIntents.linkIntent(uri),
                    AndroidLocalization.text(
                        "没有可用的应用可以打开该链接。",
                        "No app is available to open this link.",
                    ),
                )
                return
            }
            else -> {
                val localPath =
                    if (uri.scheme.equals("file", ignoreCase = true)) uri.path.orEmpty()
                    else normalized
                openLocalDirectory(File(localPath))
                return
            }
        }
    }

    @JvmStatic
    fun hasPersistedUriPermission(context: Context, uri: Uri?): Boolean {
        if (uri == null) {
            return false
        }
        for (permission in context.contentResolver.persistedUriPermissions) {
            if (
                uri == permission.uri && permission.isReadPermission && permission.isWritePermission
            ) {
                return true
            }
        }
        return false
    }

    @JvmStatic
    fun requireExportTreeUriPermission(hasPermission: Boolean) {
        if (!hasPermission) {
            throw IllegalStateException(EXPORT_DIRECTORY_PERMISSION_LOST_MESSAGE)
        }
    }

    private fun openLocalDirectory(directory: File) {
        if (!directory.isDirectory) {
            error(
                AndroidLocalization.text(
                    "应用数据目录不存在：${directory.absolutePath}",
                    "App data directory does not exist: ${directory.absolutePath}",
                ),
            )
        }
        // file_paths.xml 仅暴露私有 update_downloads/ 目录用于 APK 安装，禁止扩大 FileProvider 共享范围。
        error(
            AndroidLocalization.text(
                "Android 私有应用目录不支持直接打开，请先选择 SAF 导出目录或使用“导出诊断包 / 导出调试日志”分享文件。",
                "Android private app directories cannot be opened directly. Select a SAF export" +
                    "directory or use \"Export diagnostics package / Export debug log\" to share" +
                    "files.",
            ),
        )
    }

    private fun openContentUri(context: Context, uri: Uri, starter: IntentStarter) {
        val mimeType = mimeTypeForUri(context, uri)
        if (starter.tryStart(AndroidOpenIntents.viewFileIntent(uri, mimeType))) {
            return
        }
        startExternalIntent(
            starter,
            AndroidOpenIntents.shareFileChooserIntent(uri, mimeType),
            AndroidLocalization.text(
                "没有可用的应用可以查看或分享该文件。",
                "No app is available to view or share this file.",
            ),
        )
    }

    private fun openTreeUri(context: Context, treeUri: Uri, starter: IntentStarter) {
        requireExportTreeUriPermission(hasPersistedUriPermission(context, treeUri))
        for (intent in AndroidDirectoryOpenIntents.openDirectoryIntents(treeUri)) {
            if (starter.tryStart(intent)) {
                return
            }
        }
        throw IllegalStateException(EXPORT_DIRECTORY_OPEN_ERROR_MESSAGE)
    }

    private fun mimeTypeForUri(context: Context, uri: Uri): String {
        val mimeType = context.contentResolver.getType(uri)
        if (!mimeType.isNullOrBlank()) {
            return mimeType
        }
        return AndroidOpenIntents.mimeTypeForName(
            AndroidPrivateFiles.queryDisplayName(context, uri),
        )
    }

    private fun startExternalIntent(starter: IntentStarter, intent: Intent, errorMessage: String) {
        if (!starter.tryStart(intent)) {
            throw IllegalStateException(errorMessage)
        }
    }

    private class ContextIntentStarter(private val context: Context) : IntentStarter {
        override fun tryStart(intent: Intent): Boolean {
            return try {
                context.startActivity(intent)
                true
            } catch (error: ActivityNotFoundException) {
                Log.e(TAG, "Failed to start external Android intent.", error)
                false
            } catch (error: SecurityException) {
                Log.e(TAG, "Failed to start external Android intent.", error)
                false
            }
        }
    }

    private const val TAG = "AndroidTargetOpener"
}
