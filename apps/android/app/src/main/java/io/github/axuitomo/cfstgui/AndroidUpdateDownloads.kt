package io.github.axuitomo.cfstgui

import android.content.Context
import android.net.Uri
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileOutputStream
import java.io.InputStream
import java.io.OutputStream
import java.net.HttpURLConnection
import java.net.Proxy
import java.net.URI
import java.net.URL
import java.nio.charset.StandardCharsets
import java.nio.file.AtomicMoveNotSupportedException
import java.nio.file.Files
import java.nio.file.StandardCopyOption
import java.util.Collections
import java.util.UUID
import java.util.concurrent.Callable
import java.util.concurrent.CancellationException
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.ExecutionException
import java.util.concurrent.ExecutorCompletionService
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors
import java.util.concurrent.Future
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

object AndroidUpdateDownloads {
    private val githubDownloadProxyPrefixes =
        arrayOf(
            "https://ghproxy.vip/",
            "https://gh.3w.pm/",
            "https://gh.ddlc.top/",
        )
    private const val updateMetadataTimeoutMs = 8000
    private const val maxMetadataBytes = 2 * 1024 * 1024
    private const val maxErrorBodyBytes = 64 * 1024
    private const val updateDownloadTimeoutMs = 10 * 60 * 1000L
    private const val PROGRESS_EMIT_INTERVAL_MS = 100L
    private const val PERCENT_MAX = 100
    private const val BUFFER_SIZE_BYTES = 8192
    private const val INITIAL_LAST_PERCENT = -2
    private const val APK_MIME_TYPE = "application/vnd.android.package-archive"

    fun interface DownloadProgressListener {
        fun onProgress(bytesRead: Long, totalBytes: Long, percent: Int)
    }

    data class DownloadedUpdatePackage(
        val file: File,
        val uri: Uri,
        val fileName: String,
        val displayPath: String,
    )

    fun interface CandidateDownloader {
        fun download(
            candidateURL: String,
            fileName: String,
            displayPath: String,
            appVersion: String?,
        ): DownloadedUpdatePackage
    }

    private interface CancellableCandidateDownloader : CandidateDownloader {
        fun cancelActiveDownloads()
    }

    fun interface DownloadVerifier {
        fun verify(updatePackage: DownloadedUpdatePackage, expectedSHA256: String?)
    }

    fun interface DownloadRemover {
        fun remove(updatePackage: DownloadedUpdatePackage)
    }

    fun interface PackageUriResolver {
        fun resolve(file: File): Uri
    }

    @JvmStatic
    fun githubDownloadCandidates(rawURL: String?): List<String> {
        val value = rawURL?.trim().orEmpty()
        if (value.isEmpty()) {
            return ArrayList()
        }
        return try {
            val uri = URI(value)
            val host = uri.host
            if (host == null || !host.equals("github.com", ignoreCase = true)) {
                return arrayListOf(value)
            }
            val candidates = ArrayList<String>()
            for (prefix in githubDownloadProxyPrefixes) {
                candidates.add(prefix + value)
            }
            candidates.add(value)
            uniqueURLs(candidates)
        } catch (_: Exception) {
            arrayListOf(value)
        }
    }

