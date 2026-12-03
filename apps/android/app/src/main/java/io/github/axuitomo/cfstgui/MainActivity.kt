package io.github.axuitomo.cfstgui

import android.content.pm.ApplicationInfo
import android.content.res.Configuration
import android.graphics.Color
import android.graphics.drawable.ColorDrawable
import android.os.Build
import android.os.Bundle
import android.util.Log
import android.view.View
import android.view.WindowManager
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebSettings
import android.webkit.WebView
import androidx.activity.OnBackPressedCallback
import androidx.appcompat.app.AppCompatDelegate
import androidx.core.content.ContextCompat
import androidx.core.graphics.Insets
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import com.getcapacitor.BridgeActivity
import com.getcapacitor.WebViewListener
import java.io.File

class MainActivity : BridgeActivity() {
    private var rendererGone = false
    private var resumed = false
    private val windowInsetsState = AndroidWindowInsetsState()
    private var insetHost: View? = null
    private lateinit var backCallback: OnBackPressedCallback

    override fun onCreate(savedInstanceState: Bundle?) {
        AppCompatDelegate.setDefaultNightMode(AppCompatDelegate.MODE_NIGHT_NO)
        // 主题必须在 super.onCreate 之前确定；真实主题来自前端配置，原生只读缓存值。
        val launchTheme = if (AndroidSurfaceTheme.dark(this)) {
            R.style.AppTheme_NoActionBarLaunch_Dark
        } else {
            R.style.AppTheme_NoActionBarLaunch
        }
        setTheme(launchTheme)
        registerPlugin(CfstPlugin::class.java)
        val webViewDebuggingEnabled = applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0
        WebView.setWebContentsDebuggingEnabled(webViewDebuggingEnabled)
        super.onCreate(savedInstanceState)
        bridge?.addWebViewListener(
            object : WebViewListener() {
                override fun onRenderProcessGone(webView: WebView, detail: RenderProcessGoneDetail): Boolean {
                    // An unhandled renderer exit makes WebViewClient kill this app process, which would
                    // abort a running probe and mark its task snapshot as recovery_required.
                    Log.w(TAG, "WebView renderer gone (crashed=${detail.didCrash()}), scheduling WebView rebuild")
                    rendererGone = true
                    // Rebuild outside the WebView callback; the dead WebView is only replaced once visible.
                    webView.post { rebuildWebViewIfNeeded() }
                    return true
                }
            },
        )
        if (webViewDebuggingEnabled) {
            WebViewDevToolsRelay.start()
        }
        File(cacheDir, "export").listFiles()?.forEach { it.delete() }
        configureEdgeToEdgeAndInsets()
        applyWebViewPolicies()
        backCallback = createAndroidBackCallback(this) { bridge?.webView == null || rendererGone }
        onBackPressedDispatcher.addCallback(this, backCallback)
        // Capacitor 内置 SystemBars.load() 会向主线程投递一次 setStyle()，
        // 这里在下一帧同步表面色与图标明暗。
        insetHost?.post { refreshSurfaceColors() }
    }

    override fun onResume() {
        super.onResume()
        resumed = true
        rebuildWebViewIfNeeded()
        refreshSurfaceColors()
        requestWindowInsetsSync()
    }

    override fun onPause() {
        resumed = false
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
        refreshSurfaceColors()
        requestWindowInsetsSync()
    }

    private fun rebuildWebViewIfNeeded() {
        if (!rendererGone || !resumed || isFinishing) {
            return
        }
        // The WebView whose renderer exited cannot be reused, so a new activity recreates the
        // Capacitor bridge and WebView while this process, and the Go core running the probe, stay alive.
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
            window.attributes = window.attributes.apply {
                layoutInDisplayCutoutMode = WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
            }
        }
        val controller = WindowCompat.getInsetsController(window, window.decorView)
        controller.show(WindowInsetsCompat.Type.systemBars())

        val host = (bridge?.webView?.parent as? View) ?: findViewById(android.R.id.content) ?: return
        insetHost = host
        val legacyMinDeltaPx = AndroidWindowInsetsState.defaultLegacyImeMinDeltaPx(resources.displayMetrics.density)
        ViewCompat.setOnApplyWindowInsetsListener(host) { target, insets ->
            applyHostWindowInsets(target, insets, legacyMinDeltaPx)
        }
        ViewCompat.requestApplyInsets(host)
    }

    private fun applyHostWindowInsets(
        target: View,
        insets: WindowInsetsCompat,
        legacyMinDeltaPx: Int,
    ): WindowInsetsCompat {
        val systemBarTypes = WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout()
        val stableSystemBars = insets.getInsetsIgnoringVisibility(systemBarTypes)
        val visibleSystemBars = insets.getInsets(systemBarTypes)
        val rawIme = insets.getInsets(WindowInsetsCompat.Type.ime())
        val resolvedIme = AndroidWindowInsetsState.resolveImeInsets(
            ImeInsetsInput(
                sdkInt = Build.VERSION.SDK_INT,
                imeVisible = insets.isVisible(WindowInsetsCompat.Type.ime()),
                imeBottom = rawIme.bottom,
                visibleSystemBottom = visibleSystemBars.bottom,
                stableSystemBottom = stableSystemBars.bottom,
                legacyMinDeltaPx = legacyMinDeltaPx,
            ),
        )
        val update = windowInsetsState.update(
            WindowInsetsInput(
                systemBarsLeft = stableSystemBars.left,
                systemBarsTop = stableSystemBars.top,
                systemBarsRight = stableSystemBars.right,
                systemBarsBottom = stableSystemBars.bottom,
                imeBottom = resolvedIme.bottom,
                imeVisible = resolvedIme.visible,
                hasWindowFocus = window.decorView.hasWindowFocus(),
                isInMultiWindowMode = isInMultiWindowMode,
            ),
        )
        if (update.changed) {
            target.setPadding(update.padding.left, update.padding.top, update.padding.right, update.padding.bottom)
        }
        // 父容器已完成物理避让，向 WebView 下发归零后的 insets（保留分发链路，
        // 避免返回 CONSUMED 破坏 Chromium 状态），防止 WebView 再次缩容或双重留白。
        return WindowInsetsCompat.Builder(insets)
            .setInsets(systemBarTypes, Insets.NONE)
            .setInsets(WindowInsetsCompat.Type.ime(), Insets.NONE)
            .setVisible(WindowInsetsCompat.Type.ime(), false)
            .build()
    }

    private fun requestWindowInsetsSync() {
        val host = insetHost ?: return
        host.post { ViewCompat.requestApplyInsets(host) }
    }

    /**
     * 配置 WebView 颜色与后台让位策略：禁用系统强制深色，并在不可见时让渡 renderer 优先级。
     */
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
        runOnUiThread {
            val dark = AndroidSurfaceTheme.dark(this)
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
    }

    companion object {
        private const val TAG = "MainActivity"
    }
}

private fun createAndroidBackCallback(
    activity: BridgeActivity,
    shouldFallbackImmediately: () -> Boolean,
): OnBackPressedCallback {
    return object : OnBackPressedCallback(true) {
        override fun handleOnBackPressed() {
            val webView = activity.bridge?.webView
            if (webView == null || shouldFallbackImmediately()) {
                dispatchAndroidSystemBack(activity, this)
                return
            }
            val script = "window.__cfstHandleAndroidBack ? Boolean(window.__cfstHandleAndroidBack()) : false"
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
