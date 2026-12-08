package io.github.axuitomo.cfstgui

import android.content.Context
import android.content.res.Configuration
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class AndroidSurfaceThemeTest {
    @Before
    fun resetPreferences() {
        RuntimeEnvironment.getApplication()
            .getSharedPreferences("cfst_android_surface_theme", Context.MODE_PRIVATE)
            .edit()
            .clear()
            .commit()
    }

    @Test
    fun themeDefaultsToLightAndPersistsTheLastKnownValue() {
        val context = RuntimeEnvironment.getApplication()

        assertFalse(AndroidSurfaceTheme.dark(context))
        assertFalse(AndroidSurfaceTheme.followSystem(context))

        AndroidSurfaceTheme.setDark(context, true)
        assertTrue(AndroidSurfaceTheme.dark(context))
        assertFalse(AndroidSurfaceTheme.followSystem(context))
        assertTrue(AndroidSurfaceTheme.effectiveDark(context))

        AndroidSurfaceTheme.setDark(context, false)
        assertFalse(AndroidSurfaceTheme.dark(context))
        assertFalse(AndroidSurfaceTheme.effectiveDark(context))
    }

    @Test
    fun followSystemReadsNightModeFromConfiguration() {
        val baseContext = RuntimeEnvironment.getApplication()
        val nightConfig =
            Configuration(baseContext.resources.configuration).apply {
                uiMode =
                    (uiMode and Configuration.UI_MODE_NIGHT_MASK.inv()) or
                        Configuration.UI_MODE_NIGHT_YES
            }
        val nightContext = baseContext.createConfigurationContext(nightConfig)

        AndroidSurfaceTheme.setSurfaceTheme(nightContext, dark = false, followSystem = true)
        assertTrue(AndroidSurfaceTheme.followSystem(nightContext))
        assertTrue(AndroidSurfaceTheme.isSystemDark(nightContext))
        assertTrue(AndroidSurfaceTheme.effectiveDark(nightContext))

        AndroidSurfaceTheme.setSurfaceTheme(nightContext, dark = false, followSystem = false)
        assertFalse(AndroidSurfaceTheme.effectiveDark(nightContext))
    }
}
