import Foundation
import UIKit
import UniformTypeIdentifiers
import CryptoKit
import Capacitor
import Mobileapi

private final class CfstEventSink: NSObject, MobileapiEventSinkProtocol {
    private let handler: (String) -> Void

    init(_ handler: @escaping (String) -> Void) {
        self.handler = handler
    }

    func onProbeEvent(_ eventJSON: String?) {
        handler(eventJSON ?? "{}")
    }
}

private final class CfstUpdateRedirectDelegate: NSObject, URLSessionTaskDelegate {
    private static let allowedHosts: Set<String> = [
        "api.github.com",
        "github.com",
        "objects.githubusercontent.com",
        "release-assets.githubusercontent.com",
        "github-releases.githubusercontent.com",
    ]

    static func isAllowedURL(_ url: URL) -> Bool {
        guard url.scheme?.lowercased() == "https",
              let host = url.host?.lowercased() else {
            return false
        }
        return allowedHosts.contains(host)
    }

    func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest,
        completionHandler: @escaping (URLRequest?) -> Void
    ) {
        if let target = request.url, Self.isAllowedURL(target) {
            completionHandler(request)
            return
        }
        completionHandler(nil)
    }
}

@objc(CfstPlugin)
public final class CfstPlugin: CAPPlugin, CAPBridgedPlugin, UIDocumentPickerDelegate {
    public let identifier = "CfstPlugin"
    public let jsName = "Cfst"
    public let pluginMethods: [CAPPluginMethod] = [
        CAPPluginMethod(name: "Init", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "Invoke", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "GetAppInfo", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "CheckForUpdates", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "DownloadAndInstallUpdate", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "GetSystemTheme", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "SetSurfaceTheme", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "SetIdleTimerDisabled", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "SetLanguage", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "SelectPath", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "OpenPath", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "OpenLogDirectory", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "OpenReleasePage", returnType: CAPPluginReturnPromise),
    ]

    private static let releasePageURL = "https://github.com/axuitomo/CFST-GUI/releases/latest"
    private static let latestReleaseAPI = "https://api.github.com/repos/axuitomo/CFST-GUI/releases/latest"
    private static let maxUpdateMetadataBytes = 2 * 1024 * 1024
    private static let updateManifestName = "cfst-gui-update-manifest.json"
    private static let iosAssetName = "cfst-gui-ios-arm64.ipa"
    private static let exportBookmarkKey = "cfst.ios.export.bookmark"
    private static let exportFolderNameKey = "cfst.ios.export.folderName"
    private static let maxConfigArchiveBytes = 32 * 1024 * 1024
    private static let maxConfigJSONBytes = 32 * 1024 * 1024
    private static let languageLock = NSLock()
    private static var prefersEnglishStorage: Bool = {
        let preferred = Locale.preferredLanguages.first ?? Locale.current.identifier
        return !preferred.lowercased().hasPrefix("zh")
    }()

    private static var prefersEnglish: Bool {
        languageLock.lock()
        defer { languageLock.unlock() }
        return prefersEnglishStorage
    }

    private static func setPrefersEnglish(_ english: Bool) {
        languageLock.lock()
        prefersEnglishStorage = english
        languageLock.unlock()
    }

    private static func localizedText(_ zh: String, _ en: String) -> String {
        prefersEnglish ? en : zh
    }

    private let executor = DispatchQueue(label: "io.github.axuitomo.cfstgui.executor")
    private let controlExecutor = DispatchQueue(label: "io.github.axuitomo.cfstgui.control")
    private let coloExecutor = DispatchQueue(label: "io.github.axuitomo.cfstgui.colo")
    private let sourceExecutor = DispatchQueue(label: "io.github.axuitomo.cfstgui.source", attributes: .concurrent)
    private let stateLock = NSLock()
    private let initLock = NSLock()

    private var service: MobileapiService?
    private var eventSink: CfstEventSink?
    private var initialized = false
    private var updateInFlight = false
    private var pendingSelectCall: CAPPluginCall?
    private var pendingSelectMode: String = "source_file"
    private var pendingExportBookmarks: [String: Data] = [:]

    override public func load() {
        executor.async { [weak self] in
            guard let self else { return }
            self.cleanupStaleExportTempFiles()
            do {
                _ = try self.ensureServiceInitialized()
            } catch {
                CAPLog.print("CfstPlugin: failed to initialize mobileapi runtime: \(error)")
            }
        }
    }

    @objc func Init(_ call: CAPPluginCall) {
        executor.async { [weak self] in
            guard let self else { return }
            do {
                let raw = try self.ensureServiceInitialized(forceInit: false)
                call.resolve(self.decodeJSONObject(raw))
            } catch {
                call.reject(error.localizedDescription, nil, error)
            }
        }
    }

