import Combine
import SwiftUI
import UIKit
import WebKit
import Capacitor

private struct NativeSafeAreaInsets: Equatable {
    let top: Int
    let bottom: Int
    let left: Int
    let right: Int
}

public final class CfstSurfaceThemeStore: ObservableObject {
    public static let shared = CfstSurfaceThemeStore()

    private static let darkKey = "cfst.ios.surface.dark"
    private static let followSystemKey = "cfst.ios.surface.followSystem"

    @Published public private(set) var colorScheme: ColorScheme?
    public private(set) var isDark: Bool
    public private(set) var followSystem: Bool

    private init() {
        let defaults = UserDefaults.standard
        let hasFollowSystem = defaults.object(forKey: Self.followSystemKey) != nil
        let savedFollowSystem = hasFollowSystem ? defaults.bool(forKey: Self.followSystemKey) : true
        let savedDark = defaults.bool(forKey: Self.darkKey)
        self.followSystem = savedFollowSystem
        self.isDark = savedDark
        self.colorScheme = savedFollowSystem ? nil : (savedDark ? .dark : .light)
    }

    public func update(dark: Bool, followSystem: Bool?) {
        let resolvedFollowSystem = followSystem ?? false
        self.isDark = dark
        self.followSystem = resolvedFollowSystem
        self.colorScheme = resolvedFollowSystem ? nil : (dark ? .dark : .light)
        let defaults = UserDefaults.standard
        defaults.set(dark, forKey: Self.darkKey)
        defaults.set(resolvedFollowSystem, forKey: Self.followSystemKey)
    }

    public func effectiveDark(traitStyle: UIUserInterfaceStyle) -> Bool {
        if followSystem {
            return traitStyle == .dark
        }
        return isDark
    }

    public func surfaceColor(dark: Bool) -> UIColor {
        dark
            ? UIColor(red: 15.0 / 255.0, green: 23.0 / 255.0, blue: 42.0 / 255.0, alpha: 1.0)
            : UIColor(red: 248.0 / 255.0, green: 250.0 / 255.0, blue: 252.0 / 255.0, alpha: 1.0)
    }
}

// gomobile's Go runtime changes the process working directory to the app bundle
// during startup. For an empty request path (the initial capacitor://localhost
// load), Capacitor's stock router resolves URL(fileURLWithPath: "") against that
// directory and treats the .app extension as a file extension, returning the
// public directory instead of public/index.html. Normalize empty paths to "/".
private struct CfstRouter: Router {
    var basePath: String = ""

    func route(for path: String) -> String {
        let pathUrl = URL(fileURLWithPath: path.isEmpty ? "/" : path)
        if pathUrl.pathExtension.isEmpty {
            return basePath + "/index.html"
        }
        return basePath + path
    }
}

public final class CfstBridgeViewController: CAPBridgeViewController {
    private var cfstPlugin: CfstPlugin?
    private var lastSystemDark: Bool?
    private var lastNativeSafeArea: NativeSafeAreaInsets?
    private var safeAreaEvalGeneration: UInt64 = 0
    private var webViewLoadingObservation: NSKeyValueObservation?
    private var keyboardObservers: [NSObjectProtocol] = []
    private var nativeKeyboardHeight = 0
    private var lastInjectedNativeKeyboardHeight: Int?
    private var keyboardEvalGeneration: UInt64 = 0
    override public var preferredStatusBarStyle: UIStatusBarStyle {
        let dark = CfstSurfaceThemeStore.shared.effectiveDark(traitStyle: traitCollection.userInterfaceStyle)
        return dark ? .lightContent : .darkContent
    }

    override public func router() -> Router {
        CfstRouter()
    }

    // LiveContainer 等容器以 dlopen 加载 App 二进制时 Bundle.main 指向宿主，Capacitor
    // 默认描述符找不到 public 会直接 exit(1)。改按本类所在 bundle 回退解析资源与配置。
    override public func instanceDescriptor() -> InstanceDescriptor {
        if Bundle.main.url(forResource: "public", withExtension: nil) != nil {
            return super.instanceDescriptor()
        }
        let bundle = Bundle(for: CfstBridgeViewController.self)
        guard let appURL = bundle.url(forResource: "public", withExtension: nil) else {
            return super.instanceDescriptor()
        }
        return InstanceDescriptor(
            at: appURL,
            configuration: bundle.url(forResource: "capacitor.config", withExtension: "json")
        )
    }

