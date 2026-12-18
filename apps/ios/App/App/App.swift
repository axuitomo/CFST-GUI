import SwiftUI
import Capacitor

@main
struct CapacitorApp: App {
    @UIApplicationDelegateAdaptor(AppDelegate.self) var appDelegate
    @StateObject private var surfaceTheme = CfstSurfaceThemeStore.shared

    var body: some Scene {
        WindowGroup {
            CapacitorView()
                .ignoresSafeArea()
                .preferredColorScheme(surfaceTheme.colorScheme)
                .onOpenURL { url in
                    SceneDelegateProxy.shared.handle(openURL: url)
                }
                .onContinueUserActivity(NSUserActivityTypeBrowsingWeb) { activity in
                    SceneDelegateProxy.shared.handle(userActivity: activity)
                }
        }
    }
}