    @objc func Invoke(_ call: CAPPluginCall) {
        let command = (call.getString("command") ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let rawPayload = call.getString("payload_json") ?? "{}"
        let payload = Self.normalizeJSON(rawPayload.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? "{}" : rawPayload)

        if command == "probe.pause" || command == "probe.cancel" {
            controlExecutor.async { [weak self] in
                self?.executeInvoke(call, command: command, payload: payload)
            }
            return
        }

        if command == "colo.update" || command == "colo.process" {
            executor.async { [weak self] in
                self?.coloExecutor.async {
                    self?.executeInvoke(call, command: command, payload: payload)
                }
            }
            return
        }

        if command == "source.preview" || command == "source.fetch" {
            executor.async { [weak self] in
                self?.sourceExecutor.async {
                    self?.executeInvoke(call, command: command, payload: payload)
                }
            }
            return
        }

        executor.async { [weak self] in
            self?.executeInvoke(call, command: command, payload: payload)
        }
    }

    private func executeInvoke(_ call: CAPPluginCall, command: String, payload: String) {
        do {
            _ = try ensureServiceInitialized()
            guard let svc = currentService() else {
                call.reject("iOS mobileapi service is unavailable.")
                return
            }

            switch command {
            case "config.export", "archive.export", "results.export_csv", "debug.export", "diagnostics.export":
                let response = handleExportCommand(svc: svc, command: command, payload: payload)
                call.resolve(decodeJSONObject(response))
            default:
                let response = svc.invoke(command, payloadJSON: payload)
                call.resolve(decodeJSONObject(response))
            }
        } catch {
            bridgeTrace(event: "invoke.reject", fields: ["action": "Invoke(\(command))", "error_type": String(describing: type(of: error))])
            call.reject(error.localizedDescription, nil, error)
        }
    }

    @objc func GetAppInfo(_ call: CAPPluginCall) {
        let data: [String: Any] = [
            "current_version": appVersion(),
            "install_mode": "ios_ipa",
            "platform": "ios",
            "release_url": Self.releasePageURL,
            "battery_optimization_supported": false,
        ]
        call.resolve(Self.commandResponse(code: "APP_INFO_READY", data: data, message: Self.localizedText("应用信息已读取。", "App info loaded."), ok: true))
    }

    @objc func CheckForUpdates(_ call: CAPPluginCall) {
        sourceExecutor.async { [weak self] in
            guard let self else { return }
            do {
                let release = try self.fetchLatestRelease()
                let payload = try self.checkForUpdatesPayload(release: release)
                call.resolve(Self.commandResponse(code: "UPDATE_CHECK_OK", data: payload, message: Self.localizedText("更新检查完成。", "Update check complete."), ok: true))
            } catch {
                call.reject(error.localizedDescription, nil, error)
            }
        }
    }

    @objc func DownloadAndInstallUpdate(_ call: CAPPluginCall) {
        stateLock.lock()
        if updateInFlight {
            stateLock.unlock()
            call.resolve(
                Self.commandResponse(
                    code: "UPDATE_IN_PROGRESS",
                    data: ["install_started": false, "next_action": "none"],
                    message: Self.localizedText("更新下载正在进行中。", "An update download is already in progress."),
                    ok: false
                )
            )
            return
        }
        updateInFlight = true
        stateLock.unlock()

        sourceExecutor.async { [weak self] in
            guard let self else { return }
            defer {
                self.stateLock.lock()
                self.updateInFlight = false
                self.stateLock.unlock()
            }
            do {
                let release = try self.fetchLatestRelease()
                var info = try self.checkForUpdatesPayload(release: release)
                let updateAvailable = (info["update_available"] as? Bool) == true
                if !updateAvailable {
                    info["downloaded_path"] = ""
                    info["install_started"] = false
                    info["next_action"] = "none"
                    call.resolve(Self.commandResponse(code: "UPDATE_ALREADY_LATEST", data: info, message: Self.localizedText("当前已是最新版本。", "You're on the latest version."), ok: true))
                    return
                }
                guard let assets = release["assets"] as? [[String: Any]] else {
                    throw NSError(domain: "CfstPlugin", code: 1, userInfo: [NSLocalizedDescriptionKey: Self.localizedText("GitHub Release 缺少 assets。", "GitHub Release is missing assets.")])
                }
                guard let ipaAsset = assets.first(where: { ($0["name"] as? String) == Self.iosAssetName }),
                      let downloadURLString = (ipaAsset["browser_download_url"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines),
                      !downloadURLString.isEmpty,
                      let downloadURL = URL(string: downloadURLString) else {
                    throw NSError(domain: "CfstPlugin", code: 2, userInfo: [NSLocalizedDescriptionKey: Self.localizedText("GitHub Release 缺少 iOS IPA 资产。", "GitHub Release is missing an iOS IPA asset.")])
                }

                let expectedSHA = Self.extractSHA256(from: ipaAsset)
                guard Self.isValidSHA256(expectedSHA) else {
                    throw NSError(domain: "CfstPlugin", code: 4, userInfo: [NSLocalizedDescriptionKey: Self.localizedText("GitHub Release 缺少有效的 iOS IPA SHA-256 校验值。", "GitHub Release is missing a valid SHA-256 checksum for the iOS IPA.")])
                }
                guard CfstUpdateRedirectDelegate.isAllowedURL(downloadURL) else {
                    throw NSError(domain: "CfstPlugin", code: 5, userInfo: [NSLocalizedDescriptionKey: Self.localizedText("已拒绝非受信任的 iOS 更新下载地址。", "Rejected untrusted iOS update download URL.")])
                }
                let destinationDir = self.documentsRootDirectory().appendingPathComponent("Updates", isDirectory: true)
                try FileManager.default.createDirectory(at: destinationDir, withIntermediateDirectories: true)
                let destinationFile = destinationDir.appendingPathComponent(Self.iosAssetName)

                try self.downloadFile(from: downloadURL, to: destinationFile) { bytesRead, totalBytes, percent in
                    self.emitSyntheticEvent(
                        name: "update.progress",
                        payload: [
                            "bytes_read": bytesRead,
                            "total_bytes": totalBytes,
                            "percent": percent,
                        ]
                    )
                }

                let actualSHA = try Self.sha256Hex(of: destinationFile)
                if actualSHA.caseInsensitiveCompare(expectedSHA) != .orderedSame {
                    try? FileManager.default.removeItem(at: destinationFile)
                    throw NSError(domain: "CfstPlugin", code: 3, userInfo: [NSLocalizedDescriptionKey: Self.localizedText("下载的 iOS IPA 校验和不一致。", "Downloaded iOS IPA checksum does not match.")])
                }

                info["asset_name"] = Self.iosAssetName
                info["download_url"] = downloadURLString
                info["sha256"] = expectedSHA
                info["downloaded_path"] = destinationFile.path
                let trollStoreOpened = self.openTrollStoreInstall(destinationFile)
                info["install_started"] = trollStoreOpened
                info["next_action"] = trollStoreOpened ? "trollstore" : "manual"
                call.resolve(
                    Self.commandResponse(
                        code: trollStoreOpened ? "UPDATE_INSTALL_STARTED" : "UPDATE_DOWNLOADED_MANUAL_INSTALL",
                        data: info,
                        message: trollStoreOpened
                            ? Self.localizedText("已下载更新包并交由 TrollStore 安装。", "Update package downloaded and handed to TrollStore.")
                            : Self.localizedText("已下载更新包到“文件”应用（CFST-GUI/Updates），ad-hoc 签名 IPA 请通过侧载工具安装。", "Update package saved to Files (CFST-GUI/Updates). Install the ad-hoc signed IPA with a sideloading tool."),
                        ok: true
                    )
                )
            } catch {
                call.reject(error.localizedDescription, nil, error)
            }
        }
    }

    @objc func GetSystemTheme(_ call: CAPPluginCall) {
        DispatchQueue.main.async { [weak self] in
            let style = self?.bridge?.viewController?.traitCollection.userInterfaceStyle ?? UITraitCollection.current.userInterfaceStyle
            let dark = (style == .dark)
            call.resolve(Self.commandResponse(code: "IOS_SYSTEM_THEME", data: ["dark": dark], message: Self.localizedText("系统主题状态已读取。", "System theme loaded."), ok: true))
        }
    }

    @objc func SetSurfaceTheme(_ call: CAPPluginCall) {
        let dark = call.getBool("dark", false)
        let followSystem = call.getBool("followSystem")
        DispatchQueue.main.async { [weak self] in
            let store = CfstSurfaceThemeStore.shared
            store.update(dark: dark, followSystem: followSystem)
            guard let self, let vc = self.bridge?.viewController else {
                call.resolve(Self.commandResponse(code: "IOS_SURFACE_THEME_UPDATED", data: [:], message: Self.localizedText("原生窗口底色已同步当前主题。", "Native surface color synced with current theme."), ok: true))
                return
            }
            if followSystem == true {
                vc.overrideUserInterfaceStyle = .unspecified
            } else {
                vc.overrideUserInterfaceStyle = dark ? .dark : .light
            }
            let resolvedDark = store.effectiveDark(traitStyle: vc.traitCollection.userInterfaceStyle)
            let bgColor = store.surfaceColor(dark: resolvedDark)
            vc.view.backgroundColor = bgColor
            self.webView?.backgroundColor = bgColor
            self.webView?.scrollView.backgroundColor = bgColor
            vc.setNeedsStatusBarAppearanceUpdate()
            call.resolve(Self.commandResponse(code: "IOS_SURFACE_THEME_UPDATED", data: [:], message: Self.localizedText("原生窗口底色已同步当前主题。", "Native surface color synced with current theme."), ok: true))
        }
    }

    public func notifySystemThemeChanged(dark: Bool) {
        notifyListeners("system:theme_changed", data: ["dark": dark])
    }

    @objc func SetLanguage(_ call: CAPPluginCall) {
        let locale = (call.getString("locale") ?? call.getString("language") ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        if !locale.isEmpty {
            Self.setPrefersEnglish(!locale.lowercased().hasPrefix("zh"))
        }
        let data: [String: Any] = [
            "locale": Self.prefersEnglish ? "en-US" : "zh-CN",
            "english": Self.prefersEnglish,
        ]
        call.resolve(Self.commandResponse(code: "IOS_LANGUAGE_UPDATED", data: data, message: Self.localizedText("原生界面语言已同步。", "Native language synced."), ok: true))
    }

    @objc func SetIdleTimerDisabled(_ call: CAPPluginCall) {
        let enabled = call.getBool("enabled", false)
        DispatchQueue.main.async {
            UIApplication.shared.isIdleTimerDisabled = enabled
            call.resolve(Self.commandResponse(
                code: "IOS_IDLE_TIMER_UPDATED",
                data: ["enabled": enabled],
                message: Self.localizedText("屏幕常亮状态已更新。", "Idle timer updated."),
                ok: true
            ))
        }
    }

    @objc func SelectPath(_ call: CAPPluginCall) {
        let mode = Self.normalizeSelectMode(call.getString("mode"))
        if mode == "storage_dir" {
            let runtimePath = defaultRuntimeDirectory().path
            let data: [String: Any] = [
                "canceled": false,
                "mode": mode,
                "path": runtimePath,
                "directory": runtimePath,
            ]
            call.resolve(Self.commandResponse(code: "PATH_SELECTION_DEPRECATED", data: data, message: Self.localizedText("当前版本不再支持自定义储存目录，iOS 固定使用应用私有目录。", "Custom storage directories are no longer supported; iOS uses the app's private directory."), ok: true))
            return
        }

        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.stateLock.lock()
            if self.pendingSelectCall != nil {
                self.stateLock.unlock()
                call.reject(Self.localizedText("已有系统文件选择正在进行。", "A system file picker is already in progress."))
                return
            }
            self.pendingSelectCall = call
            self.pendingSelectMode = mode
            self.stateLock.unlock()

            guard let presenter = self.bridge?.viewController else {
                self.clearPendingSelectCall()
                call.reject(Self.localizedText("视图控制器未就绪，无法打开文件选择器。", "View controller is not ready; cannot open the file picker."))
                return
            }

            let contentTypes: [UTType]
            let picker: UIDocumentPickerViewController
            switch mode {
            case "export_target", "export_dir", "export_directory":
                picker = UIDocumentPickerViewController(forOpeningContentTypes: [.folder])
            case "config_archive_import":
                contentTypes = [.zip, .data, .json, .plainText]
                picker = UIDocumentPickerViewController(forOpeningContentTypes: contentTypes, asCopy: true)
            case "config_import", "import_config":
                contentTypes = [.json, .plainText]
                picker = UIDocumentPickerViewController(forOpeningContentTypes: contentTypes, asCopy: true)
            case "export_file", "save_file", "config_export", "config_archive_export":
                // On iOS, pick a destination folder and write the exported file there (or Documents fallback).
                picker = UIDocumentPickerViewController(forOpeningContentTypes: [.folder])
            default:
                contentTypes = [.plainText, .commaSeparatedText, .data, .item]
                picker = UIDocumentPickerViewController(forOpeningContentTypes: contentTypes, asCopy: true)
            }
            picker.delegate = self
            picker.allowsMultipleSelection = false
            self.setCenteredPopover(picker)
            presenter.present(picker, animated: true)
        }
    }

    public func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) {
        stateLock.lock()
        let call = pendingSelectCall
        let mode = pendingSelectMode
        pendingSelectCall = nil
        stateLock.unlock()
        guard let call else { return }
        call.resolve(
            Self.commandResponse(
                code: "PATH_SELECTION_CANCELED",
                data: ["mode": mode, "canceled": true],
                message: Self.localizedText("已取消系统文件选择。", "System file selection canceled."),
                ok: true
            )
        )
    }

    public func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
        stateLock.lock()
        let call = pendingSelectCall
        let mode = pendingSelectMode
        pendingSelectCall = nil
        stateLock.unlock()
        guard let call else { return }
        guard let url = urls.first else {
            call.resolve(
                Self.commandResponse(
                    code: "PATH_SELECTION_CANCELED",
                    data: ["mode": mode, "canceled": true],
                    message: Self.localizedText("未选择任何文件。", "No file selected."),
                    ok: true
                )
            )
            return
        }

        executor.async { [weak self] in
            guard let self else { return }
            do {
                let result = try self.handlePickedURL(url, mode: mode)
                call.resolve(result)
            } catch {
                call.reject(error.localizedDescription, nil, error)
            }
        }
    }