    @JvmStatic
    @Suppress("MagicNumber", "LongMethod") // HTTP status codes are protocol values.
    fun readURL(
        rawURL: String?,
        appVersion: String?,
        openConnection: (URL) -> HttpURLConnection = {
            it.openConnection(Proxy.NO_PROXY) as HttpURLConnection
        },
    ): String {
        var address = URI(rawURL?.trim().orEmpty())
        val deadline =
            System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(updateMetadataTimeoutMs.toLong())
        val timeoutExecutor = Executors.newSingleThreadScheduledExecutor()
        try {
            repeat(6) {
                throwIfInterrupted()
                check(System.nanoTime() < deadline) {
                    AndroidLocalization.text(
                        "更新元数据读取超时。",
                        "Timed out while reading update metadata.",
                    )
                }
                check(isOfficialMetadataURL(address.toString())) {
                    AndroidLocalization.text(
                        "更新元数据必须来自 GitHub 官方 HTTPS 地址。",
                        "Update metadata must come from an official GitHub HTTPS URL.",
                    )
                }
                val connection = openConnection(address.toURL())
                val timeoutTask =
                    timeoutExecutor.schedule(
                        { connection.disconnect() },
                        maxOf(0L, deadline - System.nanoTime()),
                        TimeUnit.NANOSECONDS,
                    )
                try {
                    connection.instanceFollowRedirects = false
                    val remainingMs =
                        maxOf(1L, TimeUnit.NANOSECONDS.toMillis(deadline - System.nanoTime()))
                            .toInt()
                    connection.connectTimeout = remainingMs
                    connection.readTimeout = remainingMs
                    connection.setRequestProperty("Accept", "application/vnd.github+json")
                    connection.setRequestProperty("User-Agent", userAgent(appVersion))
                    val status = connection.responseCode
                    if (status in listOf(301, 302, 303, 307, 308)) {
                        val location =
                            connection.getHeaderField("Location")
                                ?: error(
                                    AndroidLocalization.text(
                                        "更新元数据重定向缺少 Location。",
                                        "Update metadata redirect is missing a Location header.",
                                    ),
                                )
                        address = address.resolve(location)
                        return@repeat
                    }
                    check(status in 200..299) {
                        AndroidLocalization.text(
                            "更新元数据读取失败：",
                            "Failed to read update metadata: ",
                        ) + "HTTP $status"
                    }
                    return connection.inputStream.use { input ->
                        val output = ByteArrayOutputStream()
                        val buffer = ByteArray(8192)
                        while (true) {
                            throwIfInterrupted()
                            val count = input.read(buffer)
                            check(System.nanoTime() < deadline) {
                                AndroidLocalization.text(
                                    "更新元数据读取超时。",
                                    "Timed out while reading update metadata.",
                                )
                            }
                            if (count < 0) break
                            check(output.size() + count <= maxMetadataBytes) {
                                AndroidLocalization.text(
                                    "更新元数据超过大小限制。",
                                    "Update metadata exceeds the size limit.",
                                )
                            }
                            output.write(buffer, 0, count)
                        }
                        output.toString(StandardCharsets.UTF_8.name())
                    }
                } finally {
                    timeoutTask.cancel(false)
                    connection.disconnect()
                }
            }
            error(
                AndroidLocalization.text(
                    "更新元数据重定向次数过多。",
                    "Too many update metadata redirects.",
                ),
            )
        } finally {
            timeoutExecutor.shutdownNow()
        }
    }

    @JvmStatic
    @Suppress("MagicNumber") // HTTPS uses port 443.
    fun isOfficialMetadataURL(rawURL: String): Boolean {
        return try {
            val uri = URI(rawURL)
            uri.scheme == "https" &&
                uri.rawUserInfo == null &&
                (uri.port == -1 || uri.port == 443) &&
                uri.host in
                    setOf(
                        "github.com",
                        "api.github.com",
                        "release-assets.githubusercontent.com",
                        "objects.githubusercontent.com",
                    )
        } catch (_: java.net.URISyntaxException) {
            false
        }
    }

    @JvmStatic
    fun downloadUpdatePackage(
        context: Context,
        rawURL: String?,
        fileName: String,
        expectedSHA256: String?,
        appVersion: String?,
    ): DownloadedUpdatePackage {
        return downloadUpdatePackage(context, rawURL, fileName, expectedSHA256, appVersion, null)
    }

    @JvmStatic
    fun downloadUpdatePackage(
        context: Context,
        rawURL: String?,
        fileName: String,
        expectedSHA256: String?,
        appVersion: String?,
        progressListener: DownloadProgressListener?,
    ): DownloadedUpdatePackage {
        return downloadUpdatePackage(
            context,
            rawURL,
            fileName,
            expectedSHA256,
            appVersion,
            progressListener,
        ) { file ->
            AndroidUpdateInstaller.contentUriForFile(context, file)
        }
    }