    override public func viewDidLoad() {
        super.viewDidLoad()
        configureWebViewScrollBehavior()
        applyCachedSurfaceAppearance()
        observeWebViewLoading()
        registerKeyboardObservers()
    }

    override public func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        configureWebViewScrollBehavior()
        syncNativeSafeAreaVarsIfNeeded()
        syncNativeKeyboardHeightIfNeeded()
    }

    override public func viewSafeAreaInsetsDidChange() {
        super.viewSafeAreaInsetsDidChange()
        syncNativeSafeAreaVarsIfNeeded()
    }

    override public func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        syncNativeSafeAreaVarsIfNeeded()
        syncNativeKeyboardHeightIfNeeded()
    }

    override public func capacitorDidLoad() {
        super.capacitorDidLoad()
        let plugin = CfstPlugin()
        cfstPlugin = plugin
        bridge?.registerPluginInstance(plugin)
        lastSystemDark = (traitCollection.userInterfaceStyle == .dark)
        configureWebViewScrollBehavior()
        applyCachedSurfaceAppearance()
        syncNativeSafeAreaVarsIfNeeded()
        syncNativeKeyboardHeightIfNeeded()

        if #available(iOS 17.0, *) {
            registerForTraitChanges([UITraitUserInterfaceStyle.self]) { (self: CfstBridgeViewController, _) in
                self.emitSystemThemeIfNeeded()
            }
        }
    }

    override public func traitCollectionDidChange(_ previousTraitCollection: UITraitCollection?) {
        super.traitCollectionDidChange(previousTraitCollection)
        if #unavailable(iOS 17.0) {
            if traitCollection.hasDifferentColorAppearance(comparedTo: previousTraitCollection) {
                emitSystemThemeIfNeeded()
            }
        }
    }

    private func configureWebViewScrollBehavior() {
        guard let scrollView = webView?.scrollView else { return }
        if scrollView.contentInsetAdjustmentBehavior != .never {
            scrollView.contentInsetAdjustmentBehavior = .never
        }
        scrollView.bounces = false
        scrollView.alwaysBounceVertical = false
        scrollView.alwaysBounceHorizontal = false
    }

    private func applyCachedSurfaceAppearance() {
        let store = CfstSurfaceThemeStore.shared
        let dark = store.effectiveDark(traitStyle: traitCollection.userInterfaceStyle)
        let bgColor = store.surfaceColor(dark: dark)
        overrideUserInterfaceStyle = store.followSystem ? .unspecified : (dark ? .dark : .light)
        view.backgroundColor = bgColor
        webView?.backgroundColor = bgColor
        webView?.scrollView.backgroundColor = bgColor
        setNeedsStatusBarAppearanceUpdate()
    }

    private func observeWebViewLoading() {
        guard webViewLoadingObservation == nil, let webView else { return }
        webViewLoadingObservation = webView.observe(\.isLoading, options: [.new]) { [weak self] webView, _ in
            guard !webView.isLoading else { return }
            DispatchQueue.main.async {
                guard let self else { return }
                // 新文档提交完成后清空缓存并重新注入，避免初始空文档上的写入结果吞掉真实页面的变量注入。
                self.lastNativeSafeArea = nil
                self.safeAreaEvalGeneration &+= 1
                self.lastInjectedNativeKeyboardHeight = nil
                self.keyboardEvalGeneration &+= 1
                self.syncNativeSafeAreaVarsIfNeeded()
                self.syncNativeKeyboardHeightIfNeeded()
            }
        }
    }

    private func syncNativeSafeAreaVarsIfNeeded() {
        guard let webView else { return }
        guard !webView.isLoading, let currentURL = webView.url, currentURL.scheme != "about" else { return }
        let insets = view.safeAreaInsets
        let next = NativeSafeAreaInsets(
            top: max(0, Int(insets.top.rounded())),
            bottom: max(0, Int(insets.bottom.rounded())),
            left: max(0, Int(insets.left.rounded())),
            right: max(0, Int(insets.right.rounded()))
        )
        guard lastNativeSafeArea != next else { return }
        safeAreaEvalGeneration &+= 1
        let evalGeneration = safeAreaEvalGeneration
        let script = """
        (function(){var r=document.documentElement;if(!r)return false;var s=r.style;\
        s.setProperty('--cfst-native-safe-top','\(next.top)px');\
        s.setProperty('--cfst-native-safe-bottom','\(next.bottom)px');\
        s.setProperty('--cfst-native-safe-left','\(next.left)px');\
        s.setProperty('--cfst-native-safe-right','\(next.right)px');return true;})()
        """
        webView.evaluateJavaScript(script) { [weak self] result, error in
            guard let self, self.safeAreaEvalGeneration == evalGeneration, error == nil, (result as? Bool) == true else { return }
            self.lastNativeSafeArea = next
        }
    }

    private func registerKeyboardObservers() {
        guard keyboardObservers.isEmpty else { return }
        let center = NotificationCenter.default
        let names: [Notification.Name] = [
            UIResponder.keyboardWillChangeFrameNotification,
            UIResponder.keyboardWillHideNotification,
        ]
        for name in names {
            let token = center.addObserver(forName: name, object: nil, queue: .main) { [weak self] notification in
                self?.handleKeyboardNotification(notification)
            }
            keyboardObservers.append(token)
        }
    }

    private func handleKeyboardNotification(_ notification: Notification) {
        if notification.name == UIResponder.keyboardWillHideNotification {
            updateNativeKeyboardHeight(0)
            return
        }
        guard let endFrame = (notification.userInfo?[UIResponder.keyboardFrameEndUserInfoKey] as? NSValue)?.cgRectValue else {
            return
        }
        let frameInView = view.convert(endFrame, from: nil)
        guard frameInView.maxY >= view.bounds.maxY - 1 else {
            updateNativeKeyboardHeight(0)
            return
        }
        let overlap = max(0, view.bounds.maxY - frameInView.minY)
        updateNativeKeyboardHeight(Int(overlap.rounded()))
    }

    private func updateNativeKeyboardHeight(_ height: Int) {
        let next = max(0, height)
        guard nativeKeyboardHeight != next else { return }
        nativeKeyboardHeight = next
        syncNativeKeyboardHeightIfNeeded()
    }

    private func syncNativeKeyboardHeightIfNeeded() {
        guard let webView else { return }
        guard !webView.isLoading, let currentURL = webView.url, currentURL.scheme != "about" else { return }
        let next = nativeKeyboardHeight
        guard lastInjectedNativeKeyboardHeight != next else { return }
        keyboardEvalGeneration &+= 1
        let evalGeneration = keyboardEvalGeneration
        let script = """
        (function(){var r=document.documentElement;if(!r)return false;r.style.setProperty('--cfst-native-keyboard-height','\(next)px');\
        window.dispatchEvent(new Event('cfst-native-keyboard'));return true;})()
        """
        webView.evaluateJavaScript(script) { [weak self] result, error in
            guard let self, self.keyboardEvalGeneration == evalGeneration, error == nil, (result as? Bool) == true else { return }
            self.lastInjectedNativeKeyboardHeight = next
        }
    }

    deinit {
        keyboardObservers.forEach { NotificationCenter.default.removeObserver($0) }
    }

    private func emitSystemThemeIfNeeded() {
        guard CfstSurfaceThemeStore.shared.followSystem else {
            return
        }
        let isDark = (traitCollection.userInterfaceStyle == .dark)
        if lastSystemDark != isDark {
            lastSystemDark = isDark
            cfstPlugin?.notifySystemThemeChanged(dark: isDark)
        }
        applyCachedSurfaceAppearance()
    }
}

public struct CapacitorView: UIViewControllerRepresentable {
    public func makeUIViewController(context: Context) -> CAPBridgeViewController {
        CfstBridgeViewController()
    }

    public func updateUIViewController(_ vc: CAPBridgeViewController, context: Context) {}
}
