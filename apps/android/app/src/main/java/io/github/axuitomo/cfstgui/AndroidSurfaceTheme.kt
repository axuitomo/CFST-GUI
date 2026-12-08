package io.github.axuitomo.cfstgui

import android.content.Context
import android.content.res.Configuration
import androidx.core.content.edit

/**
 * 记住前端当前的主题（浅色 / 深色）及是否跟随系统，供启动窗口主题、Activity 窗口背景和 WebView 底色复用。 跟随系统模式下直接按系统 uiMode
 * 判定明暗，避免系统切换深浅色后冷启动或配置变更沿用过期缓存。
 */
object AndroidSurfaceTheme {
    private const val PREFS_NAME = "cfst_android_surface_theme"
    private const val KEY_DARK = "dark"
    private const val KEY_FOLLOW_SYSTEM = "follow_system"

    @JvmStatic
    fun dark(context: Context): Boolean {
        return context
            .getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            .getBoolean(KEY_DARK, false)
    }

    @JvmStatic
    fun followSystem(context: Context): Boolean {
        return context
            .getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            .getBoolean(KEY_FOLLOW_SYSTEM, false)
    }

    @JvmStatic
    fun isSystemDark(context: Context): Boolean {
        return (context.resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) ==
            Configuration.UI_MODE_NIGHT_YES
    }

    @JvmStatic
    fun effectiveDark(context: Context): Boolean {
        return if (followSystem(context)) isSystemDark(context) else dark(context)
    }

    @JvmStatic
    fun setDark(context: Context, dark: Boolean) {
        setSurfaceTheme(context, dark, followSystem = false)
    }

    @JvmStatic
    fun setSurfaceTheme(context: Context, dark: Boolean, followSystem: Boolean) {
        context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE).edit {
            putBoolean(KEY_DARK, dark)
            putBoolean(KEY_FOLLOW_SYSTEM, followSystem)
        }
    }
}
