package io.github.axuitomo.cfstgui

import android.annotation.SuppressLint
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.DocumentsContract
import android.util.Log
import com.getcapacitor.JSObject
import java.util.Locale

object AndroidPathSelectionResults {
    private const val TAG = "AndroidPathSelection"

    @JvmStatic
    @Suppress("LongMethod")
    fun commandForResult(
        context: Context,
        mode: String?,
        resultCode: Int,
        resultData: Intent?,
    ): JSObject {
        val normalizedMode = AndroidPathSelection.normalizeMode(mode)
        val data = JSObject()
        data.put("mode", normalizedMode)

        val uri = resultData?.data
        if (resultCode != Activity.RESULT_OK || uri == null) {
            data.put("canceled", true)
            return AndroidPluginCommands.command(
                "PATH_SELECTION_CANCELED",
                data,
                AndroidLocalization.text("已取消系统文件选择。", "System file selection canceled."),
                true,
            )
        }

        val displayName = AndroidPrivateFiles.queryDisplayName(context, uri)
        data.put("canceled", false)
        data.put("display_name", displayName)
        data.put("uri", uri.toString())

        return when {
            AndroidPathSelection.isExportDirectoryMode(normalizedMode) -> {
                exportDirectoryCommand(context, resultData, uri, data, displayName)
            }
            AndroidPathSelection.isExportFileMode(normalizedMode) ||
                AndroidPathSelection.isConfigExportMode(normalizedMode) ||
                AndroidPathSelection.isConfigArchiveExportMode(normalizedMode) -> {
                data.put("target_uri", uri.toString())
                data.put("path", displayName.ifEmpty { uri.toString() })
                AndroidPluginCommands.command(
                    "PATH_SELECTED",
                    data,
                    exportFileMessage(normalizedMode),
                    true,
                )
            }
            AndroidPathSelection.isConfigArchiveImportMode(normalizedMode) -> {
                val maxBytes =
                    if (displayName.lowercase(Locale.ROOT).endsWith(".json")) {
                        AndroidPrivateFiles.MAX_CONFIG_JSON_BYTES
                    } else {
                        AndroidPrivateFiles.MAX_CONFIG_ARCHIVE_BYTES
                    }
                data.put(
                    "content_base64",
                    AndroidPrivateFiles.readUriBase64(context, uri, maxBytes),
                )
                data.put("path", displayName.ifEmpty { uri.toString() })
                AndroidPluginCommands.command(
                    "PATH_SELECTED",
                    data,
                    AndroidLocalization.text("已读取配置压缩包。", "Config archive loaded."),
                    true,
                )
            }
            AndroidPathSelection.isConfigImportMode(normalizedMode) -> {
                data.put("content", AndroidPrivateFiles.readUriText(context, uri))
                data.put("path", displayName.ifEmpty { uri.toString() })
                AndroidPluginCommands.command(
                    "PATH_SELECTED",
                    data,
                    AndroidLocalization.text("已读取配置文件。", "Config file loaded."),
                    true,
                )
            }
            else -> {
                val copied =
                    AndroidPrivateFiles.copyImportUriToPrivateFile(context, uri, displayName)
                data.put("path", copied.absolutePath)
                AndroidPluginCommands.command(
                    "PATH_SELECTED",
                    data,
                    AndroidLocalization.text("已选择输入源文件。", "Input source file selected."),
                    true,
                )
            }
        }
    }

    private fun exportFileMessage(mode: String): String {
        return if (
            AndroidPathSelection.isConfigExportMode(mode) ||
                AndroidPathSelection.isConfigArchiveExportMode(mode)
        ) {
            AndroidLocalization.text("已选择配置导出文件。", "Config export file selected.")
        } else {
            AndroidLocalization.text("已选择导出文件。", "Export file selected.")
        }
    }

    private fun exportDirectoryCommand(
        context: Context,
        resultData: Intent,
        uri: Uri,
        data: JSObject,
        displayName: String,
    ): JSObject {
        if (!persistExportTreeUriPermission(context, resultData, uri)) {
            return AndroidPluginCommands.command(
                "PATH_SELECTION_PERMISSION_DENIED",
                data,
                AndroidLocalization.text(
                    "未能获取系统导出目录的持久化读写权限，请重新选择本地下载或文档目录下的子目录。",
                    "Failed to obtain persistent read/write permission for the export directory." +
                        "Please select a subdirectory under Downloads or Documents again.",
                ),
                false,
            )
        }
        releaseStaleTreeUriPermissions(context, uri)
        data.put("target_uri", uri.toString())
        data.put("path", displayName.ifEmpty { uri.toString() })
        return AndroidPluginCommands.command(
            "PATH_SELECTED",
            data,
            AndroidLocalization.text("已选择导出目录。", "Export directory selected."),
            true,
        )
    }

    @SuppressLint("WrongConstant")
    private fun persistExportTreeUriPermission(context: Context, data: Intent, uri: Uri): Boolean {
        val rwMask = Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION
        val flags = data.flags and rwMask
        if (flags == 0) {
            return false
        }
        return try {
            context.contentResolver.takePersistableUriPermission(uri, flags)
            AndroidTargetOpener.hasPersistedUriPermission(context, uri)
        } catch (error: SecurityException) {
            Log.e(TAG, "Failed to persist SAF export directory permission for $uri", error)
            false
        }
    }

    private fun releaseStaleTreeUriPermissions(context: Context, activeUri: Uri) {
        val flags = Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION
        val persisted = context.contentResolver.persistedUriPermissions.toList()
        for (permission in persisted) {
            val oldUri = permission.uri
            if (oldUri != activeUri && DocumentsContract.isTreeUri(oldUri)) {
                try {
                    context.contentResolver.releasePersistableUriPermission(oldUri, flags)
                } catch (error: SecurityException) {
                    Log.w(TAG, "Failed to release stale SAF tree permission for $oldUri", error)
                }
            }
        }
    }
}