    @JvmStatic
    fun downloadUpdatePackage(
        context: Context,
        rawURL: String?,
        fileName: String,
        expectedSHA256: String?,
        appVersion: String?,
        uriResolver: PackageUriResolver,
    ): DownloadedUpdatePackage {
        return downloadUpdatePackage(
            context,
            rawURL,
            fileName,
            expectedSHA256,
            appVersion,
            null,
            uriResolver,
        )
    }

    @JvmStatic
    fun downloadUpdatePackage(
        context: Context,
        rawURL: String?,
        fileName: String,
        expectedSHA256: String?,
        appVersion: String?,
        progressListener: DownloadProgressListener?,
        uriResolver: PackageUriResolver,
    ): DownloadedUpdatePackage {
        val trustedSHA256 = AndroidUpdateIntegrity.requireSHA256(expectedSHA256)
        val safeFileName = AndroidUpdateInstaller.safePackageFileName(fileName)
        val displayPath = AndroidUpdateInstaller.displayDownloadPath(safeFileName)
        val finalFile = AndroidUpdateInstaller.updatePackageFile(context, safeFileName)
        AndroidUpdateInstaller.prepareUpdateDirectory(context)
        AndroidUpdateInstaller.deleteUpdatePartFiles(context)
        val progressTracker = ProgressTracker(progressListener)
        progressTracker.emit(0L, 0L, force = true)
        val downloader = HttpCandidateDownloader(context, downloadDeadlineNanos(), progressTracker)
        try {
            val downloadedPart =
                downloadUpdatePackage(
                    rawURL,
                    safeFileName,
                    displayPath,
                    trustedSHA256,
                    appVersion,
                    downloader,
                    DownloadVerifier { updatePackage, expected ->
                        AndroidUpdateIntegrity.verifySHA256(updatePackage.file, expected)
                    },
                    DownloadRemover { updatePackage -> deleteFile(updatePackage.file) },
                )
            moveReplacing(downloadedPart.file, finalFile)
            progressTracker.complete()
            val uri = uriResolver.resolve(finalFile)
            return DownloadedUpdatePackage(finalFile, uri, safeFileName, displayPath)
        } catch (error: Exception) {
            deleteFile(finalFile)
            throw error
        } finally {
            AndroidUpdateInstaller.deleteUpdatePartFiles(context)
        }
    }

    @JvmStatic
    fun downloadUpdatePackage(
        rawURL: String?,
        fileName: String,
        displayPath: String,
        expectedSHA256: String?,
        appVersion: String?,
        downloader: CandidateDownloader,
        verifier: DownloadVerifier,
        remover: DownloadRemover,
    ): DownloadedUpdatePackage {
        val trustedSHA256 = AndroidUpdateIntegrity.requireSHA256(expectedSHA256)
        val candidates = githubDownloadCandidates(rawURL)
        if (candidates.isEmpty()) {
            error(
                AndroidLocalization.text(
                    "下载 APK 缺少有效地址。",
                    "Download URL for the APK is missing or invalid.",
                ),
            )
        }
        if (candidates.size == 1) {
            return downloadAndVerifyCandidate(
                candidates[0],
                fileName,
                displayPath,
                trustedSHA256,
                appVersion,
                downloader,
                verifier,
                remover,
            )
        }
        val executor = Executors.newFixedThreadPool(candidates.size)
        val completion = ExecutorCompletionService<DownloadedUpdatePackage>(executor)
        val futures = ArrayList<Future<DownloadedUpdatePackage>>()
        val winnerClaimed = AtomicBoolean(false)
        for (candidate in candidates) {
            futures.add(
                completion.submit(
                    Callable {
                        downloadAndVerifyCandidate(
                            candidate,
                            fileName,
                            displayPath,
                            trustedSHA256,
                            appVersion,
                            downloader,
                            verifier,
                            remover,
                            winnerClaimed,
                        )
                    },
                ),
            )
        }
        val errors = ArrayList<Exception>()
        var winnerPackage: DownloadedUpdatePackage? = null
        var interruptedError: InterruptedException? = null
        try {
            var completed = 0
            while (
                completed < candidates.size && winnerPackage == null && interruptedError == null
            ) {
                try {
                    winnerPackage = completion.take().get()
                    cancelRemaining(futures, downloader)
                } catch (error: InterruptedException) {
                    Thread.currentThread().interrupt()
                    interruptedError = error
                    cancelRemaining(futures, downloader)
                } catch (_: CancellationException) {
                    // Another candidate already won.
                } catch (error: ExecutionException) {
                    val cause = error.cause
                    errors.add(if (cause is Exception) cause else error)
                }
                completed++
            }
        } finally {
            executor.shutdownNow()
            awaitDownloadTasks(executor)
        }
        if (interruptedError != null) {
            throw IllegalStateException(
                AndroidLocalization.text("下载 APK 已取消。", "APK download canceled."),
                interruptedError,
            )
        }
        if (winnerPackage != null) {
            return winnerPackage
        }
        throw if (errors.isEmpty()) {
            IllegalStateException(
                AndroidLocalization.text("下载 APK 失败。", "APK download failed."),
            )
        } else {
            IllegalStateException(
                AndroidLocalization.text("下载 APK 失败：", "APK download failed: ") +
                    joinErrorMessages(errors),
            )
        }
    }

