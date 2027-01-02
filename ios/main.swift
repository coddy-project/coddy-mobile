import Foundation
#if CODDY_WIDGET
import WidgetKit
#endif
import UIKit
import WebKit
import Darwin
import UserNotifications
import UniformTypeIdentifiers

@_silgen_name("CoddyCall")
private func CoddyCall(_ root: UnsafeMutablePointer<CChar>, _ json: UnsafeMutablePointer<CChar>) -> UnsafeMutablePointer<CChar>?

private struct StartResult: Decodable {
    let url: String?
    let token: String?
    let error: String?
}

private struct StatusResult: Decodable {
    let active: Bool
    let revision: Int64
    let event: String
    let run: Int64?
    let steps: Int64?
    let error: String?
}

private struct StatusWatch: Decodable {
    let fd: Int32
}

private struct ImportResult: Decodable {
    let folder: String?
    let error: String?
}

final class Host: UIViewController, WKNavigationDelegate, WKUIDelegate, UIDocumentPickerDelegate {
    private var webView: WKWebView!
    private let queue = DispatchQueue(label: "coddy.start")
    private let archiveQueue = DispatchQueue(label: "coddy.archive")
    private var origin: URL?
    private var rootPath = ""
    private var ready = false
    private var popup: WKWebView?
    private var popupDelegate: PopupDelegate?
    private var pendingImport: URL?
    private var archiveOpenInFlight = false
    private var pendingArchiveAlert: String?
    private var exportFinishing = false
    private var pendingPicker = false
    private var archivePageReady = false
    private var exportPicker: UIDocumentPickerViewController?
    private var exportID: String?
    private var exportDirectory: URL?
    private var statusTimer: Timer?
    private var source: DispatchSourceRead?
    private var latest: StatusResult?
    private var reads = StatusReads()
    private var disconnected = false
    private var optionEpoch = 0
    private var requested: Bool {
        #if CODDY_CONTINUED_TASKS
        if #available(iOS 26.0, *) { return TurnContinuation.shared.requested }
        #endif
        return false
    }
    private let backgroundButton = UIButton(type: .system)
    private var isRussian: Bool { Locale.preferredLanguages.first?.hasPrefix("ru") == true }
    private func text(_ en: String, _ ru: String) -> String { isRussian ? ru : en }
    private var continuing: Bool {
        #if CODDY_CONTINUED_TASKS
        if #available(iOS 26.0, *) { return TurnContinuation.shared.active }
        #endif
        return false
    }
    private var backgroundTask: UIBackgroundTaskIdentifier = .invalid
    private var backgrounded = false
    private var lastRevision: Int64?
    #if CODDY_WIDGET
    private var lastWidgetUpdate = Date.distantPast
    #endif
    #if targetEnvironment(simulator)
    private var smokePhase = 0
    private var smokeInFlight = false
    private var smokeTimer: Timer?
    #endif

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = UIColor(red: 16/255, green: 16/255, blue: 22/255, alpha: 1)
        overrideUserInterfaceStyle = .dark
        do {
            let support = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
            var root = support.appendingPathComponent("Coddy", isDirectory: true)
            #if targetEnvironment(simulator)
            if ProcessInfo.processInfo.arguments.contains("--coddy-smoke") {
                root = support.appendingPathComponent("Coddy-Smoke", isDirectory: true)
                if FileManager.default.fileExists(atPath: root.path) { try FileManager.default.removeItem(at: root) }
            }
            #endif
            try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
            rootPath = root.path
        } catch {
            showFailure("Cannot create application support directory")
            return
        }
        start()
    }

    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        showArchiveAlertIfPossible()
        if pendingPicker { showImportPicker() }
    }

    private func showFailure(_ message: String) {
        let label = UILabel()
        label.text = message
        label.textColor = .white
        label.textAlignment = .center
        label.numberOfLines = 0
        label.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(label)
        NSLayoutConstraint.activate([label.centerXAnchor.constraint(equalTo: view.centerXAnchor), label.centerYAnchor.constraint(equalTo: view.centerYAnchor), label.leadingAnchor.constraint(greaterThanOrEqualTo: view.leadingAnchor, constant: 20), label.trailingAnchor.constraint(lessThanOrEqualTo: view.trailingAnchor, constant: -20)])
    }

    private func call<T: Decodable>(_ request: [String: Any], as type: T.Type) -> T? {
        guard let data = try? JSONSerialization.data(withJSONObject: request),
              let json = String(data: data, encoding: .utf8) else { return nil }
        return rootPath.withCString { rootPtr in
            json.withCString { requestPtr in
                guard let response = CoddyCall(UnsafeMutablePointer(mutating: rootPtr), UnsafeMutablePointer(mutating: requestPtr)) else { return nil }
                defer { free(response) }
                guard let string = String(validatingUTF8: response), let data = string.data(using: .utf8) else { return nil }
                return try? JSONDecoder().decode(type, from: data)
            }
        }
    }

    private func start() {
        queue.async { [weak self] in
            guard let self = self else { return }
            let result = self.call(["op": "start"], as: StartResult.self)
            DispatchQueue.main.async { self.configure(result) }
        }
    }

    func prepareForBackground() {
        optionEpoch += 1
        guard ready, !continuing, backgroundTask == .invalid else { return }
        backgroundTask = UIApplication.shared.beginBackgroundTask(withName: "Coddy completion") { [weak self] in
            self?.endBackgroundTask()
        }
    }

    func enterBackground() {
        backgrounded = true
        pollStatus()
    }

    func enterForeground() {
        backgrounded = false
        showArchiveAlertIfPossible()
        endBackgroundTask()
        pollStatus()
    }

    func disconnect() {
        disconnected = true
        ready = false
        stopContinuation()
        endBackgroundTask()
        statusTimer?.invalidate()
        source?.cancel()
    }

    private func endBackgroundTask() {
        guard backgroundTask != .invalid else { return }
        let task = backgroundTask
        backgroundTask = .invalid
        UIApplication.shared.endBackgroundTask(task)
    }

    private func observeStatus() {
        queue.async { [weak self] in
            guard let self else { return }
            let fd = self.call(["op": "watchStatus"], as: StatusWatch.self)?.fd
            DispatchQueue.main.async {
                guard !self.disconnected else {
                    if let fd, fd > 0 { close(fd) }
                    return
                }
                guard let fd, fd > 0 else { self.useTimer(); return }
                let source = DispatchSource.makeReadSource(fileDescriptor: fd, queue: .main)
                source.setCancelHandler { close(fd) }
                source.setEventHandler { [weak self] in
                    guard let self else { return }
                    var hints = [UInt8](repeating: 0, count: 1024)
                    let n = hints.withUnsafeMutableBytes { Darwin.read(fd, $0.baseAddress, $0.count) }
                    if n > 0 { self.pollStatus() }
                    else if n == 0 || (errno != EAGAIN && errno != EINTR) { self.useTimer() }
                }
                self.source = source
                source.resume()
                self.pollStatus()
            }
        }
    }

    private func useTimer() {
        source?.cancel()
        source = nil
        statusTimer?.invalidate()
        statusTimer = Timer.scheduledTimer(withTimeInterval: 2, repeats: true) { [weak self] _ in self?.pollStatus() }
        pollStatus()
    }

    deinit {
        source?.cancel()
        statusTimer?.invalidate()
    }

    private func pollStatus() {
        guard ready, !backgrounded || backgroundTask != .invalid || continuing else { return }
        guard reads.begin() else { return }
        queue.async { [weak self] in
            guard let self = self else { return }
            let status = self.call(["op": "status"], as: StatusResult.self)
            DispatchQueue.main.async {
                defer { if self.reads.finish() { self.pollStatus() } }
                guard self.ready, !self.backgrounded || self.backgroundTask != .invalid || self.continuing else { return }
                guard let status, status.error == nil else {
                    if let attempt = self.reads.retry() {
                        DispatchQueue.main.asyncAfter(deadline: .now() + .seconds(attempt)) { [weak self] in
                            if self?.reads.failures == attempt { self?.pollStatus() }
                        }
                        return
                    }
                    self.latest = nil
                    self.stopContinuation()
                    self.refreshButton()
                    self.endBackgroundTask()
                    return
                }
                self.reads.succeeded()
                self.latest = status
                #if CODDY_CONTINUED_TASKS
                if #available(iOS 26.0, *) {
                    TurnContinuation.shared.update(run: status.run ?? 0, steps: status.steps ?? 0, event: status.event)
                }
                #endif
                self.refreshButton()
                if self.backgrounded && self.lastRevision != status.revision {
                    self.notify(event: status.event, revision: status.revision)
                }
                #if CODDY_WIDGET
                if self.lastRevision != status.revision || self.lastWidgetUpdate.timeIntervalSinceNow < -300 {
                    let allowed = ["done", "error", "permission", "question", "running"]
                    let label = allowed.contains(status.event) ? status.event : (status.active ? "running" : "idle")
                    let now = Date()
                    UserDefaults(suiteName: coddyWidgetAppGroup)?.set(
                        ["state": label, "updatedAt": now.timeIntervalSince1970], forKey: "coddy.status")
                    self.lastWidgetUpdate = now
                    WidgetCenter.shared.reloadTimelines(ofKind: "CoddyStatusWidget")
                }
                #endif
                self.lastRevision = status.revision
                if self.backgrounded && status.event != "running" { self.endBackgroundTask() }
            }
        }
    }

    private func refreshButton() {
        backgroundButton.isHidden = latest?.event != "running"
        backgroundButton.setTitle(requested ? text("Stop background mode", "Выключить фоновый режим")
            : text("Background options", "Фоновый режим"), for: .normal)
    }

    func stopContinuation() {
        #if CODDY_CONTINUED_TASKS
        if #available(iOS 26.0, *) { TurnContinuation.shared.finish(success: false) }
        #endif
    }

    @objc private func backgroundOptions() {
        guard !backgrounded, presentedViewController == nil, let status = latest else { return }
        if requested { stopContinuation(); return }
        let dialog = UIAlertController(title: text("Background options", "Фоновый режим"),
            message: text("iOS can suspend Coddy. Alerts work only while the app can run.",
                          "iOS может приостановить Coddy. Уведомления приходят, пока приложение работает."), preferredStyle: .alert)
        #if CODDY_CONTINUED_TASKS
        if #available(iOS 26.0, *), let run = status.run, run > 0 {
            let limit = TurnContinuation.limit
            let epoch = optionEpoch
            dialog.message = text("Continue for up to \(limit) agent steps, including tools and context compaction. iOS may stop it sooner. Ending background mode does not cancel the turn.",
                                  "Coddy сможет продолжить работу в фоне до \(limit) шагов, включая вызовы инструментов и сжатие контекста. iOS может прервать работу раньше. Выключение режима не отменяет ход.")
            dialog.addAction(UIAlertAction(title: text("Continue in background", "Продолжить в фоне"), style: .default) { [weak self] _ in
                self?.startContinuation(run: run, epoch: epoch)
            })
        }
        #endif
        dialog.addAction(UIAlertAction(title: text("Enable alerts", "Включить уведомления"), style: .default) { [weak self] _ in
            UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound]) { granted, error in
                if !granted || error != nil {
                    DispatchQueue.main.async {
                        guard let self, !self.backgrounded else { return }
                        self.alert("Coddy", self.text("Check notification access in iOS Settings.", "Проверьте доступ к уведомлениям в настройках iOS."))
                    }
                }
            }
        })
        dialog.addAction(UIAlertAction(title: text("Cancel", "Отмена"), style: .cancel))
        present(dialog, animated: true)
    }

    #if CODDY_CONTINUED_TASKS
    @available(iOS 26.0, *)
    private func startContinuation(run: Int64, epoch: Int) {
        queue.async { [weak self] in
            guard let self else { return }
            let status = self.call(["op": "status"], as: StatusResult.self)
            DispatchQueue.main.async {
                guard self.ready, epoch == self.optionEpoch, self.viewIfLoaded?.window?.windowScene?.activationState == .foregroundActive else { return }
                guard let status, status.error == nil, status.event == "running", status.run == run,
                      self.latest?.run == run, TurnContinuation.shared.start(run: run, steps: status.steps ?? 0) else {
                    self.alert("Coddy", self.text("Background mode could not start. Keep Coddy open.", "Не удалось включить фоновый режим. Оставьте Coddy открытым."))
                    return
                }
                self.pollStatus()
            }
        }
    }
    #endif

    private func notify(event: String, revision: Int64) {
        let message: String
        switch event {
        case "done": message = "Coddy finished the task."
        case "error": message = "Coddy encountered an error."
        case "permission": message = "Coddy needs permission to continue."
        case "question": message = "Coddy has a question."
        default: return
        }
        let content = UNMutableNotificationContent()
        content.title = "Coddy"
        content.body = message
        content.sound = .default
        UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: "coddy-\(revision)", content: content, trigger: nil)) { error in
            if let error = error { NSLog("Cannot post Coddy notification: %@", error.localizedDescription) }
        }
    }

    func openImport(_ url: URL) {
        guard pendingImport == nil, !archiveOpenInFlight else {
            archiveAlert("Another ZIP is already being opened.", "Другой ZIP уже открывается.")
            return
        }
        guard canDispatchArchive else { pendingImport = url; return }
        archiveOpenInFlight = true
        stageOpenArchive(url)
    }

    #if targetEnvironment(simulator)
    // Only the smoke harness's fixed app-private fixture uses the legacy call.
    private func importSmokeFixture(completion: @escaping (Result<String, Error>) -> Void) {
        let url = URL(fileURLWithPath: rootPath).deletingLastPathComponent().appendingPathComponent("coddy-smoke-fixture.zip")
        queue.async { [weak self] in
            guard let self = self else { return }
            let access = url.startAccessingSecurityScopedResource()
            defer { if access { url.stopAccessingSecurityScopedResource() } }
            let destination = URL(fileURLWithPath: self.rootPath).appendingPathComponent("import.zip")
            let temporary = URL(fileURLWithPath: self.rootPath).appendingPathComponent("import-\(UUID().uuidString).tmp")
            defer { try? FileManager.default.removeItem(at: temporary) }
            do {
                guard url.pathExtension.lowercased() == "zip" else { throw ImportError.invalidFile }
                let input = try FileHandle(forReadingFrom: url)
                defer { try? input.close() }
                guard FileManager.default.createFile(atPath: temporary.path, contents: nil, attributes: [.posixPermissions: 0o600]) else { throw ImportError.copyFailed }
                let output = try FileHandle(forWritingTo: temporary)
                defer { try? output.close() }
                var total = 0
                while let data = try input.read(upToCount: 65536), !data.isEmpty {
                    total += data.count
                    guard total <= 20 * 1024 * 1024 else { throw ImportError.tooLarge }
                    try output.write(contentsOf: data)
                }
                try output.close()
                if FileManager.default.fileExists(atPath: destination.path) { try FileManager.default.removeItem(at: destination) }
                try FileManager.default.moveItem(at: temporary, to: destination)
                guard let result = self.call(["op": "import"], as: ImportResult.self) else { throw ImportError.copyFailed }
                guard let folder = result.folder, !folder.isEmpty, result.error == nil else {
                    throw NSError(domain: "CoddyImport", code: 1, userInfo: [NSLocalizedDescriptionKey: result.error ?? "Import failed"])
                }
                DispatchQueue.main.async {
                    completion(.success(folder))
                }
            } catch {
                DispatchQueue.main.async {
                    completion(.failure(error))
                }
            }
        }
    }

    #endif

    private enum ImportError: LocalizedError {
        case invalidFile, tooLarge, copyFailed
        var errorDescription: String? {
            switch self {
            case .invalidFile: return "Choose a ZIP file."
            case .tooLarge: return "ZIP files must be at most 20 MiB."
            case .copyFailed: return "Cannot copy or import the ZIP file."
            }
        }
    }

    private var canDispatchArchive: Bool {
        ready && archivePageReady && webView != nil && isAllowed(webView.url)
    }

    func showImportPicker() {
        guard canDispatchArchive, viewIfLoaded?.window != nil else { pendingPicker = true; return }
        pendingPicker = false
        webView.evaluateJavaScript("window.dispatchEvent(new CustomEvent('coddy:import-zip',{cancelable:true}))") { [weak self] value, error in
            if error == nil, let unhandled = value as? Bool {
                if unhandled {
                    self?.archiveAlert("ZIP import is unavailable in this Coddy build.", "Импорт ZIP недоступен в этой сборке Coddy.")
                }
            } else {
                self?.archiveDispatchFailed()
            }
        }
    }

    func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
        guard controller === exportPicker, let id = exportID else { return }
        finishExport(urls.isEmpty ? "cancelled" : "saved", id: id, picker: controller)
    }

    func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) {
        guard controller === exportPicker, let id = exportID else { return }
        finishExport("cancelled", id: id, picker: controller)
    }

    private var archiveDirectory: URL {
        URL(fileURLWithPath: rootPath, isDirectory: true).appendingPathComponent("archive-transfer", isDirectory: true)
    }

    private func stageOpenArchive(_ url: URL) {
        let id = UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
        let directory = archiveDirectory
        let destination = directory.appendingPathComponent(id + ".drop")
        archiveQueue.async { [weak self] in
            let access = url.startAccessingSecurityScopedResource()
            defer { if access { url.stopAccessingSecurityScopedResource() } }
            do {
                guard url.pathExtension.lowercased() == "zip" else { throw ImportError.invalidFile }
                try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
                let input = try FileHandle(forReadingFrom: url)
                defer { try? input.close() }
                guard FileManager.default.createFile(atPath: destination.path, contents: nil, attributes: [.posixPermissions: 0o600]) else {
                    throw ImportError.copyFailed
                }
                let output = try FileHandle(forWritingTo: destination)
                defer { try? output.close() }
                var size = 0
                while let data = try input.read(upToCount: 65536), !data.isEmpty {
                    size += data.count
                    guard size <= 20 * 1024 * 1024 else { throw ImportError.tooLarge }
                    try output.write(contentsOf: data)
                }
                try output.close()
                DispatchQueue.main.async { [weak self] in
                    let detail: [String: String] = ["id": id, "filename": url.lastPathComponent]
                    guard let self = self else {
                        try? FileManager.default.removeItem(at: destination)
                        return
                    }
                    guard self.canDispatchArchive,
                          let data = try? JSONSerialization.data(withJSONObject: detail),
                          let json = String(data: data, encoding: .utf8) else {
                        self.archiveOpenInFlight = false
                        try? FileManager.default.removeItem(at: destination)
                        self.archiveDispatchFailed()
                        return
                    }
                    self.webView.evaluateJavaScript("window.dispatchEvent(new CustomEvent('coddy:import-zip-file',{cancelable:true,detail:\(json)}))") { [weak self] value, error in
                        self?.archiveOpenInFlight = false
                        if error == nil, let unhandled = value as? Bool, !unhandled {
                            DispatchQueue.main.asyncAfter(deadline: .now() + 60) { try? FileManager.default.removeItem(at: destination) }
                        } else {
                            try? FileManager.default.removeItem(at: destination)
                            if error == nil, (value as? Bool) == true {
                                self?.archiveAlert("ZIP import is unavailable in this Coddy build.", "Импорт ZIP недоступен в этой сборке Coddy.")
                            } else {
                                self?.archiveDispatchFailed()
                            }
                        }
                    }
                }
            } catch {
                try? FileManager.default.removeItem(at: destination)
                DispatchQueue.main.async { [weak self] in
                    self?.archiveOpenInFlight = false
                    self?.archiveAlert("Could not read the ZIP. Choose a ZIP that is at most 20 MiB.", "Не удалось прочитать ZIP. Выберите ZIP размером до 20 МиБ.")
                }
            }
        }
    }

    func webView(_ view: WKWebView, runJavaScriptTextInputPanelWithPrompt prompt: String,
                 defaultText: String?, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (String?) -> Void) {
        guard view === webView, frame.isMainFrame, isAllowed(frame.request.url), isAllowed(view.url) else {
            completionHandler(nil)
            return
        }
        if prompt == "coddy:archive-cancel" {
            if let id = exportID, defaultText == id, let picker = exportPicker {
                finishExport("cancelled", id: id, picker: picker)
            }
            completionHandler("ok")
            return
        }
        guard prompt == "coddy:archive-save", !backgrounded, exportID == nil, presentedViewController == nil,
              viewIfLoaded?.window != nil, let text = defaultText, text.utf8.count <= 1024,
              let data = text.data(using: .utf8),
              let request = (try? JSONSerialization.jsonObject(with: data)) as? [String: String],
              let id = request["id"], id.range(of: "^[a-f0-9]{32}$", options: .regularExpression) != nil,
              let filename = request["filename"], filename.utf16.count <= 120, !filename.hasPrefix("."),
              filename.lowercased().hasSuffix(".zip"), !filename.contains("/"), !filename.contains("\\"),
              filename.rangeOfCharacter(from: .controlCharacters) == nil else {
            completionHandler(nil)
            return
        }
        let ready = archiveDirectory.appendingPathComponent(id + ".ready")
        let directory = archiveDirectory.appendingPathComponent(id + ".saving", isDirectory: true)
        let destination = directory.appendingPathComponent(filename)
        do {
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
            try FileManager.default.moveItem(at: ready, to: destination)
            let picker = UIDocumentPickerViewController(forExporting: [destination], asCopy: true)
            picker.delegate = self
            exportID = id
            exportDirectory = directory
            exportPicker = picker
            present(picker, animated: true)
            completionHandler("queued")
        } catch {
            try? FileManager.default.removeItem(at: directory)
            completionHandler(nil)
        }
    }

    private func finishExport(_ status: String, id: String, picker: UIDocumentPickerViewController) {
        guard exportID == id, picker === exportPicker, !exportFinishing else { return }
        exportFinishing = true
        let complete = { [weak self] in
            guard let self = self, self.exportID == id, self.exportPicker === picker else { return }
            if let directory = self.exportDirectory { try? FileManager.default.removeItem(at: directory) }
            self.exportID = nil
            self.exportDirectory = nil
            self.exportPicker = nil
            self.exportFinishing = false
            if self.webView != nil, self.isAllowed(self.webView.url) {
                self.webView.evaluateJavaScript("window.dispatchEvent(new CustomEvent('coddy:archive-save-result',{detail:{id:'\(id)',status:'\(status)'}}))")
            }
            self.showArchiveAlertIfPossible()
        }
        if picker.isBeingDismissed, let transition = picker.transitionCoordinator,
           transition.animate(alongsideTransition: nil, completion: { _ in complete() }) {
            return
        }
        if picker.presentingViewController != nil {
            picker.dismiss(animated: true, completion: complete)
        } else {
            complete()
        }
    }

    func webView(_ view: WKWebView, runJavaScriptAlertPanelWithMessage message: String,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping () -> Void) {
        completionHandler()
        guard view === webView, frame.isMainFrame, isAllowed(frame.request.url), isAllowed(view.url) else { return }
        archiveAlert(message, message)
    }

    private func archiveDispatchFailed() {
        archiveAlert("Could not open ZIP import. Try again.", "Не удалось открыть импорт ZIP. Попробуйте ещё раз.")
    }

    private func archiveAlert(_ english: String, _ russian: String) {
        pendingArchiveAlert = Locale.preferredLanguages.first?.hasPrefix("ru") == true ? russian : english
        showArchiveAlertIfPossible()
    }

    private func showArchiveAlertIfPossible() {
        guard let message = pendingArchiveAlert, !backgrounded, viewIfLoaded?.window != nil,
              presentedViewController == nil else { return }
        pendingArchiveAlert = nil
        alert("ZIP", message)
    }

    private func alert(_ title: String, _ message: String) {
        let alert = UIAlertController(title: title, message: message, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "OK", style: .default))
        present(alert, animated: true)
    }

    private func configure(_ result: StartResult?) {
        guard !disconnected else { return }
        guard let result = result, result.error?.isEmpty != false,
              let rawURL = result.url, let url = URL(string: rawURL),
              url.scheme == "http", url.host == "127.0.0.1", let port = url.port, (1...65535).contains(port),
              url.user == nil, url.password == nil, url.path == "/", url.query == nil, url.fragment == nil,
              let token = result.token, token.range(of: "^[0-9a-f]{64}$", options: .regularExpression) != nil else {
            showFailure("Cannot start Coddy")
            return
        }
        origin = url
        ready = true
        #if CODDY_CONTINUED_TASKS
        if #available(iOS 26.0, *) {
            TurnContinuation.shared.onChange = { [weak self] in
                self?.refreshButton()
                if self?.continuing == true {
                    self?.endBackgroundTask()
                    self?.pollStatus()
                }
            }
        }
        #endif
        if backgrounded { prepareForBackground() }
        observeStatus()
        // The second rule only unblocks the exact local endpoint, including its websocket transport.
        let rules = """
        [{"trigger":{"url-filter":".*"},"action":{"type":"block"}},
         {"trigger":{"url-filter":"^http://127[.]0[.]0[.]1:\(port)/"},"action":{"type":"ignore-previous-rules"}},
         {"trigger":{"url-filter":"^ws://127[.]0[.]0[.]1:\(port)/"},"action":{"type":"ignore-previous-rules"}}]
        """
        WKContentRuleListStore.default().compileContentRuleList(forIdentifier: "coddy-loopback", encodedContentRuleList: rules) { [weak self] list, error in
            guard let self = self else { return }
            guard let list = list, error == nil else { self.showFailure("Cannot configure network policy"); return }
            let controller = WKUserContentController()
            controller.add(list)
            let config = WKWebViewConfiguration()
            config.userContentController = controller
            config.preferences.javaScriptCanOpenWindowsAutomatically = true
            config.websiteDataStore = .nonPersistent()
            guard let cookie = HTTPCookie(properties: [.name: "coddy_mobile", .value: token, .domain: "127.0.0.1", .path: "/", .version: 0, .init("HttpOnly"): "TRUE", .init("SameSite"): "Strict"]), cookie.isHTTPOnly else {
                self.showFailure("Cannot create session cookie")
                return
            }
            self.webView = WKWebView(frame: self.view.bounds, configuration: config)
            self.webView.translatesAutoresizingMaskIntoConstraints = false
            self.webView.scrollView.contentInsetAdjustmentBehavior = .never
            self.webView.isOpaque = false
            self.webView.navigationDelegate = self
            self.webView.uiDelegate = self
            self.backgroundButton.addTarget(self, action: #selector(self.backgroundOptions), for: .touchUpInside)
            self.backgroundButton.configuration = .plain()
            self.backgroundButton.configuration?.buttonSize = .large
            self.refreshButton()
            let column = UIStackView(arrangedSubviews: [self.backgroundButton, self.webView])
            column.axis = .vertical
            column.translatesAutoresizingMaskIntoConstraints = false
            self.view.addSubview(column)
            self.view.keyboardLayoutGuide.usesBottomSafeArea = true
            NSLayoutConstraint.activate([
                column.topAnchor.constraint(equalTo: self.view.safeAreaLayoutGuide.topAnchor),
                column.leadingAnchor.constraint(equalTo: self.view.safeAreaLayoutGuide.leadingAnchor),
                column.trailingAnchor.constraint(equalTo: self.view.safeAreaLayoutGuide.trailingAnchor),
                column.bottomAnchor.constraint(equalTo: self.view.keyboardLayoutGuide.topAnchor)
            ])
            config.websiteDataStore.httpCookieStore.setCookie(cookie) { [weak self] in self?.loadHome() }
        }
    }

    private func loadHome() {
        guard let origin = origin, var components = URLComponents(url: origin, resolvingAgainstBaseURL: false) else { return }
        components.queryItems = [URLQueryItem(name: "lang", value: Locale.preferredLanguages.first?.lowercased().hasPrefix("ru") == true ? "ru" : "en")]
        webView.load(URLRequest(url: components.url!))
    }

    private func isAllowed(_ url: URL?) -> Bool {
        guard let url = url, let origin = origin else { return false }
        return url.scheme == "http" && url.host == "127.0.0.1" && url.port == origin.port && url.user == nil && url.password == nil
    }

    private func externalURL(_ url: URL?) -> URL? {
        guard let url = url, let parts = URLComponents(url: url, resolvingAgainstBaseURL: false),
              parts.scheme?.lowercased() == "https", let host = parts.host?.lowercased(),
              parts.user == nil, parts.password == nil, parts.port.map({ (1...65535).contains($0) }) ?? true else { return nil }
        let normalized = host.hasSuffix(".") ? String(host.dropLast()) : host
        guard normalized.contains("."), !normalized.hasSuffix(".localhost"), !normalized.hasSuffix(".local"),
              normalized.range(of: "^[0-9.]+$", options: .regularExpression) == nil else { return nil }
        return url
    }

    private func openExternal(_ url: URL, gesture: Bool) {
        let open = { UIApplication.shared.open(url, options: [:]) { success in
            if !success { self.alert("Cannot open browser", "No browser is available to open this link.") }
        } }
        if gesture { open(); return }
        guard presentedViewController == nil else { return }
        let confirmation = UIAlertController(title: nil, message: "Open this link in your browser?\n\n\(url.absoluteString)", preferredStyle: .alert)
        confirmation.addAction(UIAlertAction(title: "Cancel", style: .cancel))
        confirmation.addAction(UIAlertAction(title: "Open", style: .default) { _ in open() })
        present(confirmation, animated: true)
    }

    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) { loadHome() }

    func webView(_ webView: WKWebView, decidePolicyFor navigationAction: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        guard let origin = origin else { decisionHandler(.cancel); return }
        let frameOrigin = navigationAction.sourceFrame.securityOrigin
        if navigationAction.navigationType == .linkActivated, navigationAction.request.httpMethod == "GET",
           navigationAction.sourceFrame.isMainFrame,
           navigationAction.targetFrame?.isMainFrame == true,
           frameOrigin.protocol == "http", frameOrigin.host == "127.0.0.1", frameOrigin.port == origin.port,
           let url = navigationAction.request.url, isAllowed(url),
           let parts = URLComponents(url: url, resolvingAgainstBaseURL: false),
           parts.percentEncodedPath == "/coddy/mobile/open-report", parts.percentEncodedQuery == nil, parts.percentEncodedFragment == nil {
            decisionHandler(.cancel)
            if presentedViewController == nil { present(ReportViewController(), animated: true) }
            return
        }
        if navigationAction.targetFrame == nil, navigationAction.sourceFrame.isMainFrame,
           frameOrigin.protocol == "http", frameOrigin.host == "127.0.0.1", frameOrigin.port == origin.port,
           navigationAction.request.httpMethod == "GET",
           (navigationAction.request.url == nil || navigationAction.request.url?.absoluteString == "about:blank" || externalURL(navigationAction.request.url) != nil) {
            decisionHandler(.allow)
            return
        }
        if navigationAction.sourceFrame.isMainFrame, navigationAction.targetFrame?.isMainFrame == true,
           frameOrigin.protocol == "http", frameOrigin.host == "127.0.0.1", frameOrigin.port == origin.port,
           navigationAction.request.httpMethod == "GET", let url = externalURL(navigationAction.request.url) {
            decisionHandler(.cancel)
            openExternal(url, gesture: navigationAction.navigationType == .linkActivated)
            return
        }
        decisionHandler(navigationAction.targetFrame != nil && isAllowed(navigationAction.request.url) ? .allow : .cancel)
    }

    func webView(_ webView: WKWebView, decidePolicyFor navigationResponse: WKNavigationResponse, decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void) {
        decisionHandler(isAllowed(navigationResponse.response.url) ? .allow : .cancel)
    }

    func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration, for navigationAction: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        let source = navigationAction.sourceFrame.securityOrigin
        guard let origin = origin, webView === self.webView, navigationAction.sourceFrame.isMainFrame,
              source.protocol == "http", source.host == "127.0.0.1", source.port == origin.port,
              navigationAction.request.httpMethod == "GET", popup == nil else { return nil }
        let gesture = navigationAction.navigationType == .linkActivated
        if let url = externalURL(navigationAction.request.url) {
            openExternal(url, gesture: gesture)
            return nil
        }
        guard navigationAction.request.url == nil || navigationAction.request.url?.absoluteString == "about:blank" else { return nil }
        let delegate = PopupDelegate { [weak self] url in
            guard let self = self else { return }
            self.popup = nil
            self.popupDelegate = nil
            if let url = self.externalURL(url) { self.openExternal(url, gesture: gesture) }
        }
        let popup = WKWebView(frame: .zero, configuration: configuration)
        popup.navigationDelegate = delegate
        self.popupDelegate = delegate
        self.popup = popup
        DispatchQueue.main.asyncAfter(deadline: .now() + 15) { [weak self, weak popup] in
            if let self = self, let popup = popup, self.popup === popup {
                self.popup = nil
                self.popupDelegate = nil
            }
        }
        return popup
    }

    func webView(_ webView: WKWebView, didStartProvisionalNavigation navigation: WKNavigation!) {
        archivePageReady = false
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        archivePageReady = isAllowed(webView.url)
        if archivePageReady {
            if let url = pendingImport {
                pendingImport = nil
                openImport(url)
            }
            if pendingPicker { showImportPicker() }
        }
        #if targetEnvironment(simulator)
        if ProcessInfo.processInfo.arguments.contains("--coddy-smoke"), smokeTimer == nil {
            smokeTimer = Timer.scheduledTimer(withTimeInterval: 1, repeats: true) { [weak self] _ in self?.smokeStep() }
        }
        #endif
    }

    #if targetEnvironment(simulator)
    private func smokeStep() {
        guard !smokeInFlight, smokePhase < 3 else { return }
        smokeInFlight = true
        let script: String
        switch smokePhase {
        case 0:
            script = """
            (() => {
              const screen = document.querySelector('.mobile-consent');
              const allow = screen?.querySelector('button.allow');
              if (!allow || allow.disabled || document.querySelector('[data-testid="provider-picker-dialog"]')) return false;
              return !!screen.querySelector('h1') && !!screen.querySelector('.policy-link');
            })()
            """
        case 1:
            script = """
            (() => {
              const allow = document.querySelector('.mobile-consent button.allow:not(:disabled)');
              if (!allow) return false;
              allow.click();
              return true;
            })()
            """
        default:
            script = """
            (() => {
              const picker = document.querySelector('[data-testid="provider-picker-dialog"]');
              const cards = picker?.querySelectorAll('[data-testid^="provider-card-"]');
              const secrets = picker?.querySelectorAll('input[type="password"], [data-testid="provider-api-key"]');
              return !!picker && !!cards && cards.length > 0 && [...(secrets || [])].every(input => !input.value);
            })()
            """
        }
        webView.evaluateJavaScript(script) { [weak self] value, _ in
            guard let self = self else { return }
            self.smokeInFlight = false
            guard value as? Bool == true else { return }
            self.smokePhase += 1
            if self.smokePhase == 3 {
                self.smokeTimer?.invalidate()
                self.smokeTimer = nil
                self.importSmokeFixture { result in
                    do {
                        let folder = try result.get()
                        let imported = URL(fileURLWithPath: self.rootPath).appendingPathComponent("project").appendingPathComponent(folder).appendingPathComponent("smoke.txt")
                        guard try String(contentsOf: imported, encoding: .utf8) == "Coddy offline import smoke\n" else { throw ImportError.copyFailed }
                        try "ok\n".write(toFile: self.rootPath + "/ios-smoke-result", atomically: true, encoding: .utf8)
                    } catch {
                        NSLog("Smoke import failed: %@", error.localizedDescription)
                    }
                }
            }
        }
    }
    #endif
}

