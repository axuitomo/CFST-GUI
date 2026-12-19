package io.github.axuitomo.cfstgui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidWebViewSupportTest {
    @Test
    fun acceptsSupportedChromiumWebViewVersions() {
        assertTrue(AndroidWebViewSupport.isSupported("com.google.android.webview", "111.0.5563.58"))
        assertTrue(AndroidWebViewSupport.isSupported("com.android.chrome", "120.0.6099.144"))
    }

    @Test
    fun rejectsOldOrMissingWebViewVersions() {
        assertFalse(
            AndroidWebViewSupport.isSupported("com.google.android.webview", "110.0.5481.65"),
        )
        assertFalse(AndroidWebViewSupport.isSupported("com.google.android.webview", null))
        assertFalse(AndroidWebViewSupport.isSupported(null, "111.0.0"))
    }

    @Test
    fun huaweiWebViewUsesCapacitorDefaultMinimum() {
        assertTrue(AndroidWebViewSupport.isSupported("com.huawei.webview", "10.1.0"))
        assertFalse(AndroidWebViewSupport.isSupported("com.huawei.webview", "9.0.0"))
    }

    @Test
    fun parsesLeadingMajorVersion() {
        assertEquals(111, AndroidWebViewSupport.parseMajor("111.0.5563.58"))
        assertEquals(111, AndroidWebViewSupport.parseMajor("version-111.0.0"))
    }
}