    @JvmStatic
    fun joinErrorMessages(errors: List<Exception>?): String {
        if (errors == null) {
            return ""
        }
        val builder = StringBuilder()
        for (error in errors) {
            val message = error.message?.trim().orEmpty()
            if (message.isEmpty()) {
                continue
            }
            if (builder.isNotEmpty()) {
                builder.append(AndroidLocalization.text("；", "; "))
            }
            builder.append(message)
        }
        return builder.toString()
    }

    @JvmStatic fun partFileName(fileName: String): String = "$fileName.${UUID.randomUUID()}.part"

    private class ProgressTracker(private val listener: DownloadProgressListener?) {
        private var maxBytesRead: Long = 0L
        private var knownTotalBytes: Long = 0L
        private var lastEmitNanos: Long = 0L
        private var lastPercent: Int = INITIAL_LAST_PERCENT

        fun emit(bytesRead: Long, totalBytes: Long, force: Boolean = false) {
            val target = listener ?: return
            var emitTotal = 0L
            var percent = -1
            var shouldEmit = false
            synchronized(this) {
                if (totalBytes > knownTotalBytes) {
                    knownTotalBytes = totalBytes
                }
                if (bytesRead >= maxBytesRead) {
                    maxBytesRead = bytesRead
                    emitTotal = knownTotalBytes
                    percent =
                        if (emitTotal > 0L) {
                            ((bytesRead * PERCENT_MAX) / emitTotal).toInt().coerceIn(0, PERCENT_MAX)
                        } else {
                            -1
                        }
                    val now = System.nanoTime()
                    val elapsedMs = TimeUnit.NANOSECONDS.toMillis(now - lastEmitNanos)
                    if (force || percent != lastPercent || elapsedMs >= PROGRESS_EMIT_INTERVAL_MS) {
                        lastEmitNanos = now
                        lastPercent = percent
                        shouldEmit = true
                    }
                }
            }
            if (shouldEmit) {
                target.onProgress(bytesRead, emitTotal, percent)
            }
        }

        fun complete() {
            val target = listener ?: return
            val finalBytes: Long
            val finalTotal: Long
            synchronized(this) {
                finalTotal = knownTotalBytes
                finalBytes = maxOf(maxBytesRead, knownTotalBytes)
            }
            target.onProgress(finalBytes, finalTotal, PERCENT_MAX)
        }
    }

    private class HttpCandidateDownloader(
        private val context: Context,
        private val deadlineNanos: Long,
        private val progressTracker: ProgressTracker,
    ) : CancellableCandidateDownloader {
        private val activeConnections =
            Collections.newSetFromMap(ConcurrentHashMap<HttpURLConnection, Boolean>())

        override fun download(
            candidateURL: String,
            fileName: String,
            displayPath: String,
            appVersion: String?,
        ): DownloadedUpdatePackage {
            return downloadCandidateToPartFile(
                context,
                candidateURL,
                fileName,
                displayPath,
                appVersion,
                activeConnections,
                deadlineNanos,
                progressTracker,
            )
        }

        override fun cancelActiveDownloads() {
            for (connection in activeConnections) {
                connection.disconnect()
            }
        }
    }

