package io.github.axuitomo.cfstgui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidWindowInsetsTest {
    @Test
    fun firstInitializationAppliesSystemBarsEvenBeforeFocus() {
        val state = AndroidWindowInsetsState()

        val result =
            state.update(
                WindowInsetsInput(
                    systemBarsLeft = 0,
                    systemBarsTop = 96,
                    systemBarsRight = 0,
                    systemBarsBottom = 128,
                    imeBottom = 0,
                    imeVisible = false,
                    hasWindowFocus = false,
                    isInMultiWindowMode = false,
                ),
            )

        assertTrue(result.changed)
        assertEquals(
            WindowInsetsPadding(left = 0, top = 96, right = 0, bottom = 128),
            result.padding,
        )
    }

    @Test
    fun notificationShadeUnfocusedFreezesFourEdgesSystemBars() {
        val state = AndroidWindowInsetsState()
        state.update(
            WindowInsetsInput(
                systemBarsLeft = 12,
                systemBarsTop = 96,
                systemBarsRight = 16,
                systemBarsBottom = 128,
                imeBottom = 0,
                imeVisible = false,
                hasWindowFocus = true,
                isInMultiWindowMode = false,
            ),
        )

        val shadeDown =
            state.update(
                WindowInsetsInput(
                    systemBarsLeft = 0,
                    systemBarsTop = 0,
                    systemBarsRight = 0,
                    systemBarsBottom = 0,
                    imeBottom = 0,
                    imeVisible = false,
                    hasWindowFocus = false,
                    isInMultiWindowMode = false,
                ),
            )

        assertFalse(shadeDown.changed)
        assertEquals(
            WindowInsetsPadding(left = 12, top = 96, right = 16, bottom = 128),
            shadeDown.padding,
        )
    }

    @Test
    fun multiWindowModeDoesNotFreezeWhenUnfocused() {
        val state = AndroidWindowInsetsState()
        state.update(
            WindowInsetsInput(
                systemBarsLeft = 0,
                systemBarsTop = 96,
                systemBarsRight = 0,
                systemBarsBottom = 128,
                imeBottom = 0,
                imeVisible = false,
                hasWindowFocus = true,
                isInMultiWindowMode = true,
            ),
        )

        val splitResized =
            state.update(
                WindowInsetsInput(
                    systemBarsLeft = 0,
                    systemBarsTop = 0,
                    systemBarsRight = 0,
                    systemBarsBottom = 64,
                    imeBottom = 0,
                    imeVisible = false,
                    hasWindowFocus = false,
                    isInMultiWindowMode = true,
                ),
            )

        assertTrue(splitResized.changed)
        assertEquals(
            WindowInsetsPadding(left = 0, top = 0, right = 0, bottom = 64),
            splitResized.padding,
        )
    }

    @Test
    fun keyboardShowAndHideReturnsBottomToNavBar() {
        val state = AndroidWindowInsetsState()
        state.update(
            WindowInsetsInput(
                systemBarsLeft = 0,
                systemBarsTop = 96,
                systemBarsRight = 0,
                systemBarsBottom = 128,
                imeBottom = 0,
                imeVisible = false,
                hasWindowFocus = true,
                isInMultiWindowMode = false,
            ),
        )

        val imeShown =
            state.update(
                WindowInsetsInput(
                    systemBarsLeft = 0,
                    systemBarsTop = 96,
                    systemBarsRight = 0,
                    systemBarsBottom = 128,
                    imeBottom = 860,
                    imeVisible = true,
                    hasWindowFocus = true,
                    isInMultiWindowMode = false,
                ),
            )
        assertTrue(imeShown.changed)
        assertEquals(
            WindowInsetsPadding(left = 0, top = 96, right = 0, bottom = 860),
            imeShown.padding,
        )

        // 即使系统在 imeVisible=false 时仍残留旧 imeBottom 数值，也必须归零回退到导航栏基线。
        val imeHidden =
            state.update(
                WindowInsetsInput(
                    systemBarsLeft = 0,
                    systemBarsTop = 96,
                    systemBarsRight = 0,
                    systemBarsBottom = 128,
                    imeBottom = 860,
                    imeVisible = false,
                    hasWindowFocus = true,
                    isInMultiWindowMode = false,
                ),
            )
        assertTrue(imeHidden.changed)
        assertEquals(
            WindowInsetsPadding(left = 0, top = 96, right = 0, bottom = 128),
            imeHidden.padding,
        )
    }

    @Test
    fun keyboardDismissWhileUnfocusedStillZerosImeAndPreservesFrozenSystemBars() {
        val state = AndroidWindowInsetsState()
        state.update(
            WindowInsetsInput(
                systemBarsLeft = 0,
                systemBarsTop = 96,
                systemBarsRight = 0,
                systemBarsBottom = 128,
                imeBottom = 840,
                imeVisible = true,
                hasWindowFocus = true,
                isInMultiWindowMode = false,
            ),
        )

        val dismissedUnfocused =
            state.update(
                WindowInsetsInput(
                    systemBarsLeft = 0,
                    systemBarsTop = 0,
                    systemBarsRight = 0,
                    systemBarsBottom = 0,
                    imeBottom = 0,
                    imeVisible = false,
                    hasWindowFocus = false,
                    isInMultiWindowMode = false,
                ),
            )

        assertTrue(dismissedUnfocused.changed)
        assertEquals(
            WindowInsetsPadding(left = 0, top = 96, right = 0, bottom = 128),
            dismissedUnfocused.padding,
        )
    }

    @Test
    fun landscapeWithLegitimateZeroTopUsesIndependentBooleanBaseline() {
        val state = AndroidWindowInsetsState()
        val landscapeInitial =
            state.update(
                WindowInsetsInput(
                    systemBarsLeft = 108,
                    systemBarsTop = 0,
                    systemBarsRight = 0,
                    systemBarsBottom = 48,
                    imeBottom = 0,
                    imeVisible = false,
                    hasWindowFocus = true,
                    isInMultiWindowMode = false,
                ),
            )
        assertTrue(landscapeInitial.changed)
        assertEquals(
            WindowInsetsPadding(left = 108, top = 0, right = 0, bottom = 48),
            landscapeInitial.padding,
        )

        // 若误用 top == 0 当未初始化哨兵，失焦瞬态的 (0, 96, 0, 0) 会覆盖掉横屏真实基线。
        val shadeUnfocused =
            state.update(
                WindowInsetsInput(
                    systemBarsLeft = 0,
                    systemBarsTop = 96,
                    systemBarsRight = 0,
                    systemBarsBottom = 0,
                    imeBottom = 0,
                    imeVisible = false,
                    hasWindowFocus = false,
                    isInMultiWindowMode = false,
                ),
            )
        assertFalse(shadeUnfocused.changed)
        assertEquals(
            WindowInsetsPadding(left = 108, top = 0, right = 0, bottom = 48),
            shadeUnfocused.padding,
        )
    }

    @Test
    fun duplicateSameInsetsAreDeduplicated() {
        val state = AndroidWindowInsetsState()
        val first =
            state.update(
                WindowInsetsInput(
                    systemBarsLeft = 0,
                    systemBarsTop = 96,
                    systemBarsRight = 0,
                    systemBarsBottom = 128,
                    imeBottom = 0,
                    imeVisible = false,
                    hasWindowFocus = true,
                    isInMultiWindowMode = false,
                ),
            )
        val second =
            state.update(
                WindowInsetsInput(
                    systemBarsLeft = 0,
                    systemBarsTop = 96,
                    systemBarsRight = 0,
                    systemBarsBottom = 128,
                    imeBottom = 0,
                    imeVisible = false,
                    hasWindowFocus = true,
                    isInMultiWindowMode = false,
                ),
            )

        assertTrue(first.changed)
        assertFalse(second.changed)
        assertEquals(first.padding, second.padding)
    }

    @Test
    fun legacyApiFallsBackWhenImeTypeIsHiddenWithoutDoubleCountingNavBar() {
        val resolved =
            AndroidWindowInsetsState.resolveImeInsets(
                ImeInsetsInput(
                    sdkInt = 28,
                    imeVisible = false,
                    imeBottom = 0,
                    visibleSystemBottom = 860,
                    stableSystemBottom = 128,
                    legacyMinDeltaPx = 300,
                ),
            )

        assertTrue(resolved.visible)
        assertEquals(860, resolved.bottom)
    }

    @Test
    fun legacyApiIgnoresNavBarOnlyDeltaAndUsesExplicitImeWhenPresent() {
        val navOnly =
            AndroidWindowInsetsState.resolveImeInsets(
                ImeInsetsInput(
                    sdkInt = 28,
                    imeVisible = false,
                    imeBottom = 0,
                    visibleSystemBottom = 128,
                    stableSystemBottom = 128,
                    legacyMinDeltaPx = 300,
                ),
            )
        assertFalse(navOnly.visible)
        assertEquals(0, navOnly.bottom)

        val explicitIme =
            AndroidWindowInsetsState.resolveImeInsets(
                ImeInsetsInput(
                    sdkInt = 28,
                    imeVisible = true,
                    imeBottom = 820,
                    visibleSystemBottom = 820,
                    stableSystemBottom = 128,
                    legacyMinDeltaPx = 300,
                ),
            )
        assertTrue(explicitIme.visible)
        assertEquals(820, explicitIme.bottom)
    }

    @Test
    fun api30PlusReliesDirectlyOnImeVisibility() {
        val closed =
            AndroidWindowInsetsState.resolveImeInsets(
                ImeInsetsInput(
                    sdkInt = 35,
                    imeVisible = false,
                    imeBottom = 800,
                    visibleSystemBottom = 800,
                    stableSystemBottom = 128,
                    legacyMinDeltaPx = 300,
                ),
            )
        assertFalse(closed.visible)
        assertEquals(0, closed.bottom)

        val open =
            AndroidWindowInsetsState.resolveImeInsets(
                ImeInsetsInput(
                    sdkInt = 35,
                    imeVisible = true,
                    imeBottom = 800,
                    visibleSystemBottom = 128,
                    stableSystemBottom = 128,
                    legacyMinDeltaPx = 300,
                ),
            )
        assertTrue(open.visible)
        assertEquals(800, open.bottom)
    }
}