private final class PopupDelegate: NSObject, WKNavigationDelegate {
    private let finish: (URL?) -> Void
    init(finish: @escaping (URL?) -> Void) { self.finish = finish }

    func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        if action.request.url?.absoluteString == "about:blank" {
            decisionHandler(.allow)
        } else {
            decisionHandler(.cancel)
            finish(action.targetFrame?.isMainFrame == true && action.request.httpMethod == "GET" ? action.request.url : nil)
        }
    }
    func webView(_ webView: WKWebView, decidePolicyFor response: WKNavigationResponse, decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void) {
        decisionHandler(response.response.url?.absoluteString == "about:blank" ? .allow : .cancel)
    }
}

private final class ReportViewController: UIViewController, WKNavigationDelegate, WKUIDelegate {
    private let reportURL = URL(string: "https://github.com/coddy-project/coddy-mobile/issues/new")!
    private var webView: WKWebView?
    private let errorLabel = UILabel()
    private var backButton: UIBarButtonItem!
    private var retryButton: UIBarButtonItem!
    private var rulesReady = false
    private var isRussian: Bool { Locale.preferredLanguages.first?.lowercased().hasPrefix("ru") == true }
    private func text(_ english: String, _ russian: String) -> String { isRussian ? russian : english }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        let bar = UIToolbar()
        bar.translatesAutoresizingMaskIntoConstraints = false
        backButton = UIBarButtonItem(title: text("Back", "Назад"), style: .plain, target: self, action: #selector(goBack))
        retryButton = UIBarButtonItem(title: text("Retry", "Повторить"), style: .plain, target: self, action: #selector(retry))
        let close = UIBarButtonItem(title: text("Close", "Закрыть"), style: .plain, target: self, action: #selector(closeReport))
        bar.items = [close, UIBarButtonItem(barButtonSystemItem: .flexibleSpace, target: nil, action: nil), backButton, retryButton]
        view.addSubview(bar)
        errorLabel.text = text("Could not load GitHub. Check your connection and try again.", "Не удалось загрузить GitHub. Проверьте подключение и повторите попытку.")
        errorLabel.numberOfLines = 0
        errorLabel.textAlignment = .center
        errorLabel.isHidden = true
        errorLabel.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(errorLabel)
        NSLayoutConstraint.activate([
            bar.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor),
            bar.leadingAnchor.constraint(equalTo: view.leadingAnchor), bar.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            errorLabel.centerXAnchor.constraint(equalTo: view.centerXAnchor), errorLabel.centerYAnchor.constraint(equalTo: view.centerYAnchor),
            errorLabel.leadingAnchor.constraint(greaterThanOrEqualTo: view.leadingAnchor, constant: 24),
            errorLabel.trailingAnchor.constraint(lessThanOrEqualTo: view.trailingAnchor, constant: -24)
        ])
        backButton.isEnabled = false
        configure(bar: bar)
    }

    private func configure(bar: UIToolbar) {
        let rules = """
        [{"trigger":{"url-filter":".*"},"action":{"type":"block"}},
         {"trigger":{"url-filter":"^https://github[.]com/"},"action":{"type":"ignore-previous-rules"}},
         {"trigger":{"url-filter":"^https://github[.]githubassets[.]com/"},"action":{"type":"ignore-previous-rules"}},
         {"trigger":{"url-filter":"^https://avatars[.]githubusercontent[.]com/"},"action":{"type":"ignore-previous-rules"}},
         {"trigger":{"url-filter":"^https://user-images[.]githubusercontent[.]com/"},"action":{"type":"ignore-previous-rules"}}]
        """
        retryButton.isEnabled = false
        WKContentRuleListStore.default().compileContentRuleList(forIdentifier: "coddy-report", encodedContentRuleList: rules) { [weak self] list, error in
            guard let self = self else { return }
            self.retryButton.isEnabled = true
            guard let list = list, error == nil else { self.showError(); return }
            let controller = WKUserContentController()
            controller.add(list)
            let config = WKWebViewConfiguration()
            config.websiteDataStore = .nonPersistent()
            config.userContentController = controller
            let webView = WKWebView(frame: .zero, configuration: config)
            webView.navigationDelegate = self
            webView.uiDelegate = self
            webView.translatesAutoresizingMaskIntoConstraints = false
            self.view.insertSubview(webView, belowSubview: self.errorLabel)
            NSLayoutConstraint.activate([
                webView.topAnchor.constraint(equalTo: bar.bottomAnchor), webView.bottomAnchor.constraint(equalTo: self.view.safeAreaLayoutGuide.bottomAnchor),
                webView.leadingAnchor.constraint(equalTo: self.view.leadingAnchor), webView.trailingAnchor.constraint(equalTo: self.view.trailingAnchor)
            ])
            self.webView = webView
            self.rulesReady = true
            self.retry()
        }
    }

    private func allowed(_ url: URL?) -> Bool {
        guard let url = url else { return false }
        return url.scheme == "https" && url.host == "github.com" && (url.port == nil || url.port == 443) && url.user == nil && url.password == nil
    }

    @objc private func closeReport() { dismiss(animated: true) }
    @objc private func goBack() { if webView?.canGoBack == true { errorLabel.isHidden = true; webView?.goBack() } }
    @objc private func retry() {
        errorLabel.isHidden = true
        if !rulesReady {
            guard let bar = view.subviews.compactMap({ $0 as? UIToolbar }).first else { showError(); return }
            configure(bar: bar)
        } else {
            // Never replay a GitHub form POST after a network error.
            webView?.isHidden = false
            webView?.load(URLRequest(url: reportURL))
        }
    }
    private func showError() {
        webView?.isHidden = true
        backButton.isEnabled = false
        errorLabel.isHidden = false
    }

    func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        decisionHandler(action.targetFrame?.isMainFrame == true && !action.shouldPerformDownload && allowed(action.request.url) ? .allow : .cancel)
    }
    func webView(_ webView: WKWebView, decidePolicyFor response: WKNavigationResponse, decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void) {
        let disposition = (response.response as? HTTPURLResponse)?.value(forHTTPHeaderField: "Content-Disposition")?.lowercased() ?? ""
        if response.isForMainFrame, let http = response.response as? HTTPURLResponse, http.statusCode >= 400 {
            decisionHandler(.cancel)
            showError()
            return
        }
        decisionHandler(response.isForMainFrame && response.canShowMIMEType && !disposition.contains("attachment") && allowed(response.response.url) ? .allow : .cancel)
    }
    func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration, for navigationAction: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? { nil }
    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) { errorLabel.isHidden = true; backButton.isEnabled = webView.canGoBack }
    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) { if (error as NSError).code != NSURLErrorCancelled { showError() } }
    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) { if (error as NSError).code != NSURLErrorCancelled { showError() } }
    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) { showError() }
}

