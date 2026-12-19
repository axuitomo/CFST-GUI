package io.github.axuitomo.cfstgui

import android.content.Context
import androidx.core.content.edit
import java.util.Locale

/**
 * Android 原生层（插件、前台服务、通知、安装器流程）的双语文案与语言状态。
 *
 * 前端在应用内切换语言或冷启动同步时调用 `SetLanguage`，把解析后的 locale 写入本对象的 SharedPreferences； 进程随后启动的前台服务在 `onCreate`
 * 里调用 [initialize] 恢复缓存。尚未同步过语言（首次安装、升级后的第一次启动、 纯原生测试）时默认中文，前端启动后会立即调用 `SetLanguage`
 * 同步当前解析语言并持久化，后续原生服务按持久化结果输出。
 */
object AndroidLocalization {
    const val LOCALE_ZH_CN = "zh-CN"
    const val LOCALE_EN_US = "en-US"

    private const val PREFS_NAME = "cfst_android_locale"
    private const val KEY_LOCALE = "locale"

    @Volatile private var cachedLocale: String? = null
    @Volatile private var initialized = false
    @Volatile private var testLocaleOverride: String? = null

    @JvmStatic
    fun initialize(context: Context) {
        if (initialized) {
            return
        }
        synchronized(this) {
            if (initialized) {
                return
            }
            val stored =
                context.applicationContext
                    .getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
                    .getString(KEY_LOCALE, null)
            cachedLocale = stored?.let(::normalizeLocaleOrNull)
            initialized = true
        }
    }

    @JvmStatic
    fun setLocale(context: Context, rawLocale: String?) {
        val normalized = normalizeLocaleOrNull(rawLocale)
        cachedLocale = normalized
        initialized = true
        val prefs =
            context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        prefs.edit {
            if (normalized == null) {
                remove(KEY_LOCALE)
            } else {
                putString(KEY_LOCALE, normalized)
            }
        }
    }

    @JvmStatic fun currentLocale(): String = testLocaleOverride ?: cachedLocale ?: LOCALE_ZH_CN

    @JvmStatic fun isEnglish(): Boolean = currentLocale() == LOCALE_EN_US

    @JvmStatic fun text(zh: String, en: String): String = if (isEnglish()) en else zh

    @JvmStatic
    fun textf(zh: String, en: String, vararg args: Any): String {
        val template = text(zh, en)
        return if (args.isEmpty()) template else String.format(Locale.ROOT, template, *args)
    }

    @JvmStatic
    fun normalizeLocaleOrNull(rawLocale: String?): String? {
        val normalized = rawLocale?.trim()?.lowercase(Locale.ROOT)?.replace('_', '-').orEmpty()
        if (normalized.isEmpty() || normalized == "auto") {
            return null
        }
        return if (normalized == "zh" || normalized.startsWith("zh-")) {
            LOCALE_ZH_CN
        } else {
            LOCALE_EN_US
        }
    }

    @JvmStatic
    fun setLocaleForTest(locale: String?) {
        testLocaleOverride = locale?.let(::normalizeLocaleOrNull)
    }

    @JvmStatic
    fun resetForTest() {
        testLocaleOverride = null
        cachedLocale = null
        initialized = false
    }
}
