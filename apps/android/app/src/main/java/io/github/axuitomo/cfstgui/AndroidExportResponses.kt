package io.github.axuitomo.cfstgui

import android.content.Context
import android.util.Base64
import java.nio.charset.StandardCharsets
import org.json.JSONArray
import org.json.JSONObject

object AndroidExportResponses {
    @JvmStatic
    fun writeConfigExportToURI(context: Context, responseJSON: String, targetURI: String?): String {
        return writeTextExport(
            context,
            responseJSON,
            targetURI,
            "content",
            "cfst-gui-config.json",
            AndroidLocalization.text(
                "配置导出内容为空，未写入系统选择的目标。",
                "Config export content is empty; nothing was written to the selected target.",
            ),
            AndroidLocalization.text(
                "Android 配置导出到系统文件失败：",
                "Failed to export Android config to the system file: ",
            ),
            null,
        )
    }

    @JvmStatic
    fun writeConfigArchiveToURI(
        context: Context,
        responseJSON: String,
        targetURI: String?,
    ): String {
        return writeBase64Export(
            context,
            responseJSON,
            targetURI,
            "cfst-gui-config.zip",
            AndroidLocalization.text(
                "配置压缩包内容为空，未写入系统选择的目标。",
                "Config archive content is empty; nothing was written to the selected target.",
            ),
            AndroidLocalization.text(
                "Android 配置压缩包导出到系统文件失败：",
                "Failed to export Android config archive to the system file: ",
            ),
            null,
        )
    }

    @JvmStatic
    fun writeDiagnosticPackageExportToURI(
        context: Context,
        responseJSON: String,
        targetURI: String?,
    ): String {
        return writeBase64Export(
            context,
            responseJSON,
            targetURI,
            "cfst-diagnostics.zip",
            AndroidLocalization.text(
                "诊断包内容为空，未写入系统选择的目标。",
                "Diagnostics package content is empty; nothing was written to the selected target.",
            ),
            AndroidLocalization.text(
                "Android 诊断包导出到系统文件失败：",
                "Failed to export Android diagnostics package to the system file: ",
            ),
            FailedCommand("DIAGNOSTIC_PACKAGE_WRITE_FAILED"),
        )
    }

    @JvmStatic
    fun writeCSVExportToURI(context: Context, responseJSON: String, targetURI: String?): String {
        return writeBase64Export(
            context,
            responseJSON,
            targetURI,
            "result.csv",
            AndroidLocalization.text(
                "CSV 导出内容为空，未写入系统选择的目标。",
                "CSV export content is empty; nothing was written to the selected target.",
            ),
            AndroidLocalization.text(
                "Android CSV 导出到系统文件失败：",
                "Failed to export Android CSV to the system file: ",
            ),
            FailedCommand("RESULTS_CSV_EXPORT_WRITE_FAILED"),
        )
    }

    @JvmStatic
    fun writeDebugLogExportToURI(
        context: Context,
        responseJSON: String,
        targetURI: String?,
    ): String {
        return writeBase64Export(
            context,
            responseJSON,
            targetURI,
            "cfip-log.txt",
            AndroidLocalization.text(
                "调试日志内容为空，未写入系统选择的目标。",
                "Debug log content is empty; nothing was written to the selected target.",
            ),
            AndroidLocalization.text(
                "Android 调试日志导出到系统文件失败：",
                "Failed to export Android debug log to the system file: ",
            ),
            FailedCommand("DEBUG_LOG_EXPORT_WRITE_FAILED"),
        )
    }

    private fun writeTextExport(
        context: Context,
        responseJSON: String,
        targetURI: String?,
        contentField: String,
        fallbackFileName: String,
        emptyMessage: String,
        failurePrefix: String,
        failedCommand: FailedCommand?,
    ): String {
        return try {
            val command = JSONObject(responseJSON)
            val data = command.optJSONObject("data") ?: return responseJSON
            val content = data.optString(contentField, "")
            if (content.isEmpty()) {
                return exportWriteFailed(command, data, emptyMessage, failedCommand)
            }
            val writtenURI =
                AndroidStorageBridge.writeBytesToSafTarget(
                    context,
                    targetURI,
                    data.optString("file_name", fallbackFileName),
                    content.toByteArray(StandardCharsets.UTF_8),
                    true,
                )
            markWritten(data, writtenURI, contentField)
            command.toString()
        } catch (error: Exception) {
            writeFailureResponse(responseJSON, failurePrefix + error.message, failedCommand)
        }
    }

    private fun writeBase64Export(
        context: Context,
        responseJSON: String,
        targetURI: String?,
        fallbackFileName: String,
        emptyMessage: String,
        failurePrefix: String,
        failedCommand: FailedCommand?,
    ): String {
        return try {
            val command = JSONObject(responseJSON)
            val data = command.optJSONObject("data") ?: return responseJSON
            val contentBase64 = data.optString("content_base64", "")
            if (contentBase64.isEmpty()) {
                return exportWriteFailed(command, data, emptyMessage, failedCommand)
            }
            val content = Base64.decode(contentBase64, Base64.DEFAULT)
            val writtenURI =
                AndroidStorageBridge.writeBytesToSafTarget(
                    context,
                    targetURI,
                    data.optString("file_name", fallbackFileName),
                    content,
                    true,
                )
            markWritten(data, writtenURI, "content_base64")
            command.toString()
        } catch (error: Exception) {
            writeFailureResponse(responseJSON, failurePrefix + error.message, failedCommand)
        }
    }

    private fun writeFailureResponse(
        responseJSON: String,
        message: String,
        failedCommand: FailedCommand?,
    ): String {
        return try {
            val command = JSONObject(responseJSON)
            val data = command.optJSONObject("data")
            exportWriteFailed(command, data, message, failedCommand)
        } catch (_: Exception) {
            responseJSON
        }
    }

    private fun markWritten(data: JSONObject, writtenURI: String, contentField: String) {
        data.put("target_uri", writtenURI)
        data.put("path", writtenURI)
        data.remove(contentField)
    }

    private fun exportWriteFailed(
        command: JSONObject,
        data: JSONObject?,
        message: String,
        failedCommand: FailedCommand?,
    ): String {
        appendWarning(command, data, message)
        if (failedCommand != null) {
            command.put("code", failedCommand.code)
            command.put("message", message)
            command.put("ok", false)
        }
        return command.toString()
    }

    private fun appendWarning(command: JSONObject, data: JSONObject?, warning: String) {
        var topWarnings = command.optJSONArray("warnings")
        if (topWarnings == null) {
            topWarnings = JSONArray()
            command.put("warnings", topWarnings)
        }
        topWarnings.put(warning)
        if (data != null) {
            var dataWarnings = data.optJSONArray("warnings")
            if (dataWarnings == null) {
                dataWarnings = JSONArray()
                data.put("warnings", dataWarnings)
            }
            dataWarnings.put(warning)
        }
    }

    private class FailedCommand(val code: String)
}
