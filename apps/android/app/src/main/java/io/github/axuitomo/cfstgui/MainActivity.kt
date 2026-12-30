package io.github.axuitomo.cfstgui

import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.content.res.Configuration
import android.graphics.Color
import android.graphics.drawable.ColorDrawable
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Looper
import android.os.SystemClock
import android.util.Log
import android.view.View
import android.view.WindowManager
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebSettings
import android.webkit.WebView
import androidx.activity.OnBackPressedCallback
import androidx.appcompat.app.AlertDialog
import androidx.appcompat.app.AppCompatDelegate
import androidx.core.content.ContextCompat
import androidx.core.graphics.Insets
import androidx.core.splashscreen.SplashScreen.Companion.installSplashScreen
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import com.getcapacitor.BridgeActivity
import com.getcapacitor.WebViewListener
import java.io.File
import java.util.Locale

@Suppress("TooManyFunctions")
class MainActivity : BridgeActivity() {
    private var rendererGone = false
    private var resumed = false
    private var canInterceptBack = false
    private var keepScreenOnRequested = false
    private var lastInjectedNativeInsets: WindowInsetsPadding? = null
    private var latestNativeInsets: WindowInsetsPadding? = null
    private var pageLoading = false
    private val windowInsetsState = AndroidWindowInsetsState()
    private var insetHost: View? = null
    private var lastNightModeMask: Int = Configuration.UI_MODE_NIGHT_UNDEFINED
    private var unsupportedWebView = false
    private var firstWebFrameReady = false
    private var splashStartUptimeMs = 0L
    private lateinit var backCallback: OnBackPressedCallback

    override fun onCreate(savedInstanceState: Bundle?) {
        AndroidLocalization.initialize(this)
        AppCompatDelegate.setDefaultNightMode(AppCompatDelegate.MODE_NIGHT_FOLLOW_SYSTEM)
        lastNightModeMask = resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK
        // 主题必须在 super.onCreate 之前确定；跟随系统模式下直接按系统 uiMode 判定，否则读缓存值。
        // 使用不被 values-night 覆盖的 .Light / .Dark 显式样式，确保系统深色而应用浅色时系统栏图标仍为深色。
        val launchTheme =
            if (AndroidSurfaceTheme.effectiveDark(this)) {
                R.style.AppTheme_NoActionBarLaunch_Dark
            } else {
                R.style.AppTheme_NoActionBarLaunch_Light
            }
        setTheme(launchTheme)
        splashStartUptimeMs = SystemClock.uptimeMillis()
        val splashScreen = installSplashScreen()
        splashScreen.setKeepOnScreenCondition {
            !firstWebFrameReady &&
                !unsupportedWebView &&
                SystemClock.uptimeMillis() - splashStartUptimeMs < SPLASH_MAX_HOLD_MS
        }
        registerPlugin(CfstPlugin::class.java)
        val webViewDebuggingEnabled = applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0
        WebView.setWebContentsDebuggingEnabled(webViewDebuggingEnabled)
        super.onCreate(savedInstanceState)
        if (unsupportedWebView) {
            showUnsupportedWebViewDialog()
            return
        }
        bridge?.addWebViewListener(
            object : WebViewListener() {
                override fun onRenderProcessGone(
                    webView: WebView,
                    detail: RenderProcessGoneDetail,
                ): Boolean {
                    // An unhandled renderer exit makes WebViewClient kill this app process, which
                    // would
                    // abort a running probe and mark its task snapshot as recovery_required.
                    Log.w(
                        TAG,
                        "WebView renderer gone (crashed=${detail.didCrash()}), scheduling WebView rebuild",
                    )
                    rendererGone = true
                    // Rebuild outside the WebView callback; the dead WebView is only replaced once
                    // visible.
                    webView.post { rebuildWebViewIfNeeded() }
                    return true
                }

                override fun onPageStarted(webView: WebView) {
                    pageLoading = true
                    // 新文档还没有建立，旧文档注入的 CSS 变量已随导航销毁，必须清空去重缓存。
                    lastInjectedNativeInsets = null
                }

                override fun onPageLoaded(webView: WebView) {
                    pageLoading = false
                    firstWebFrameReady = true
                    reinjectNativeSafeAreaFallbackVars(webView)
                    refreshSurfaceColors()
                }

                override fun onPageCommitVisible(
                    webView: WebView,
                    url: String?,
                ) {
                    pageLoading = false
                    if (isNativeSafeAreaInjectableUrl(url)) {
                        firstWebFrameReady = true
                    }
                    reinjectNativeSafeAreaFallbackVars(webView)
                    refreshSurfaceColors()
                }

                override fun onReceivedError(webView: WebView) {
                    pageLoading = false
                    firstWebFrameReady = true
                }

                override fun onReceivedHttpError(webView: WebView) {
                    pageLoading = false
                    firstWebFrameReady = true
                }
            },
        )
        if (webViewDebuggingEnabled) {
            WebViewDevToolsRelay.start()
        }
        File(cacheDir, "export").listFiles()?.forEach { it.delete() }
        configureEdgeToEdgeAndInsets()
        applyWebViewPolicies()
        backCallback =
            createAndroidBackCallback(this) {
                !canInterceptBack || bridge?.webView == null || rendererGone
            }
        backCallback.isEnabled = false
        onBackPressedDispatcher.addCallback(this, backCallback)
        // Capacitor 内置 SystemBars.load() 会向主线程投递一次 setStyle()，
        // 这里在下一帧同步表面色与图标明暗。
        insetHost?.post { refreshSurfaceColors() }
    }

