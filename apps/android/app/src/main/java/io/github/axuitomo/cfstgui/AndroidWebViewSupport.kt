package io.github.axuitomo.cfstgui

/** Android System WebView version gate matching Capacitor's `android.minWebViewVersion` check. */
object AndroidWebViewSupport {
    const val MIN_WEBVIEW_MAJOR = 111
    const val MIN_HUAWEI_WEBVIEW_MAJOR = 10

    private val VERSION_PATTERN = Regex("(\\d+)")

    @JvmStatic
    fun isSupported(packageName: String?, versionName: String?): Boolean {
        val major = parseMajor(versionName)
        val required =
            if (packageName == "com.huawei.webview") {
                MIN_HUAWEI_WEBVIEW_MAJOR
            } else {
                MIN_WEBVIEW_MAJOR
            }
        return packageName != null && major != null && major >= required
    }

    @JvmStatic
    fun parseMajor(versionName: String?): Int? {
        val match = VERSION_PATTERN.find(versionName.orEmpty())
        return match?.groupValues?.get(1)?.toIntOrNull()
    }
}
