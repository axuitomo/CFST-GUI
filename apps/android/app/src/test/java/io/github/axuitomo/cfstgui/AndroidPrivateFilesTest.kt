package io.github.axuitomo.cfstgui

import android.net.Uri
import java.io.File
import java.nio.charset.StandardCharsets
import java.nio.file.Files
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class AndroidPrivateFilesTest {
    @Test
    fun sanitizesFileNames() {
        assertEquals(".._result.csv", AndroidPrivateFiles.sanitizeFileName("../result.csv"))
        assertEquals("a_b_c_.txt", AndroidPrivateFiles.sanitizeFileName(" a:b?c*.txt "))
        assertEquals("", AndroidPrivateFiles.sanitizeFileName(null))
    }

    @Test
    fun readsUriTextAndBase64() {
        val context = RuntimeEnvironment.getApplication()
        val source = File(context.cacheDir, "config.json")
        Files.write(source.toPath(), "{\"ok\":true}".toByteArray(StandardCharsets.UTF_8))
        val uri = Uri.fromFile(source)

        assertEquals("{\"ok\":true}", AndroidPrivateFiles.readUriText(context, uri))
        assertEquals("eyJvayI6dHJ1ZX0=", AndroidPrivateFiles.readUriBase64(context, uri))
    }

    @Test
    fun copiesImportUriToPrivateFile() {
        val context = RuntimeEnvironment.getApplication()
        val source = File(context.cacheDir, "source.csv")
        Files.write(source.toPath(), "ip,latency".toByteArray(StandardCharsets.UTF_8))

        val copied =
            AndroidPrivateFiles.copyImportUriToPrivateFile(
                context,
                Uri.fromFile(source),
                "../source.csv",
            )

        val expectedDir = File(AndroidStorageState.defaultRuntimeDir(context), "imports")
        assertEquals(expectedDir.canonicalPath, requireNotNull(copied.parentFile).canonicalPath)
        assertTrue(copied.name.endsWith("-.._source.csv"))
        assertEquals(
            "ip,latency",
            String(Files.readAllBytes(copied.toPath()), StandardCharsets.UTF_8),
        )
    }

    @Test
    fun cleanupExportCacheDeletesOnlyExpiredFiles() {
        val context = RuntimeEnvironment.getApplication()
        val exportDir = File(context.cacheDir, "export").apply { mkdirs() }
        val expired =
            File(exportDir, "old.zip").apply {
                writeText("old")
                setLastModified(1_000L)
            }
        val fresh =
            File(exportDir, "fresh.zip").apply {
                writeText("fresh")
                setLastModified(100_000_000L)
            }

        val deleted =
            AndroidPrivateFiles.cleanupExportCache(context, nowMs = 100_000_000L + 60_000L)

        assertEquals(1, deleted)
        assertFalse(expired.exists())
        assertTrue(fresh.exists())
    }

    @Test(expected = IllegalStateException::class)
    fun readUriBase64RejectsFilesExceedingCustomLimit() {
        val context = RuntimeEnvironment.getApplication()
        val source = File(context.cacheDir, "oversized.json")
        Files.write(source.toPath(), "123456789".toByteArray(StandardCharsets.UTF_8))

        AndroidPrivateFiles.readUriBase64(context, Uri.fromFile(source), maxBytes = 4L)
    }
}