    @objc func OpenPath(_ call: CAPPluginCall) {
        let targetPath = (call.getString("targetPath") ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            if targetPath.isEmpty {
                call.resolve(Self.commandResponse(code: "OPEN_PATH_OK", data: ["target_path": targetPath], message: Self.localizedText("已定位目标。", "Target located."), ok: true))
                return
            }
            if let remoteURL = URL(string: targetPath),
               let scheme = remoteURL.scheme?.lowercased(),
               scheme == "http" || scheme == "https" {
                UIApplication.shared.open(remoteURL, options: [:]) { opened in
                    call.resolve(
                        Self.commandResponse(
                            code: opened ? "OPEN_PATH_OK" : "OPEN_PATH_FAILED",
                            data: ["target_path": targetPath],
                            message: opened
                                ? Self.localizedText("已打开链接。", "Link opened.")
                                : Self.localizedText("无法打开链接。", "Failed to open link."),
                            ok: opened
                        )
                    )
                }
                return
            }
            let fileURL = targetPath.hasPrefix("file://") ? (URL(string: targetPath) ?? URL(fileURLWithPath: targetPath)) : URL(fileURLWithPath: targetPath)
            guard FileManager.default.fileExists(atPath: fileURL.path) else {
                call.resolve(Self.commandResponse(code: "OPEN_PATH_FAILED", data: ["target_path": targetPath], message: Self.localizedText("目标路径不存在。", "Target path does not exist."), ok: false))
                return
            }
            var isDir: ObjCBool = false
            FileManager.default.fileExists(atPath: fileURL.path, isDirectory: &isDir)
            if isDir.boolValue {
                let documentsRoot = self.documentsRootDirectory().standardizedFileURL.path
                let resolvedTarget = fileURL.standardizedFileURL.path
                let insideDocuments = resolvedTarget == documentsRoot || resolvedTarget.hasPrefix(documentsRoot + "/")
                self.openInFiles(insideDocuments ? fileURL : self.documentsRootDirectory())
                call.resolve(Self.commandResponse(code: "OPEN_PATH_OK", data: ["target_path": targetPath], message: Self.localizedText("已打开目标。", "Target opened."), ok: true))
                return
            }
            guard let vc = self.bridge?.viewController else {
                call.resolve(Self.commandResponse(code: "OPEN_PATH_FAILED", data: ["target_path": targetPath], message: Self.localizedText("主视图控制器尚未就绪。", "Main view controller is not ready."), ok: false))
                return
            }
            let activity = UIActivityViewController(activityItems: [fileURL], applicationActivities: nil)
            self.setCenteredPopover(activity)
            vc.present(activity, animated: true)
            call.resolve(Self.commandResponse(code: "OPEN_PATH_OK", data: ["target_path": targetPath], message: Self.localizedText("已打开目标。", "Target opened."), ok: true))
        }
    }