    private fun downloadAndVerifyCandidate(
        candidateURL: String,
        fileName: String,
        displayPath: String,
        expectedSHA256: String?,
        appVersion: String?,
        downloader: CandidateDownloader,
        verifier: DownloadVerifier,
        remover: DownloadRemover,
        winnerClaimed: AtomicBoolean? = null,
    ): DownloadedUpdatePackage {
        var updatePackage: DownloadedUpdatePackage? = null
        try {
            updatePackage = downloader.download(candidateURL, fileName, displayPath, appVersion)
            verifier.verify(updatePackage, expectedSHA256)
            if (winnerClaimed != null && !winnerClaimed.compareAndSet(false, true)) {
                remover.remove(updatePackage)
                updatePackage = null
                throw CancellationException(
                    AndroidLocalization.text(
                        "另一个更新下载候选已胜出。",
                        "Another update download candidate already won.",
                    ),
                )
            }
            return updatePackage
        } catch (error: Exception) {
            if (updatePackage != null) {
                remover.remove(updatePackage)
            }
            throw error
        }
    }

    private fun downloadCandidateToPartFile(
        context: Context,
        candidateURL: String,
        fileName: String,
        displayPath: String,
        appVersion: String?,
        activeConnections: MutableSet<HttpURLConnection>,
        deadlineNanos: Long,
        progressTracker: ProgressTracker,
    ): DownloadedUpdatePackage {
        val updateDir = AndroidUpdateInstaller.prepareUpdateDirectory(context)
        val partFile = File(updateDir, partFileName(fileName))
        var connection: HttpURLConnection? = null
        val timeoutExecutor = Executors.newSingleThreadScheduledExecutor()
        var timeoutTask: Future<*>? = null
        try {
            throwIfInterrupted()
            throwIfDeadlineExpired(deadlineNanos)
            connection = URL(candidateURL).openConnection(Proxy.NO_PROXY) as HttpURLConnection
            val remainingTimeoutMs = remainingDeadlineMillis(deadlineNanos)
            connection.connectTimeout = remainingTimeoutMs
            connection.readTimeout = remainingTimeoutMs
            connection.setRequestProperty("Accept", APK_MIME_TYPE)
            connection.setRequestProperty("User-Agent", userAgent(appVersion))
            activeConnections.add(connection)
            timeoutTask =
                timeoutExecutor.schedule(
                    { connection.disconnect() },
                    remainingTimeoutMs.toLong(),
                    TimeUnit.MILLISECONDS,
                )
            val status = connection.responseCode
            throwIfDeadlineExpired(deadlineNanos)
            if (status !in 200..299) {
                val text = connection.errorStream.useText()
                error(
                    "HTTP $status" + AndroidLocalization.text("：", ": ") + "$text ($candidateURL)",
                )
            }
            val totalBytes = connection.contentLengthLong
            connection.inputStream.use { input ->
                FileOutputStream(partFile).use { output ->
                    copyWithDeadline(input, output, deadlineNanos, totalBytes, progressTracker)
                }
            }
            throwIfInterrupted()
            throwIfDeadlineExpired(deadlineNanos)
            return DownloadedUpdatePackage(partFile, Uri.fromFile(partFile), fileName, displayPath)
        } catch (error: Exception) {
            deleteFile(partFile)
            if (isDeadlineExpired(deadlineNanos)) {
                throw IllegalStateException(
                    AndroidLocalization.text("下载 APK 超时。", "APK download timed out."),
                    error,
                )
            }
            throw error
        } finally {
            timeoutTask?.cancel(true)
            timeoutExecutor.shutdownNow()
            if (connection != null) {
                activeConnections.remove(connection)
                connection.disconnect()
            }
        }
    }

    private fun awaitDownloadTasks(executor: ExecutorService) {
        try {
            executor.awaitTermination(5, TimeUnit.SECONDS)
        } catch (error: InterruptedException) {
            Thread.currentThread().interrupt()
        }
    }