    protected override fun load() {
        val info = WebView.getCurrentWebViewPackage()
        if (!AndroidWebViewSupport.isSupported(info?.packageName, info?.versionName)) {
            unsupportedWebView = true
            return
        }
        super.load()
    }

    override fun onResume() {
        super.onResume()
        resumed = true
        AndroidUpdateInstaller.setAppForeground(true)
        rebuildWebViewIfNeeded()
        applyKeepScreenOnFlag()
        refreshSurfaceColors()
        requestWindowInsetsSync()
        AndroidUpdateInstaller.resumePendingInstallIfReady(this)
    }

    override fun onPause() {
        resumed = false
        AndroidUpdateInstaller.setAppForeground(false)
        super.onPause()
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) {
            requestWindowInsetsSync()
        }
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        val nightModeMask = newConfig.uiMode and Configuration.UI_MODE_NIGHT_MASK
        if (nightModeMask != lastNightModeMask) {
            lastNightModeMask = nightModeMask
            val currentTheme =
                if (AndroidSurfaceTheme.effectiveDark(this)) {
                    R.style.AppTheme_NoActionBar_Dark
                } else {
                    R.style.AppTheme_NoActionBar_Light
                }
            theme.applyStyle(currentTheme, true)
            (bridge?.getPlugin("Cfst")?.instance as? CfstPlugin)?.notifySystemThemeChanged(
                nightModeMask == Configuration.UI_MODE_NIGHT_YES,
            )
        }
        refreshSurfaceColors()
        requestWindowInsetsSync()
    }

    private fun rebuildWebViewIfNeeded() {
        if (!rendererGone || !resumed || isFinishing) {
            return
        }
        // The WebView whose renderer exited cannot be reused, so a new activity recreates the
        // Capacitor bridge and WebView while this process, and the Go core running the probe, stay
        // alive.
        rendererGone = false
        recreate()
    }

    @Suppress("DEPRECATION")
    private fun configureEdgeToEdgeAndInsets() {
        WindowCompat.setDecorFitsSystemWindows(window, false)
        window.statusBarColor = Color.TRANSPARENT
        window.navigationBarColor = Color.TRANSPARENT
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            window.isNavigationBarContrastEnforced = false
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            window.attributes =
                window.attributes.apply {
                    layoutInDisplayCutoutMode =
                        WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
                }
        }
        val controller = WindowCompat.getInsetsController(window, window.decorView)
        controller.show(WindowInsetsCompat.Type.systemBars())

        val host =
            (bridge?.webView?.parent as? View) ?: findViewById(android.R.id.content) ?: return
        insetHost = host
        val legacyMinDeltaPx =
            AndroidWindowInsetsState.defaultLegacyImeMinDeltaPx(resources.displayMetrics.density)
        ViewCompat.setOnApplyWindowInsetsListener(host) { target, insets ->
            applyHostWindowInsets(
                target,
                insets,
                legacyMinDeltaPx,
                windowInsetsState,
                window.decorView.hasWindowFocus(),
                isInMultiWindowMode,
            )
            val nativeInsets = computeNativeSafeAreaInsets(insets, resources.displayMetrics.density)
            latestNativeInsets = nativeInsets
            if (!pageLoading) {
                lastInjectedNativeInsets =
                    syncNativeSafeAreaFallbackVars(
                        bridge?.webView,
                        nativeInsets,
                        lastInjectedNativeInsets,
                    )
            }
            WindowInsetsCompat.Builder(insets)
                .setInsets(WindowInsetsCompat.Type.ime(), Insets.NONE)
                .setVisible(WindowInsetsCompat.Type.ime(), false)
                .build()
        }
        ViewCompat.requestApplyInsets(host)
    }

    fun setCanInterceptBack(enabled: Boolean) {
        canInterceptBack = enabled
        runOnUiThread {
            if (::backCallback.isInitialized) {
                backCallback.isEnabled =
                    canInterceptBack && bridge?.webView != null && !rendererGone
            }
        }
    }

    /** 任务运行期间保持屏幕常亮；传 false 恢复系统自动锁屏。 */
    fun setKeepScreenOnEnabled(enabled: Boolean) {
        keepScreenOnRequested = enabled
        runOnUiThread { applyKeepScreenOnFlag() }
    }

    private fun applyKeepScreenOnFlag() {
        if (keepScreenOnRequested) {
            window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        } else {
            window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        }
    }

    private fun requestWindowInsetsSync() {
        val host = insetHost ?: return
        host.post { ViewCompat.requestApplyInsets(host) }
    }

    private fun reinjectNativeSafeAreaFallbackVars(webView: WebView) {
        if (pageLoading) {
            return
        }
        val insets = latestNativeInsets
        if (insets == null) {
            lastInjectedNativeInsets = null
            requestWindowInsetsSync()
            return
        }
        // 页面加载完成/提交可见时强制重投一次，不依赖与上一文档的缓存比较结果。
        lastInjectedNativeInsets = null
        lastInjectedNativeInsets = syncNativeSafeAreaFallbackVars(webView, insets, null)
    }

    /** 配置 WebView 颜色与后台让位策略：禁用系统强制深色，并在不可见时让渡 renderer 优先级。 */
    @Suppress("DEPRECATION")
    private fun applyWebViewPolicies() {
        val webView = bridge?.webView ?: return
        refreshSurfaceColors()
        val webSettings = webView.settings
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            webSettings.forceDark = WebSettings.FORCE_DARK_OFF
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            webSettings.isAlgorithmicDarkeningAllowed = false
        }
        webView.setRendererPriorityPolicy(WebView.RENDERER_PRIORITY_IMPORTANT, true)
    }

    /** 刷新窗口、decorView、insetHost 与 WebView 底色及系统栏图标明暗；启动、恢复与前端主题切换都会调用。 */
    fun refreshSurfaceColors() {
        val apply = {
            val dark = AndroidSurfaceTheme.effectiveDark(this)
            val colorRes = if (dark) R.color.app_background_dark else R.color.app_background
            val background = ContextCompat.getColor(this, colorRes)
            window.setBackgroundDrawable(ColorDrawable(background))
            window.decorView.setBackgroundColor(background)
            insetHost?.setBackgroundColor(background)
            bridge?.webView?.setBackgroundColor(background)
            val controller = WindowCompat.getInsetsController(window, window.decorView)
            controller.isAppearanceLightStatusBars = !dark
            controller.isAppearanceLightNavigationBars = !dark
        }
        if (Looper.myLooper() == Looper.getMainLooper()) {
            apply()
        } else {
            runOnUiThread { apply() }
        }
    }

    private fun showUnsupportedWebViewDialog() {
        val updatePackage =
            WebView.getCurrentWebViewPackage()?.packageName ?: "com.google.android.webview"
        AlertDialog.Builder(this)
            .setTitle(
                AndroidLocalization.text(
                    "需要更新 Android System WebView",
                    "Android System WebView update required",
                ),
            )
            .setMessage(
                AndroidLocalization.text(
                    "当前 WebView 版本过低，CFST-GUI 需要 Android System WebView " +
                        "${AndroidWebViewSupport.MIN_WEBVIEW_MAJOR} 或更高版本。请在应用商店更新后重试。",
                    "The installed Android System WebView is too old. CFST-GUI requires " +
                        "Android System WebView ${AndroidWebViewSupport.MIN_WEBVIEW_MAJOR} or newer. " +
                        "Update it from the app store and try again.",
                ),
            )
            .setCancelable(false)
            .setPositiveButton(AndroidLocalization.text("前往更新", "Update")) { _, _ ->
                openWebViewUpdate(updatePackage)
                finish()
            }
            .setNegativeButton(AndroidLocalization.text("退出", "Exit")) { _, _ -> finish() }
            .show()
    }

    private fun openWebViewUpdate(packageName: String) {
        val marketIntent = Intent(Intent.ACTION_VIEW, Uri.parse("market://details?id=$packageName"))
        if (tryStartActivity(marketIntent)) {
            return
        }
        val webIntent =
            Intent(
                Intent.ACTION_VIEW,
                Uri.parse("https://play.google.com/store/apps/details?id=$packageName"),
            )
        tryStartActivity(webIntent)
    }

    private fun tryStartActivity(intent: Intent): Boolean =
        try {
            startActivity(intent)
            true
        } catch (error: ActivityNotFoundException) {
            Log.w(TAG, "No store or browser available for WebView update", error)
            false
        }

    companion object {
        private const val TAG = "MainActivity"
        private const val SPLASH_MAX_HOLD_MS = 800L
    }
}