    @objc func OpenLogDirectory(_ call: CAPPluginCall) {
        let exportDir = exportsDirectory()
        try? FileManager.default.createDirectory(at: exportDir, withIntermediateDirectories: true)
        let data: [String: Any] = [
            "target_uri": exportDir.path,
            "uri": exportDir.path,
            "path": exportDir.path,
            "directory": exportDir.path,
        ]
        openInFiles(exportDir)
        call.resolve(Self.commandResponse(code: "LOG_DIRECTORY_EXPORT_TARGET", data: data, message: Self.localizedText("已打开 iOS 文件应用导出目录（CFST-GUI/Exports）。", "iOS Files export directory opened (CFST-GUI/Exports)."), ok: true))
    }

    private func openInFiles(_ url: URL) {
        guard let encodedPath = url.path.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed),
              let sharedURL = URL(string: "shareddocuments://\(encodedPath)") else {
            return
        }
        DispatchQueue.main.async {
            UIApplication.shared.open(sharedURL)
        }
    }

    // TrollStore 注册 apple-magnifier://install 深链，可直接安装本地 IPA；
    // 未安装 TrollStore 时返回 false，调用方回退到手动从「文件」安装。
    private func openTrollStoreInstall(_ ipaURL: URL) -> Bool {
        var components = URLComponents()
        components.scheme = "apple-magnifier"
        components.host = "install"
        components.queryItems = [URLQueryItem(name: "url", value: ipaURL.path)]
        guard let installURL = components.url else { return false }
        let open: () -> Bool = {
            guard UIApplication.shared.canOpenURL(installURL) else { return false }
            UIApplication.shared.open(installURL)
            return true
        }
        if Thread.isMainThread { return open() }
        return DispatchQueue.main.sync(execute: open)
    }

    @objc func OpenReleasePage(_ call: CAPPluginCall) {
        DispatchQueue.main.async {
            if let url = URL(string: Self.releasePageURL) {
                UIApplication.shared.open(url)
            }
            call.resolve(Self.commandResponse(code: "RELEASE_OPENED", data: ["release_url": Self.releasePageURL], message: Self.localizedText("已打开发行页。", "Release page opened."), ok: true))
        }
    }

    // MARK: - Helpers

    private func clearPendingSelectCall() {
        stateLock.lock()
        pendingSelectCall = nil
        stateLock.unlock()
    }

    private func currentService() -> MobileapiService? {
        stateLock.lock()
        defer { stateLock.unlock() }
        return service
    }

    private func defaultRuntimeDirectory() -> URL {
        let appSupport = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        return appSupport.appendingPathComponent("CFST-GUI/mobile", isDirectory: true)
    }

    private func documentsRootDirectory() -> URL {
        FileManager.default.urls(for: .documentDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
    }

    private func exportsDirectory() -> URL {
        documentsRootDirectory().appendingPathComponent("Exports", isDirectory: true)
    }

    private func cleanupStaleExportTempFiles(maxAge: TimeInterval = 3600) {
        let exportDir = exportsDirectory()
        guard let entries = try? FileManager.default.contentsOfDirectory(
            at: exportDir,
            includingPropertiesForKeys: [.isRegularFileKey, .contentModificationDateKey],
            options: [.skipsHiddenFiles]
        ) else {
            return
        }
        let cutoff = Date().addingTimeInterval(-maxAge)
        for url in entries {
            let name = url.lastPathComponent
            guard name.range(of: #"^\d+-"#, options: .regularExpression) != nil,
                  let values = try? url.resourceValues(forKeys: [.isRegularFileKey, .contentModificationDateKey]),
                  values.isRegularFile == true,
                  let modified = values.contentModificationDate,
                  modified < cutoff else {
                continue
            }
            try? FileManager.default.removeItem(at: url)
        }
    }

    private func ensureFileWithinLimit(_ url: URL, limit: Int) throws {
        let values = try url.resourceValues(forKeys: [.fileSizeKey])
        if let size = values.fileSize, size > limit {
            throw NSError(
                domain: "CfstPlugin",
                code: 21,
                userInfo: [
                    NSLocalizedDescriptionKey: Self.localizedText(
                        "所选文件超过 \(limit / (1024 * 1024)) MiB 上限。",
                        "Selected file exceeds the \(limit / (1024 * 1024)) MiB limit."
                    ),
                ]
            )
        }
    }

    @discardableResult
    private func ensureServiceInitialized(forceInit: Bool = false) throws -> String {
        initLock.lock()
        defer { initLock.unlock() }

        let runtimeDir = defaultRuntimeDirectory()
        try FileManager.default.createDirectory(at: runtimeDir, withIntermediateDirectories: true)

        stateLock.lock()
        if service == nil {
            guard let created = MobileapiNewService() else {
                stateLock.unlock()
                throw NSError(domain: "CfstPlugin", code: 10, userInfo: [NSLocalizedDescriptionKey: "Failed to allocate MobileapiService."])
            }
            let sink = CfstEventSink { [weak self] eventJSON in
                self?.dispatchProbeEvent(eventJSON)
            }
            created.setEventSink(sink)
            self.eventSink = sink
            self.service = created
        }
        let svc = service!
        let alreadyInit = initialized
        stateLock.unlock()

        if !alreadyInit || forceInit {
            let response = Self.normalizeJSON(svc.initialize(runtimeDir.path))
            let obj = decodeJSONObject(response)
            if (obj["ok"] as? Bool) != true {
                let message = (obj["message"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
                throw NSError(domain: "CfstPlugin", code: 11, userInfo: [NSLocalizedDescriptionKey: (message?.isEmpty == false ? message! : Self.localizedText("iOS 运行时初始化失败。", "Failed to initialize iOS runtime."))])
            }
            stateLock.lock()
            initialized = true
            stateLock.unlock()
            return response
        }

        return Self.commandJSON(code: "MOBILE_INIT_OK", data: ["base_dir": runtimeDir.path], message: Self.localizedText("iOS mobile API 已就绪。", "iOS mobile API ready."), ok: true)
    }

    private func dispatchProbeEvent(_ eventJSON: String) {
        let normalized = Self.normalizeJSON(eventJSON)
        let decoded = decodeJSONObject(normalized)
        if !decoded.isEmpty {
            notifyListeners("probe:event", data: decoded)
            return
        }
        notifyListeners("probe:event", data: [
            "event": "probe.failed",
            "schema_version": "cfst-gui-event-v2",
            "task_id": "",
            "seq": 0,
            "ts": "",
            "payload": ["message": Self.localizedText("iOS 原生事件解析失败。", "Failed to parse native iOS event.")],
        ])
    }

    private func emitSyntheticEvent(name: String, payload: [String: Any]) {
        notifyListeners("probe:event", data: [
            "event": name,
            "schema_version": "cfst-gui-event-v2",
            "task_id": "",
            "seq": 0,
            "ts": "",
            "payload": payload,
        ])
    }

    private func handlePickedURL(_ url: URL, mode: String) throws -> [String: Any] {
        let accessed = url.startAccessingSecurityScopedResource()
        defer {
            if accessed {
                url.stopAccessingSecurityScopedResource()
            }
        }

        let displayName = url.lastPathComponent
        var data: [String: Any] = [
            "mode": mode,
            "canceled": false,
            "display_name": displayName,
            "uri": url.absoluteString,
        ]

        switch mode {
        case "export_target", "export_dir", "export_directory", "export_file", "save_file", "config_export", "config_archive_export":
            if let bookmark = try? url.bookmarkData(options: .minimalBookmark, includingResourceValuesForKeys: nil, relativeTo: nil) {
                if mode == "export_target" || mode == "export_dir" || mode == "export_directory" {
                    UserDefaults.standard.set(bookmark, forKey: Self.exportBookmarkKey)
                    UserDefaults.standard.set(displayName, forKey: Self.exportFolderNameKey)
                } else {
                    stateLock.lock()
                    pendingExportBookmarks[url.absoluteString] = bookmark
                    stateLock.unlock()
                }
            }
            data["target_uri"] = url.absoluteString
            data["path"] = displayName.isEmpty ? url.path : displayName
            return Self.commandResponse(code: "PATH_SELECTED", data: data, message: Self.localizedText("已选择导出目录。", "Export directory selected."), ok: true)

        case "config_archive_import":
            let isJSON = displayName.lowercased().hasSuffix(".json") || url.pathExtension.lowercased() == "json"
            let limit = isJSON ? Self.maxConfigJSONBytes : Self.maxConfigArchiveBytes
            try ensureFileWithinLimit(url, limit: limit)
            let fileData = try Data(contentsOf: url)
            if fileData.count > limit {
                let message = isJSON
                    ? Self.localizedText("配置文件超过 32 MiB 上限。", "Config JSON exceeds 32 MiB limit.")
                    : Self.localizedText("配置压缩包超过 32 MiB 上限。", "Config archive exceeds 32 MiB limit.")
                throw NSError(domain: "CfstPlugin", code: 21, userInfo: [NSLocalizedDescriptionKey: message])
            }
            data["content_base64"] = fileData.base64EncodedString()
            data["path"] = displayName.isEmpty ? url.path : displayName
            return Self.commandResponse(code: "PATH_SELECTED", data: data, message: Self.localizedText("已读取配置压缩包。", "Config archive loaded."), ok: true)

        case "config_import", "import_config":
            try ensureFileWithinLimit(url, limit: Self.maxConfigJSONBytes)
            let content = try String(contentsOf: url, encoding: .utf8)
            if content.utf8.count > Self.maxConfigJSONBytes {
                throw NSError(domain: "CfstPlugin", code: 21, userInfo: [NSLocalizedDescriptionKey: Self.localizedText("配置文件超过 32 MiB 上限。", "Config JSON exceeds 32 MiB limit.")])
            }
            data["content"] = content
            data["path"] = displayName.isEmpty ? url.path : displayName
            return Self.commandResponse(code: "PATH_SELECTED", data: data, message: Self.localizedText("已读取配置文件。", "Config file loaded."), ok: true)

        default:
            try ensureFileWithinLimit(url, limit: Self.maxConfigArchiveBytes)
            let importsDir = defaultRuntimeDirectory().appendingPathComponent("imports", isDirectory: true)
            try FileManager.default.createDirectory(at: importsDir, withIntermediateDirectories: true)
            let safeName = displayName.isEmpty ? "source.txt" : displayName
            let targetFile = importsDir.appendingPathComponent("\(UUID().uuidString)-\(safeName)")
            try FileManager.default.copyItem(at: url, to: targetFile)
            data["path"] = targetFile.path
            return Self.commandResponse(code: "PATH_SELECTED", data: data, message: Self.localizedText("已选择输入源文件。", "Source file selected."), ok: true)
        }
    }

    private func handleExportCommand(svc: MobileapiService, command: String, payload: String) -> String {
        let fallbackName: String
        switch command {
        case "config.export": fallbackName = "cfst-gui-config.json"
        case "archive.export": fallbackName = "cfst-gui-config.zip"
        case "results.export_csv": fallbackName = "result.csv"
        case "debug.export": fallbackName = "cfip-log.txt"
        default: fallbackName = "cfst-diagnostics.zip"
        }

        let exportDir = exportsDirectory()
        try? FileManager.default.createDirectory(at: exportDir, withIntermediateDirectories: true)

        var requestPayload = payload
        var tempFileURL: URL?
        if command == "debug.export" || command == "diagnostics.export" {
            let tempFile = exportDir.appendingPathComponent("\(UUID().uuidString)-\(fallbackName)")
            tempFileURL = tempFile
            if var obj = try? JSONSerialization.jsonObject(with: Data(payload.utf8)) as? [String: Any] {
                obj["temp_file_path"] = tempFile.path
                if let encoded = try? JSONSerialization.data(withJSONObject: obj),
                   let str = String(data: encoded, encoding: .utf8) {
                    requestPayload = str
                }
            }
        }
        defer {
            if let tempFileURL, FileManager.default.fileExists(atPath: tempFileURL.path) {
                try? FileManager.default.removeItem(at: tempFileURL)
            }
        }

        let rawResponse = Self.normalizeJSON(svc.invoke(command, payloadJSON: requestPayload))
        guard var responseObj = try? JSONSerialization.jsonObject(with: Data(rawResponse.utf8)) as? [String: Any],
              var data = responseObj["data"] as? [String: Any] else {
            return rawResponse
        }

        let fileName = (data["file_name"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
        let rawTargetName = (fileName?.isEmpty == false) ? fileName! : fallbackName
        let sanitizedTargetName = (rawTargetName as NSString).lastPathComponent.trimmingCharacters(in: .whitespacesAndNewlines)
        let targetName = sanitizedTargetName.isEmpty ? fallbackName : sanitizedTargetName
        var writtenURL: URL?
        var writeError: String?

        if let content = data["content"] as? String, !content.isEmpty {
            let dest = exportDir.appendingPathComponent(targetName)
            if let bytes = content.data(using: .utf8) {
                do {
                    try bytes.write(to: dest, options: .atomic)
                    writtenURL = dest
                    data.removeValue(forKey: "content")
                } catch {
                    writeError = error.localizedDescription
                }
            } else {
                writeError = Self.localizedText("导出内容编码失败。", "Failed to encode export content.")
            }
        } else if let contentBase64 = data["content_base64"] as? String, !contentBase64.isEmpty {
            if let decoded = Data(base64Encoded: contentBase64, options: .ignoreUnknownCharacters) {
                let dest = exportDir.appendingPathComponent(targetName)
                do {
                    try decoded.write(to: dest, options: .atomic)
                    writtenURL = dest
                    data.removeValue(forKey: "content_base64")
                } catch {
                    writeError = error.localizedDescription
                }
            } else {
                writeError = Self.localizedText("导出内容解码失败。", "Failed to decode export content.")
            }
        } else if let tempPath = data["temp_file_path"] as? String, !tempPath.isEmpty {
            let tempURL = URL(fileURLWithPath: tempPath)
            let dest = exportDir.appendingPathComponent(targetName)
            if FileManager.default.fileExists(atPath: tempURL.path) {
                do {
                    if FileManager.default.fileExists(atPath: dest.path) {
                        _ = try FileManager.default.replaceItemAt(dest, withItemAt: tempURL)
                    } else {
                        try FileManager.default.moveItem(at: tempURL, to: dest)
                    }
                    writtenURL = dest
                    data.removeValue(forKey: "temp_file_path")
                } catch {
                    writeError = error.localizedDescription
                }
            } else {
                writeError = Self.localizedText("未找到待导出的临时文件。", "Temporary export file was not found.")
            }
        }

        if let writeError {
            responseObj["ok"] = false
            responseObj["code"] = "EXPORT_WRITE_FAILED"
            responseObj["message"] = Self.localizedText("写入导出文件失败：\(writeError)", "Failed to write export file: \(writeError)")
            data["file_name"] = targetName
            responseObj["data"] = data
            if let encoded = try? JSONSerialization.data(withJSONObject: responseObj),
               let jsonString = String(data: encoded, encoding: .utf8) {
                return jsonString
            }
            return rawResponse
        }

        if let writtenURL {
            let requestedTargetURI: String? = {
                guard let obj = try? JSONSerialization.jsonObject(with: Data(payload.utf8)) as? [String: Any] else { return nil }
                let raw = (obj["target_uri"] as? String ?? obj["targetUri"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                return raw.isEmpty ? nil : raw
            }()
            data["file_name"] = targetName
            data["path"] = writtenURL.path
            let copyResult = tryCopyToSavedExportBookmark(from: writtenURL, fileName: targetName, requestedTargetURI: requestedTargetURI)
            if let copiedURL = copyResult.url {
                data["target_uri"] = copiedURL.absoluteString
                data["saved_to_target"] = true
            } else {
                data["target_uri"] = writtenURL.path
                if let copyError = copyResult.error {
                    data["saved_to_target"] = false
                    let warning = Self.localizedText(
                        "已写入应用导出目录，但复制到所选导出目录失败：\(copyError)",
                        "Saved to the app export directory, but copying to the selected export directory failed: \(copyError)"
                    )
                    if let existingWarnings = responseObj["warnings"] as? [String] {
                        responseObj["warnings"] = existingWarnings + [warning]
                    } else {
                        responseObj["warnings"] = [warning]
                    }
                    if let message = responseObj["message"] as? String, !message.isEmpty {
                        responseObj["message"] = "\(message) \(warning)"
                    } else {
                        responseObj["message"] = warning
                    }
                }
            }
            responseObj["data"] = data
            if let encoded = try? JSONSerialization.data(withJSONObject: responseObj),
               let jsonString = String(data: encoded, encoding: .utf8) {
                return jsonString
            }
        }
        return rawResponse
    }

    private func consumePendingExportBookmark(for targetURI: String?) -> Data? {
        guard let targetURI, !targetURI.isEmpty else { return nil }
        stateLock.lock()
        defer { stateLock.unlock() }
        return pendingExportBookmarks.removeValue(forKey: targetURI)
    }

    private func tryCopyToSavedExportBookmark(from sourceURL: URL, fileName: String, requestedTargetURI: String? = nil) -> (url: URL?, error: String?) {
        let pendingBookmark = consumePendingExportBookmark(for: requestedTargetURI)
        guard let bookmark = pendingBookmark ?? UserDefaults.standard.data(forKey: Self.exportBookmarkKey) else {
            return (nil, nil)
        }
        var stale = false
        guard let folderURL = try? URL(resolvingBookmarkData: bookmark, options: [.withoutUI], relativeTo: nil, bookmarkDataIsStale: &stale) else {
            return (nil, Self.localizedText("已保存的导出目录授权已失效，请重新选择导出目录。", "The saved export directory permission is no longer valid; please select the export directory again."))
        }
        let accessed = folderURL.startAccessingSecurityScopedResource()
        defer {
            if accessed {
                folderURL.stopAccessingSecurityScopedResource()
            }
        }
        if stale, pendingBookmark == nil,
           let refreshed = try? folderURL.bookmarkData(options: .minimalBookmark, includingResourceValuesForKeys: nil, relativeTo: nil) {
            UserDefaults.standard.set(refreshed, forKey: Self.exportBookmarkKey)
        }
        let targetURL = folderURL.appendingPathComponent(fileName)
        let stagedURL = folderURL.appendingPathComponent(".\(UUID().uuidString)-\(fileName).tmp")
        do {
            try FileManager.default.copyItem(at: sourceURL, to: stagedURL)
            if FileManager.default.fileExists(atPath: targetURL.path) {
                _ = try FileManager.default.replaceItemAt(targetURL, withItemAt: stagedURL)
            } else {
                try FileManager.default.moveItem(at: stagedURL, to: targetURL)
            }
            return (targetURL, nil)
        } catch {
            try? FileManager.default.removeItem(at: stagedURL)
            return (nil, error.localizedDescription)
        }
    }

    private func appVersion() -> String {
        let own = Bundle(for: CfstPlugin.self).object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String
        let main = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String
        let raw = own ?? main
        let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return trimmed.isEmpty ? "1.0" : trimmed
    }

    private func fetchLatestRelease() throws -> [String: Any] {
        guard let url = URL(string: Self.latestReleaseAPI), CfstUpdateRedirectDelegate.isAllowedURL(url) else {
            throw URLError(.badURL)
        }
        var request = URLRequest(url: url, timeoutInterval: 20)
        request.setValue("application/vnd.github+json", forHTTPHeaderField: "Accept")
        request.setValue("CFST-GUI/\(appVersion()) (iOS)", forHTTPHeaderField: "User-Agent")

        let config = URLSessionConfiguration.ephemeral
        config.timeoutIntervalForRequest = 20
        config.timeoutIntervalForResource = 30
        let delegate = CfstUpdateRedirectDelegate()
        let session = URLSession(configuration: config, delegate: delegate, delegateQueue: nil)
        defer { session.finishTasksAndInvalidate() }
        let semaphore = DispatchSemaphore(value: 0)
        var resultData: Data?
        var resultResponse: URLResponse?
        var resultError: Error?
        let task = session.dataTask(with: request) { data, response, error in
            resultData = data
            resultResponse = response
            resultError = error
            semaphore.signal()
        }
        task.resume()
        if semaphore.wait(timeout: .now() + 35) == .timedOut {
            task.cancel()
            throw URLError(.timedOut)
        }

        if let resultError { throw resultError }
        if let http = resultResponse as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
            throw NSError(domain: "CfstPlugin", code: http.statusCode, userInfo: [NSLocalizedDescriptionKey: Self.localizedText("GitHub API 返回状态码 \(http.statusCode)", "GitHub API returned status code \(http.statusCode)")])
        }
        guard let resultData, resultData.count <= Self.maxUpdateMetadataBytes else {
            throw NSError(domain: "CfstPlugin", code: 20, userInfo: [NSLocalizedDescriptionKey: Self.localizedText("GitHub Release 响应超过大小上限或为空。", "GitHub Release response is empty or exceeds the size limit.")])
        }
        guard let json = try JSONSerialization.jsonObject(with: resultData) as? [String: Any] else {
            throw NSError(domain: "CfstPlugin", code: 20, userInfo: [NSLocalizedDescriptionKey: Self.localizedText("GitHub Release 响应格式无效。", "Invalid GitHub Release response format.")])
        }
        return json
    }

    private func checkForUpdatesPayload(release: [String: Any]) throws -> [String: Any] {
        let latestVersion = Self.normalizeVersion(release["tag_name"] as? String ?? "")
        if latestVersion.isEmpty {
            throw NSError(domain: "CfstPlugin", code: 21, userInfo: [NSLocalizedDescriptionKey: Self.localizedText("GitHub Release 缺少版本号（tag_name）。", "GitHub Release is missing tag_name.")])
        }
        let currentVersion = appVersion()
        let isDraft = (release["draft"] as? Bool) ?? false
        let isPrerelease = (release["prerelease"] as? Bool) ?? false
        let isStable = !isDraft && !isPrerelease && Self.isStableVersionTag(latestVersion)
        let updateAvailable = isStable && Self.compareVersions(latestVersion, currentVersion) > 0

        let releaseAssets = release["assets"] as? [[String: Any]] ?? []
        let platformSupported: Bool
        if releaseAssets.isEmpty {
            platformSupported = true
        } else {
            let hasIPA = releaseAssets.contains { ($0["name"] as? String) == Self.iosAssetName }
            let hasPlatformAssets = releaseAssets.contains {
                let name = ($0["name"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                return name.hasPrefix("cfst-gui-") && name != Self.updateManifestName
            }
            platformSupported = hasIPA || !hasPlatformAssets
        }

        return [
            "current_version": currentVersion,
            "install_mode": "ios_ipa",
            "platform": "ios",
            "latest_version": latestVersion,
            "release_name": release["name"] as? String ?? "",
            "release_url": release["html_url"] as? String ?? Self.releasePageURL,
            "update_available": updateAvailable,
            "platform_supported": platformSupported,
            "asset_name": "",
            "download_url": "",
            "sha256": "",
        ]
    }

    private func downloadFile(from url: URL, to destination: URL, onProgress: @escaping (Int64, Int64, Int) -> Void) throws {
        guard CfstUpdateRedirectDelegate.isAllowedURL(url) else {
            throw URLError(.unsupportedURL)
        }
        var request = URLRequest(url: url, timeoutInterval: 120)
        request.setValue("CFST-GUI/\(appVersion()) (iOS)", forHTTPHeaderField: "User-Agent")

        let config = URLSessionConfiguration.ephemeral
        config.timeoutIntervalForRequest = 120
        config.timeoutIntervalForResource = 600
        let delegate = CfstUpdateRedirectDelegate()
        let session = URLSession(configuration: config, delegate: delegate, delegateQueue: nil)
        defer { session.finishTasksAndInvalidate() }
        let semaphore = DispatchSemaphore(value: 0)
        var resultResponse: URLResponse?
        var resultError: Error?
        var moveError: Error?
        var moved = false
        let tempDest = destination.deletingLastPathComponent().appendingPathComponent(".\(UUID().uuidString).part")
        let task = session.downloadTask(with: request) { location, response, error in
            resultResponse = response
            resultError = error
            let statusOK = (response as? HTTPURLResponse).map { (200...299).contains($0.statusCode) } ?? true
            if error == nil, statusOK, let location {
                do {
                    try FileManager.default.moveItem(at: location, to: tempDest)
                    if FileManager.default.fileExists(atPath: destination.path) {
                        _ = try FileManager.default.replaceItemAt(destination, withItemAt: tempDest)
                    } else {
                        try FileManager.default.moveItem(at: tempDest, to: destination)
                    }
                    moved = true
                } catch {
                    try? FileManager.default.removeItem(at: tempDest)
                    moveError = error
                }
            }
            semaphore.signal()
        }
        task.resume()
        if semaphore.wait(timeout: .now() + 610) == .timedOut {
            task.cancel()
            try? FileManager.default.removeItem(at: tempDest)
            throw URLError(.timedOut)
        }

        if let resultError { throw resultError }
        if let http = resultResponse as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
            throw NSError(domain: "CfstPlugin", code: http.statusCode, userInfo: [NSLocalizedDescriptionKey: Self.localizedText("下载失败，状态码 \(http.statusCode)", "Download failed with status code \(http.statusCode)")])
        }
        if let moveError { throw moveError }
        guard moved else {
            throw NSError(domain: "CfstPlugin", code: 22, userInfo: [NSLocalizedDescriptionKey: Self.localizedText("下载文件为空。", "Downloaded file is empty.")])
        }
        let attrs = try FileManager.default.attributesOfItem(atPath: destination.path)
        let size = (attrs[.size] as? NSNumber)?.int64Value ?? 0
        onProgress(size, size, 100)
    }

    private func bridgeTrace(event: String, fields: [String: String]) {
        guard let svc = currentService() else { return }
        var entry: [String: Any] = ["source": "ios", "event": event]
        for (key, value) in fields {
            entry[key] = value
        }
        if let data = try? JSONSerialization.data(withJSONObject: entry),
           let text = String(data: data, encoding: .utf8) {
            _ = svc.invoke("bridge.trace", payloadJSON: text)
        }
    }

    private func decodeJSONObject(_ raw: String) -> [String: Any] {
        let normalized = Self.normalizeJSON(raw)
        guard let data = normalized.data(using: .utf8),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return [:]
        }
        return obj
    }

    private static func commandResponse(code: String, data: [String: Any]?, message: String, ok: Bool) -> [String: Any] {
        return [
            "code": code,
            "data": data ?? NSNull(),
            "message": message,
            "ok": ok,
            "schema_version": "cfst-gui-command-v2",
            "task_id": NSNull(),
            "warnings": [],
        ]
    }

    private static func commandJSON(code: String, data: [String: Any]?, message: String, ok: Bool) -> String {
        let payload = commandResponse(code: code, data: data, message: message, ok: ok)
        guard let encoded = try? JSONSerialization.data(withJSONObject: payload),
              let text = String(data: encoded, encoding: .utf8) else {
            return "{}"
        }
        return text
    }

    private static func normalizeSelectMode(_ mode: String?) -> String {
        let trimmed = (mode ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty { return "source_file" }
        return trimmed.lowercased().replacingOccurrences(of: "-", with: "_")
    }

    private static func normalizeJSON(_ raw: String) -> String {
        var value = raw
        if value.hasPrefix("\u{FEFF}") {
            value.removeFirst()
        }
        var output = String()
        output.reserveCapacity(value.count)
        var inString = false
        var escaped = false
        for scalar in value.unicodeScalars {
            if escaped {
                output.unicodeScalars.append(scalar)
                escaped = false
                continue
            }
            if inString && scalar == "\\" {
                output.unicodeScalars.append(scalar)
                escaped = true
                continue
            }
            if scalar == "\"" {
                inString.toggle()
                output.unicodeScalars.append(scalar)
                continue
            }
            if scalar.value >= 0x20 {
                output.unicodeScalars.append(scalar)
                continue
            }
            if inString {
                output += String(format: "\\u%04X", scalar.value)
            } else if scalar == "\t" || scalar == "\n" || scalar == "\r" {
                output.unicodeScalars.append(scalar)
            }
        }
        return output
    }

    private static func normalizeVersion(_ raw: String) -> String {
        var trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.hasPrefix("v") || trimmed.hasPrefix("V") {
            trimmed.removeFirst()
        }
        return trimmed
    }

    private static func isStableVersionTag(_ raw: String) -> Bool {
        var normalized = normalizeVersion(raw)
        if normalized.isEmpty { return false }
        if let plus = normalized.firstIndex(of: "+") {
            normalized = String(normalized[..<plus])
        }
        if normalized.contains("-") { return false }
        return normalized.first?.isNumber == true
    }

    private static func compareVersions(_ left: String, _ right: String) -> Int {
        func parseParts(_ value: String) -> [Int] {
            var normalized = normalizeVersion(value)
            if let cut = normalized.firstIndex(where: { $0 == "-" || $0 == "+" }) {
                normalized = String(normalized[..<cut])
            }
            let parts = normalized.split(separator: ".").map { segment -> Int in
                let digits = segment.prefix { $0.isNumber }
                return Int(digits) ?? 0
            }
            return parts.isEmpty ? [0] : parts
        }
        var l = parseParts(left)
        var r = parseParts(right)
        let count = max(l.count, r.count)
        while l.count < count { l.append(0) }
        while r.count < count { r.append(0) }
        for i in 0..<count {
            if l[i] > r[i] { return 1 }
            if l[i] < r[i] { return -1 }
        }
        return 0
    }

    private static func extractSHA256(from asset: [String: Any]) -> String {
        guard let digest = asset["digest"] as? String else { return "" }
        let trimmed = digest.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.lowercased().hasPrefix("sha256:") {
            return String(trimmed.dropFirst("sha256:".count)).trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        }
        return ""
    }

    private static func isValidSHA256(_ value: String) -> Bool {
        guard value.count == 64 else { return false }
        return value.utf8.allSatisfy { byte in
            (byte >= 48 && byte <= 57) || (byte >= 65 && byte <= 70) || (byte >= 97 && byte <= 102)
        }
    }

    private static func sha256Hex(of fileURL: URL) throws -> String {
        let handle = try FileHandle(forReadingFrom: fileURL)
        defer { try? handle.close() }
        var hasher = SHA256()
        while true {
            let chunk: Data = try autoreleasepool {
                try handle.read(upToCount: 64 * 1024) ?? Data()
            }
            if chunk.isEmpty {
                break
            }
            hasher.update(data: chunk)
        }
        return hasher.finalize().map { String(format: "%02x", $0) }.joined()
    }
}
