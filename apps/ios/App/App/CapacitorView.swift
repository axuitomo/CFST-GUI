import SwiftUI
import UIKit
import Capacitor

public final class CfstBridgeViewController: CAPBridgeViewController {
    private var cfstPlugin: CfstPlugin?
    private var lastSystemDark: Bool?

    override public func capacitorDidLoad() {
        super.capacitorDidLoad()
        let plugin = CfstPlugin()
        cfstPlugin = plugin
        bridge?.registerPluginInstance(plugin)
        lastSystemDark = (traitCollection.userInterfaceStyle == .dark)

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

    private func emitSystemThemeIfNeeded() {
        guard overrideUserInterfaceStyle == .unspecified else {
            return
        }
        let isDark = (traitCollection.userInterfaceStyle == .dark)
        guard lastSystemDark != isDark else {
            return
        }
        lastSystemDark = isDark
        cfstPlugin?.notifySystemThemeChanged(dark: isDark)
    }
}

public struct CapacitorView: UIViewControllerRepresentable {
    public func makeUIViewController(context: Context) -> CAPBridgeViewController {
        CfstBridgeViewController()
    }

    public func updateUIViewController(_ vc: CAPBridgeViewController, context: Context) {}
}