@Suppress("LongParameterList")
private fun applyHostWindowInsets(
    target: View,
    insets: WindowInsetsCompat,
    legacyMinDeltaPx: Int,
    windowInsetsState: AndroidWindowInsetsState,
    hasWindowFocus: Boolean,
    isInMultiWindowMode: Boolean,
) {
    val systemBarTypes =
        WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout()
    val stableSystemBars = insets.getInsetsIgnoringVisibility(systemBarTypes)
    val visibleSystemBars = insets.getInsets(systemBarTypes)
    val rawIme = insets.getInsets(WindowInsetsCompat.Type.ime())
    val resolvedIme =
        AndroidWindowInsetsState.resolveImeInsets(
            ImeInsetsInput(
                sdkInt = Build.VERSION.SDK_INT,
                imeVisible = insets.isVisible(WindowInsetsCompat.Type.ime()),
                imeBottom = rawIme.bottom,
                visibleSystemBottom = visibleSystemBars.bottom,
                stableSystemBottom = stableSystemBars.bottom,
                legacyMinDeltaPx = legacyMinDeltaPx,
            ),
        )
    // Edge-to-Edge 安全区交由 WebView 原生 env(safe-area-inset-*) 承担，
    // insetHost 仅负责 IME 软键盘底部避让，避免全屏页面出现原生黑边/白边。
    val update =
        windowInsetsState.update(
            WindowInsetsInput(
                systemBarsLeft = 0,
                systemBarsTop = 0,
                systemBarsRight = 0,
                systemBarsBottom = 0,
                imeBottom = resolvedIme.bottom,
                imeVisible = resolvedIme.visible,
                hasWindowFocus = hasWindowFocus,
                isInMultiWindowMode = isInMultiWindowMode,
            ),
        )
    if (update.changed) {
        target.setPadding(0, 0, 0, update.padding.bottom)
    }
}

