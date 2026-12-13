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
        CAPPluginMethod(name: "SelectPath", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "OpenPath", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "OpenLogDirectory", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "OpenReleasePage", returnType: CAPPluginReturnPromise),
    ]

    private static let releasePageURL = "https://github.com/axuitomo/CFST-GUI/releases/latest"
    private static let latestReleaseAPI = "https://api.github.com/repos/axuitomo/CFST-GUI/releases/latest"
    private static let updateManifestName = "cfst-gui-update-manifest.json"
    private static let iosAssetName = "cfst-gui-ios-arm64.ipa"
    private static let exportBookmarkKey = "cfst.ios.export.bookmark"
    private static let exportFolderNameKey = "cfst.ios.export.folderName"

    private let executor = DispatchQueue(label: "io.github.axuitomo.cfstgui.executor")
    private let coloExecutor = DispatchQueue(label: "io.github.axuitomo.cfstgui.colo")
    private let sourceExecutor = DispatchQueue(label: "io.github.axuitomo.cfstgui.source", attributes: .concurrent)
    private let stateLock = NSLock()

    private var service: MobileapiService?
    private var eventSink: CfstEventSink?
    private var initialized = false
    private var pendingSelectCall: CAPPluginCall?
    private var pendingSelectMode: String = "source_file"

    override public func load() {
        executor.async { [weak self] in
            guard let self else { return }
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
                let raw = try self.ensureServiceInitialized(forceInit: true)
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
            bridgeTrace(event: "invoke.reject", fields: ["action": "Invoke(\(command))", "error": error.localizedDescription])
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
        call.resolve(Self.commandResponse(code: "APP_INFO_READY", data: data, message: "应用信息已读取。", ok: true))
    }

    @objc func CheckForUpdates(_ call: CAPPluginCall) {
        sourceExecutor.async { [weak self] in
            guard let self else { return }
            do {
                let release = try self.fetchLatestRelease()
                let payload = try self.checkForUpdatesPayload(release: release)
                call.resolve(Self.commandResponse(code: "UPDATE_CHECK_OK", data: payload, message: "更新检查完成。", ok: true))
            } catch {
                call.reject(error.localizedDescription, nil, error)
            }
        }
    }

    @objc func DownloadAndInstallUpdate(_ call: CAPPluginCall) {
        sourceExecutor.async { [weak self] in
            guard let self else { return }
            do {
                let release = try self.fetchLatestRelease()
                var info = try self.checkForUpdatesPayload(release: release)
                let updateAvailable = (info["update_available"] as? Bool) == true
                if !updateAvailable {
                    info["downloaded_path"] = ""
                    info["install_started"] = false
                    info["next_action"] = "none"
                    call.resolve(Self.commandResponse(code: "UPDATE_ALREADY_LATEST", data: info, message: "当前已是最新版本。", ok: true))
                    return
                }
                guard let assets = release["assets"] as? [[String: Any]] else {
                    throw NSError(domain: "CfstPlugin", code: 1, userInfo: [NSLocalizedDescriptionKey: "GitHub Release 缺少 assets。"])
                }
                guard let ipaAsset = assets.first(where: { ($0["name"] as? String) == Self.iosAssetName }),
                      let downloadURLString = (ipaAsset["browser_download_url"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines),
                      !downloadURLString.isEmpty,
                      let downloadURL = URL(string: downloadURLString) else {
                    throw NSError(domain: "CfstPlugin", code: 2, userInfo: [NSLocalizedDescriptionKey: "GitHub Release 缺少 iOS IPA 资产。"])
                }

                let expectedSHA = Self.extractSHA256(from: ipaAsset)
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

                if !expectedSHA.isEmpty {
                    let actualSHA = try Self.sha256Hex(of: destinationFile)
                    if actualSHA.caseInsensitiveCompare(expectedSHA) != .orderedSame {
                        try? FileManager.default.removeItem(at: destinationFile)
                        throw NSError(domain: "CfstPlugin", code: 3, userInfo: [NSLocalizedDescriptionKey: "下载的 iOS IPA 校验和不一致。"])
                    }
                }

                info["asset_name"] = Self.iosAssetName
                info["download_url"] = downloadURLString
                info["sha256"] = expectedSHA
                info["downloaded_path"] = destinationFile.path
                info["install_started"] = false
                info["next_action"] = "manual"
                call.resolve(
                    Self.commandResponse(
                        code: "UPDATE_DOWNLOADED_MANUAL_INSTALL",
                        data: info,
                        message: "已下载更新包到“文件”应用（CFST-GUI/Updates），未签名 IPA 请通过侧载工具安装。",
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
            call.resolve(Self.commandResponse(code: "IOS_SYSTEM_THEME", data: ["dark": dark], message: "系统主题状态已读取。", ok: true))
        }
    }

    @objc func SetSurfaceTheme(_ call: CAPPluginCall) {
        let dark = call.getBool("dark", false)
        let followSystem = call.getBool("followSystem")
        DispatchQueue.main.async { [weak self] in
            guard let self, let vc = self.bridge?.viewController else {
                call.resolve(Self.commandResponse(code: "IOS_SURFACE_THEME_UPDATED", data: [:], message: "原生窗口底色已同步当前主题。", ok: true))
                return
            }
            if followSystem == true {
                vc.overrideUserInterfaceStyle = .unspecified
            } else {
                vc.overrideUserInterfaceStyle = dark ? .dark : .light
            }
            let bgColor = dark
                ? UIColor(red: 15.0 / 255.0, green: 23.0 / 255.0, blue: 42.0 / 255.0, alpha: 1.0)
                : UIColor(red: 248.0 / 255.0, green: 250.0 / 255.0, blue: 252.0 / 255.0, alpha: 1.0)
            vc.view.backgroundColor = bgColor
            self.webView?.backgroundColor = bgColor
            self.webView?.scrollView.backgroundColor = bgColor
            call.resolve(Self.commandResponse(code: "IOS_SURFACE_THEME_UPDATED", data: [:], message: "原生窗口底色已同步当前主题。", ok: true))
        }
    }

    public func notifySystemThemeChanged(dark: Bool) {
        notifyListeners("system:theme_changed", data: ["dark": dark])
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
            call.resolve(Self.commandResponse(code: "PATH_SELECTION_DEPRECATED", data: data, message: "当前版本不再支持自定义储存目录，iOS 固定使用应用私有目录。", ok: true))
            return
        }

        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.stateLock.lock()
            if self.pendingSelectCall != nil {
                self.stateLock.unlock()
                call.reject("已有系统文件选择正在进行。")
                return
            }
            self.pendingSelectCall = call
            self.pendingSelectMode = mode
            self.stateLock.unlock()

            guard let presenter = self.bridge?.viewController else {
                self.clearPendingSelectCall()
                call.reject("视图控制器未就绪，无法打开文件选择器。")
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
                message: "已取消系统文件选择。",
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
                    message: "未选择任何文件。",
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
                call.resolve(Self.commandResponse(code: "OPEN_PATH_OK", data: ["target_path": targetPath], message: "已定位目标。", ok: true))
                return
            }
            if let remoteURL = URL(string: targetPath),
               let scheme = remoteURL.scheme?.lowercased(),
               scheme == "http" || scheme == "https" {
                UIApplication.shared.open(remoteURL)
                call.resolve(Self.commandResponse(code: "OPEN_PATH_OK", data: ["target_path": targetPath], message: "已打开链接。", ok: true))
                return
            }
            let fileURL = targetPath.hasPrefix("file://") ? (URL(string: targetPath) ?? URL(fileURLWithPath: targetPath)) : URL(fileURLWithPath: targetPath)
            if FileManager.default.fileExists(atPath: fileURL.path), let vc = self.bridge?.viewController {
                var isDir: ObjCBool = false
                FileManager.default.fileExists(atPath: fileURL.path, isDirectory: &isDir)
                if isDir.boolValue {
                    let docsURL = self.documentsRootDirectory()
                    if let sharedURL = URL(string: "shareddocuments://\(docsURL.path)"), UIApplication.shared.canOpenURL(sharedURL) {
                        UIApplication.shared.open(sharedURL)
                    }
                } else {
                    let activity = UIActivityViewController(activityItems: [fileURL], applicationActivities: nil)
                    self.setCenteredPopover(activity)
                    vc.present(activity, animated: true)
                }
            }
            call.resolve(Self.commandResponse(code: "OPEN_PATH_OK", data: ["target_path": targetPath], message: "已打开目标。", ok: true))
        }
    }

    @objc func OpenLogDirectory(_ call: CAPPluginCall) {
        let exportDir = exportsDirectory()
        try? FileManager.default.createDirectory(at: exportDir, withIntermediateDirectories: true)
        let data: [String: Any] = [
            "target_uri": exportDir.path,
            "uri": exportDir.path,
        ]
        call.resolve(Self.commandResponse(code: "LOG_DIRECTORY_EXPORT_TARGET", data: data, message: "已定位 iOS 文件应用导出目录（CFST-GUI/Exports）。", ok: true))
    }

    @objc func OpenReleasePage(_ call: CAPPluginCall) {
        DispatchQueue.main.async {
            if let url = URL(string: Self.releasePageURL) {
                UIApplication.shared.open(url)
            }
            call.resolve(Self.commandResponse(code: "RELEASE_OPENED", data: ["release_url": Self.releasePageURL], message: "已打开发行页。", ok: true))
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

    @discardableResult
    private func ensureServiceInitialized(forceInit: Bool = false) throws -> String {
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
                throw NSError(domain: "CfstPlugin", code: 11, userInfo: [NSLocalizedDescriptionKey: (message?.isEmpty == false ? message! : "iOS 运行时初始化失败。")])
            }
            stateLock.lock()
            initialized = true
            stateLock.unlock()
            return response
        }

        return Self.commandJSON(code: "MOBILE_INIT_OK", data: ["base_dir": runtimeDir.path], message: "iOS mobile API 已就绪。", ok: true)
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
            "payload": ["message": "iOS 原生事件解析失败。"],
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
                UserDefaults.standard.set(bookmark, forKey: Self.exportBookmarkKey)
                UserDefaults.standard.set(displayName, forKey: Self.exportFolderNameKey)
            }
            data["target_uri"] = url.absoluteString
            data["path"] = displayName.isEmpty ? url.path : displayName
            return Self.commandResponse(code: "PATH_SELECTED", data: data, message: "已选择导出目录。", ok: true)

        case "config_archive_import":
            let fileData = try Data(contentsOf: url)
            data["content_base64"] = fileData.base64EncodedString()
            data["path"] = displayName.isEmpty ? url.path : displayName
            return Self.commandResponse(code: "PATH_SELECTED", data: data, message: "已读取配置压缩包。", ok: true)

        case "config_import", "import_config":
            let content = try String(contentsOf: url, encoding: .utf8)
            data["content"] = content
            data["path"] = displayName.isEmpty ? url.path : displayName
            return Self.commandResponse(code: "PATH_SELECTED", data: data, message: "已读取配置文件。", ok: true)

        default:
            let importsDir = defaultRuntimeDirectory().appendingPathComponent("imports", isDirectory: true)
            try FileManager.default.createDirectory(at: importsDir, withIntermediateDirectories: true)
            let safeName = displayName.isEmpty ? "source.txt" : displayName
            let targetFile = importsDir.appendingPathComponent("\(Int(Date().timeIntervalSince1970))-\(safeName)")
            if FileManager.default.fileExists(atPath: targetFile.path) {
                try FileManager.default.removeItem(at: targetFile)
            }
            try FileManager.default.copyItem(at: url, to: targetFile)
            data["path"] = targetFile.path
            return Self.commandResponse(code: "PATH_SELECTED", data: data, message: "已选择输入源文件。", ok: true)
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
        if command == "debug.export" || command == "diagnostics.export" {
            let tempFile = exportDir.appendingPathComponent("\(Int(Date().timeIntervalSince1970))-\(fallbackName)")
            if var obj = try? JSONSerialization.jsonObject(with: Data(payload.utf8)) as? [String: Any] {
                obj["temp_file_path"] = tempFile.path
                if let encoded = try? JSONSerialization.data(withJSONObject: obj),
                   let str = String(data: encoded, encoding: .utf8) {
                    requestPayload = str
                }
            }
        }

        let rawResponse = Self.normalizeJSON(svc.invoke(command, payloadJSON: requestPayload))
        guard var responseObj = try? JSONSerialization.jsonObject(with: Data(rawResponse.utf8)) as? [String: Any],
              var data = responseObj["data"] as? [String: Any] else {
            return rawResponse
        }

        let fileName = (data["file_name"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
        let targetName = (fileName?.isEmpty == false) ? fileName! : fallbackName
        var writtenURL: URL?

        if let content = data["content"] as? String, !content.isEmpty {
            let dest = exportDir.appendingPathComponent(targetName)
            if let bytes = content.data(using: .utf8) {
                try? bytes.write(to: dest, options: .atomic)
                writtenURL = dest
                data.removeValue(forKey: "content")
            }
        } else if let contentBase64 = data["content_base64"] as? String, !contentBase64.isEmpty,
                  let decoded = Data(base64Encoded: contentBase64, options: .ignoreUnknownCharacters) {
            let dest = exportDir.appendingPathComponent(targetName)
            try? decoded.write(to: dest, options: .atomic)
            writtenURL = dest
            data.removeValue(forKey: "content_base64")
        } else if let tempPath = data["temp_file_path"] as? String, !tempPath.isEmpty {
            let tempURL = URL(fileURLWithPath: tempPath)
            let dest = exportDir.appendingPathComponent(targetName)
            if FileManager.default.fileExists(atPath: tempURL.path) {
                try? FileManager.default.removeItem(at: dest)
                try? FileManager.default.moveItem(at: tempURL, to: dest)
                writtenURL = dest
                data.removeValue(forKey: "temp_file_path")
            }
        }

        if let writtenURL {
            _ = tryCopyToSavedExportBookmark(from: writtenURL, fileName: targetName)
            data["path"] = writtenURL.path
            data["target_uri"] = writtenURL.path
            responseObj["data"] = data
            if let encoded = try? JSONSerialization.data(withJSONObject: responseObj),
               let jsonString = String(data: encoded, encoding: .utf8) {
                return jsonString
            }
        }
        return rawResponse
    }

    private func tryCopyToSavedExportBookmark(from sourceURL: URL, fileName: String) -> URL? {
        guard let bookmark = UserDefaults.standard.data(forKey: Self.exportBookmarkKey) else {
            return nil
        }
        var stale = false
        guard let folderURL = try? URL(resolvingBookmarkData: bookmark, options: [], relativeTo: nil, bookmarkDataIsStale: &stale) else {
            return nil
        }
        let accessed = folderURL.startAccessingSecurityScopedResource()
        defer {
            if accessed {
                folderURL.stopAccessingSecurityScopedResource()
            }
        }
        let targetURL = folderURL.appendingPathComponent(fileName)
        try? FileManager.default.removeItem(at: targetURL)
        do {
            try FileManager.default.copyItem(at: sourceURL, to: targetURL)
            return targetURL
        } catch {
            return nil
        }
    }

    private func appVersion() -> String {
        let raw = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String
        let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return trimmed.isEmpty ? "1.0" : trimmed
    }

    private func fetchLatestRelease() throws -> [String: Any] {
        guard let url = URL(string: Self.latestReleaseAPI) else {
            throw URLError(.badURL)
        }
        var request = URLRequest(url: url, timeoutInterval: 20)
        request.setValue("application/vnd.github+json", forHTTPHeaderField: "Accept")
        request.setValue("CFST-GUI/\(appVersion()) (iOS)", forHTTPHeaderField: "User-Agent")

        let semaphore = DispatchSemaphore(value: 0)
        var resultData: Data?
        var resultResponse: URLResponse?
        var resultError: Error?
        URLSession.shared.dataTask(with: request) { data, response, error in
            resultData = data
            resultResponse = response
            resultError = error
            semaphore.signal()
        }.resume()
        semaphore.wait()

        if let resultError { throw resultError }
        if let http = resultResponse as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
            throw NSError(domain: "CfstPlugin", code: http.statusCode, userInfo: [NSLocalizedDescriptionKey: "GitHub API 返回状态码 \(http.statusCode)"])
        }
        guard let resultData,
              let json = try JSONSerialization.jsonObject(with: resultData) as? [String: Any] else {
            throw NSError(domain: "CfstPlugin", code: 20, userInfo: [NSLocalizedDescriptionKey: "GitHub Release 响应格式无效。"])
        }
        return json
    }

    private func checkForUpdatesPayload(release: [String: Any]) throws -> [String: Any] {
        let latestVersion = Self.normalizeVersion(release["tag_name"] as? String ?? "")
        if latestVersion.isEmpty {
            throw NSError(domain: "CfstPlugin", code: 21, userInfo: [NSLocalizedDescriptionKey: "GitHub Release 缺少版本号（tag_name）。"])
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
        var request = URLRequest(url: url, timeoutInterval: 120)
        request.setValue("CFST-GUI/\(appVersion()) (iOS)", forHTTPHeaderField: "User-Agent")

        let semaphore = DispatchSemaphore(value: 0)
        var tempURL: URL?
        var resultResponse: URLResponse?
        var resultError: Error?
        let task = URLSession.shared.downloadTask(with: request) { location, response, error in
            tempURL = location
            resultResponse = response
            resultError = error
            semaphore.signal()
        }
        task.resume()
        semaphore.wait()

        if let resultError { throw resultError }
        if let http = resultResponse as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
            throw NSError(domain: "CfstPlugin", code: http.statusCode, userInfo: [NSLocalizedDescriptionKey: "下载失败，状态码 \(http.statusCode)"])
        }
        guard let tempURL else {
            throw NSError(domain: "CfstPlugin", code: 22, userInfo: [NSLocalizedDescriptionKey: "下载文件为空。"])
        }
        let attrs = try FileManager.default.attributesOfItem(atPath: tempURL.path)
        let size = (attrs[.size] as? NSNumber)?.int64Value ?? 0
        onProgress(size, size, 100)
        try? FileManager.default.removeItem(at: destination)
        try FileManager.default.moveItem(at: tempURL, to: destination)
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

    private static func sha256Hex(of fileURL: URL) throws -> String {
        let data = try Data(contentsOf: fileURL)
        let digest = SHA256.hash(data: data)
        return digest.map { String(format: "%02x", $0) }.joined()
    }
}