    private fun cancelRemaining(
        futures: List<Future<DownloadedUpdatePackage>>,
        downloader: CandidateDownloader,
    ) {
        if (downloader is CancellableCandidateDownloader) {
            downloader.cancelActiveDownloads()
        }
        for (future in futures) {
            if (!future.isDone) {
                future.cancel(true)
            }
        }
    }

    private fun moveReplacing(source: File, target: File) {
        target.parentFile?.mkdirs()
        try {
            Files.move(
                source.toPath(),
                target.toPath(),
                StandardCopyOption.REPLACE_EXISTING,
                StandardCopyOption.ATOMIC_MOVE,
            )
        } catch (_: AtomicMoveNotSupportedException) {
            Files.move(source.toPath(), target.toPath(), StandardCopyOption.REPLACE_EXISTING)
        }
    }

    private fun deleteFile(file: File): Int {
        return if (file.isFile && file.delete()) 1 else 0
    }

    private fun InputStream?.useText(): String {
        if (this == null) {
            return ""
        }
        return use { input ->
            ByteArrayOutputStream().use { output ->
                val buffer = ByteArray(BUFFER_SIZE_BYTES)
                var total = 0
                while (total < maxErrorBodyBytes) {
                    throwIfInterrupted()
                    val read = input.read(buffer, 0, minOf(buffer.size, maxErrorBodyBytes - total))
                    if (read < 0) {
                        break
                    }
                    if (read > 0) {
                        output.write(buffer, 0, read)
                        total += read
                    }
                }
                output.toString(StandardCharsets.UTF_8.name())
            }
        }
    }

    private fun uniqueURLs(values: List<String>): List<String> {
        val result = ArrayList<String>()
        for (value in values) {
            val normalized = value.trim()
            if (normalized.isEmpty() || result.contains(normalized)) {
                continue
            }
            result.add(normalized)
        }
        return result
    }

    private fun userAgent(appVersion: String?): String =
        "CFST-GUI/" + appVersion.orEmpty().ifEmpty { "1.0" }

    private fun downloadDeadlineNanos(): Long =
        System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(updateDownloadTimeoutMs)

    private fun remainingDeadlineMillis(deadlineNanos: Long): Int {
        val remainingNanos = deadlineNanos - System.nanoTime()
        if (remainingNanos <= 0L) {
            error(
                AndroidLocalization.text("下载 APK 超时。", "APK download timed out."),
            )
        }
        val remainingMillis = TimeUnit.NANOSECONDS.toMillis(remainingNanos).coerceAtLeast(1L)
        return remainingMillis.coerceAtMost(Int.MAX_VALUE.toLong()).toInt()
    }

    private fun isDeadlineExpired(deadlineNanos: Long): Boolean = System.nanoTime() >= deadlineNanos

    private fun throwIfDeadlineExpired(deadlineNanos: Long) {
        if (isDeadlineExpired(deadlineNanos)) {
            error(
                AndroidLocalization.text("下载 APK 超时。", "APK download timed out."),
            )
        }
    }

    private fun copyWithDeadline(
        input: InputStream,
        output: OutputStream,
        deadlineNanos: Long,
        totalBytes: Long,
        progressTracker: ProgressTracker,
    ) {
        val buffer = ByteArray(BUFFER_SIZE_BYTES)
        var written = 0L
        if (totalBytes > 0L) {
            progressTracker.emit(0L, totalBytes, force = true)
        }
        while (true) {
            throwIfInterrupted()
            throwIfDeadlineExpired(deadlineNanos)
            val read = input.read(buffer)
            if (read < 0) {
                progressTracker.emit(written, totalBytes, force = true)
                return
            }
            if (read > 0) {
                output.write(buffer, 0, read)
                written += read.toLong()
                progressTracker.emit(written, totalBytes)
            }
        }
    }

    private fun throwIfInterrupted() {
        if (Thread.currentThread().isInterrupted) {
            throw InterruptedException(
                AndroidLocalization.text("更新请求已取消。", "Update request canceled."),
            )
        }
    }
}