private fun computeNativeSafeAreaInsets(
    insets: WindowInsetsCompat,
    rawDensity: Float,
): WindowInsetsPadding {
    val systemBarTypes =
        WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout()
    val systemBars = insets.getInsetsIgnoringVisibility(systemBarTypes)
    val density = rawDensity.coerceAtLeast(1f)
    return WindowInsetsPadding(
        left = (systemBars.left / density).toInt().coerceAtLeast(0),
        top = (systemBars.top / density).toInt().coerceAtLeast(0),
        right = (systemBars.right / density).toInt().coerceAtLeast(0),
        bottom = (systemBars.bottom / density).toInt().coerceAtLeast(0),
    )
}

private fun syncNativeSafeAreaFallbackVars(
    webView: WebView?,
    next: WindowInsetsPadding,
    previous: WindowInsetsPadding?,
): WindowInsetsPadding? {
    var result = previous
    if (webView != null && previous != next && isNativeSafeAreaInjectableUrl(webView.url)) {
        val script =
            String.format(
                Locale.ROOT,
                "(function(){var s=document.documentElement.style;" +
                    "s.setProperty('--cfst-native-safe-top','%dpx');" +
                    "s.setProperty('--cfst-native-safe-bottom','%dpx');" +
                    "s.setProperty('--cfst-native-safe-left','%dpx');" +
                    "s.setProperty('--cfst-native-safe-right','%dpx');})()",
                next.top,
                next.bottom,
                next.left,
                next.right,
            )
        webView.post { webView.evaluateJavascript(script, null) }
        result = next
    }
    return result
}

private fun isNativeSafeAreaInjectableUrl(url: String?): Boolean {
    if (url.isNullOrBlank()) {
        return false
    }
    val lower = url.lowercase(Locale.ROOT)
    return !lower.startsWith("about:") &&
        !lower.startsWith("data:") &&
        !lower.startsWith("javascript:")
}

private fun createAndroidBackCallback(
    activity: BridgeActivity,
    shouldFallbackImmediately: () -> Boolean,
): OnBackPressedCallback {
    return object : OnBackPressedCallback(false) {
        override fun handleOnBackPressed() {
            val webView = activity.bridge?.webView
            if (webView == null || shouldFallbackImmediately()) {
                dispatchAndroidSystemBack(activity, this)
                return
            }
            val script =
                "window.__cfstHandleAndroidBack ? Boolean(window.__cfstHandleAndroidBack()) : false"
            webView.evaluateJavascript(script) { result ->
                if (result?.trim() != "true" && !activity.isFinishing && !activity.isDestroyed) {
                    activity.runOnUiThread { dispatchAndroidSystemBack(activity, this) }
                }
            }
        }
    }
}

private fun dispatchAndroidSystemBack(activity: BridgeActivity, callback: OnBackPressedCallback) {
    callback.isEnabled = false
    try {
        activity.onBackPressedDispatcher.onBackPressed()
    } finally {
        if (!activity.isFinishing && !activity.isDestroyed) {
            callback.isEnabled = true
        }
    }
}
