package io.github.axuitomo.cfstgui

import android.content.Context
import android.database.Cursor
import android.net.Uri
import android.provider.OpenableColumns
import android.util.Base64
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileOutputStream
import java.io.InputStream
import java.io.OutputStream

object AndroidPrivateFiles {
    private const val BYTES_PER_MIB = 1024L * 1024L
    internal const val MAX_CONFIG_ARCHIVE_BYTES = 32L * BYTES_PER_MIB
    internal const val MAX_CONFIG_JSON_BYTES = 32L * BYTES_PER_MIB
    private const val EXPORT_CACHE_MAX_AGE_MS = 60L * 60L * 1000L

    @JvmStatic
    fun cleanupExportCache(context: Context, nowMs: Long = System.currentTimeMillis()): Int {
        val exportDir = File(context.cacheDir, "export")
        val files = exportDir.listFiles() ?: return 0
        var deleted = 0
        for (file in files) {
            if (
                file.isFile &&
                    nowMs - file.lastModified() >= EXPORT_CACHE_MAX_AGE_MS &&
                    file.delete()
            ) {
                deleted++
            }
        }
        return deleted
    }

    @JvmStatic
    fun queryDisplayName(context: Context, uri: Uri): String {
        var cursor: Cursor? = null
        try {
            cursor = context.contentResolver.query(uri, null, null, null, null)
            if (cursor != null && cursor.moveToFirst()) {
                val index = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                if (index >= 0) {
                    return cursor.getString(index).orEmpty()
                }
            }
        } catch (_: Exception) {
            // Fall back to URI path below.
        } finally {
            cursor?.close()
        }
        return uri.lastPathSegment.orEmpty()
    }

    @JvmStatic
    fun copyImportUriToPrivateFile(context: Context, uri: Uri, displayName: String?): File {
        val dir = File(AndroidStorageState.defaultRuntimeDir(context), "imports")
        if (!dir.exists() && !dir.mkdirs()) {
            error(
                AndroidLocalization.text("创建导入目录失败：", "Failed to create import directory: ") +
                    dir.absolutePath,
            )
        }
        val name = sanitizeFileName(displayName).ifEmpty { "source.txt" }
        val target = File(dir, System.currentTimeMillis().toString() + "-" + name)
        context.contentResolver.openInputStream(uri).use { input ->
            if (input == null) {
                error(
                    AndroidLocalization.text("无法读取选择的文件。", "Unable to read the selected file."),
                )
            }
            FileOutputStream(target).use { output ->
                copy(input, output, MAX_CONFIG_ARCHIVE_BYTES, target)
            }
        }
        return target
    }

    @JvmStatic
    fun readUriText(context: Context, uri: Uri): String {
        context.contentResolver.openInputStream(uri).use { input ->
            if (input == null) {
                error(
                    AndroidLocalization.text(
                        "无法读取选择的配置文件。",
                        "Unable to read the selected config file.",
                    ),
                )
            }
            ByteArrayOutputStream().use { output ->
                copy(input, output, MAX_CONFIG_JSON_BYTES)
                return output.toString(Charsets.UTF_8.name())
            }
        }
    }

    @JvmStatic
    @JvmOverloads
    fun readUriBase64(
        context: Context,
        uri: Uri,
        maxBytes: Long = MAX_CONFIG_ARCHIVE_BYTES,
    ): String {
        context.contentResolver.openInputStream(uri).use { input ->
            if (input == null) {
                error(
                    AndroidLocalization.text(
                        "无法读取选择的配置文件。",
                        "Unable to read the selected config file.",
                    ),
                )
            }
            ByteArrayOutputStream().use { output ->
                copy(input, output, maxBytes)
                return Base64.encodeToString(output.toByteArray(), Base64.NO_WRAP)
            }
        }
    }

    @JvmStatic
    fun sanitizeFileName(value: String?): String =
        value?.replace(Regex("[\\\\/:*?\"<>|]"), "_")?.trim().orEmpty()

    private fun copy(
        input: InputStream,
        output: OutputStream,
        maxBytes: Long = Long.MAX_VALUE,
        cleanupFile: File? = null,
    ) {
        val buffer = ByteArray(8192)
        var total = 0L
        while (true) {
            val read = input.read(buffer)
            if (read < 0) {
                return
            }
            if (read > 0) {
                total += read.toLong()
                if (total > maxBytes) {
                    cleanupFile?.delete()
                    error(
                        AndroidLocalization.text(
                            "所选文件超过 ${maxBytes / BYTES_PER_MIB} MiB 上限。",
                            "Selected file exceeds the ${maxBytes / BYTES_PER_MIB} MiB limit.",
                        ),
                    )
                }
                output.write(buffer, 0, read)
            }
        }
    }
}