@main
final class AppDelegate: UIResponder, UIApplicationDelegate {
    func application(_ application: UIApplication, configurationForConnecting session: UISceneSession,
                     options: UIScene.ConnectionOptions) -> UISceneConfiguration {
        let config = UISceneConfiguration(name: nil, sessionRole: session.role)
        config.delegateClass = SceneDelegate.self
        return config
    }
}

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?
    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options: UIScene.ConnectionOptions) {
        guard let scene = scene as? UIWindowScene else { return }
        let window = UIWindow(windowScene: scene)
        window.rootViewController = Host()
        window.makeKeyAndVisible()
        self.window = window
        let host = window.rootViewController as! Host
        options.urlContexts.forEach { host.openImport($0.url) }
        if options.shortcutItem != nil { host.showImportPicker() }
    }

    func scene(_ scene: UIScene, openURLContexts URLContexts: Set<UIOpenURLContext>) {
        guard let host = window?.rootViewController as? Host else { return }
        URLContexts.forEach { host.openImport($0.url) }
    }

    func windowScene(_ windowScene: UIWindowScene, performActionFor shortcutItem: UIApplicationShortcutItem,
                     completionHandler: @escaping (Bool) -> Void) {
        guard shortcutItem.type == "dev.coddy.mobile.import", let host = window?.rootViewController as? Host else { completionHandler(false); return }
        host.showImportPicker()
        completionHandler(true)
    }

    func sceneWillResignActive(_ scene: UIScene) { (window?.rootViewController as? Host)?.prepareForBackground() }
    func sceneDidBecomeActive(_ scene: UIScene) { (window?.rootViewController as? Host)?.enterForeground() }
    func sceneDidDisconnect(_ scene: UIScene) { (window?.rootViewController as? Host)?.disconnect() }
    func sceneDidEnterBackground(_ scene: UIScene) { (window?.rootViewController as? Host)?.enterBackground() }
}
