package io.github.axuitomo.cfstgui

data class WindowInsetsPadding(
    val left: Int = 0,
    val top: Int = 0,
    val right: Int = 0,
    val bottom: Int = 0,
)

data class WindowInsetsInput(
    val systemBarsLeft: Int,
    val systemBarsTop: Int,
    val systemBarsRight: Int,
    val systemBarsBottom: Int,
    val imeBottom: Int,
    val imeVisible: Boolean,
    val hasWindowFocus: Boolean,
    val isInMultiWindowMode: Boolean,
)

data class WindowInsetsApplyResult(
    val padding: WindowInsetsPadding,
    val changed: Boolean,
)

data class ResolvedImeInsets(
    val bottom: Int,
    val visible: Boolean,
)

data class ImeInsetsInput(
    val sdkInt: Int,
    val imeVisible: Boolean,
    val imeBottom: Int,
    val visibleSystemBottom: Int,
    val stableSystemBottom: Int,
    val legacyMinDeltaPx: Int,
)

/**
 * 计算 Android insetHost 的离散终态 padding，作为安全区与软键盘物理避让的唯一状态机。
 *
 * - 使用独立 [hasBaseline] 布尔标记控制初始化，不以 `top == 0` 作为未初始化哨兵， 以兼容横屏或无顶部状态栏遮挡时合法的 `top == 0`。
 * - 在非多窗口且失去窗口焦点期间（如下拉系统通知栏）冻结四边系统栏基线， 同时仍允许 IME 归零，避免瞬态抖动引发重排或失焦收起键盘后底部残高。
 * - 通过 [lastAppliedPadding] 执行严格像素级 Diff 去重。
 */
class AndroidWindowInsetsState {
    private var hasBaseline = false
    private var baselineSystemBars = WindowInsetsPadding()
    private var lastAppliedPadding: WindowInsetsPadding? = null

    fun update(input: WindowInsetsInput): WindowInsetsApplyResult {
        val incomingSystemBars =
            WindowInsetsPadding(
                left = input.systemBarsLeft.coerceAtLeast(0),
                top = input.systemBarsTop.coerceAtLeast(0),
                right = input.systemBarsRight.coerceAtLeast(0),
                bottom = input.systemBarsBottom.coerceAtLeast(0),
            )
        val freezeSystemBars = hasBaseline && !input.hasWindowFocus && !input.isInMultiWindowMode
        if (!freezeSystemBars) {
            baselineSystemBars = incomingSystemBars
            hasBaseline = true
        }

        val effectiveImeBottom =
            if (input.imeVisible) {
                input.imeBottom.coerceAtLeast(0)
            } else {
                0
            }
        val nextPadding =
            WindowInsetsPadding(
                left = baselineSystemBars.left,
                top = baselineSystemBars.top,
                right = baselineSystemBars.right,
                bottom = maxOf(baselineSystemBars.bottom, effectiveImeBottom),
            )
        val changed = lastAppliedPadding != nextPadding
        if (changed) {
            lastAppliedPadding = nextPadding
        }
        return WindowInsetsApplyResult(
            padding = nextPadding,
            changed = changed,
        )
    }

    companion object {
        private const val LEGACY_API_THRESHOLD = 30
        private const val DEFAULT_LEGACY_IME_MIN_DELTA_DP = 100
        private const val MIN_DENSITY = 1f

        /**
         * API 30 以下平台 IME 高度兼容兜底，同时防止与底部系统栏叠加导致双重缩容。
         *
         * - API 30+ 直接信任 `WindowInsetsCompat.Type.ime()`。
         * - API 26~29 优先采纳 AndroidX 已识别的 `imeVisible && imeBottom > 0`； 若系统未独立标出
         *   `Type.ime()`，当可见系统栏底边相对稳定系统栏底边增幅达到键盘阈值时， 直接取完整底边高度 `visibleSystemBottom`（已包含底部系统栏区域），不与
         *   `stableSystemBottom` 累加。
         */
        fun resolveImeInsets(input: ImeInsetsInput): ResolvedImeInsets {
            val normalizedImeBottom = input.imeBottom.coerceAtLeast(0)
            val normalizedVisibleBottom = input.visibleSystemBottom.coerceAtLeast(0)
            val normalizedStableBottom = input.stableSystemBottom.coerceAtLeast(0)
            val legacyDelta = normalizedVisibleBottom - normalizedStableBottom
            return when {
                input.sdkInt >= LEGACY_API_THRESHOLD ->
                    ResolvedImeInsets(
                        bottom = if (input.imeVisible) normalizedImeBottom else 0,
                        visible = input.imeVisible,
                    )
                input.imeVisible && normalizedImeBottom > 0 ->
                    ResolvedImeInsets(
                        bottom = normalizedImeBottom,
                        visible = true,
                    )
                legacyDelta >= input.legacyMinDeltaPx.coerceAtLeast(1) ->
                    ResolvedImeInsets(
                        bottom = normalizedVisibleBottom,
                        visible = true,
                    )
                else -> ResolvedImeInsets(bottom = 0, visible = false)
            }
        }

        fun defaultLegacyImeMinDeltaPx(density: Float): Int =
            (DEFAULT_LEGACY_IME_MIN_DELTA_DP * density.coerceAtLeast(MIN_DENSITY)).toInt()
    }
}
