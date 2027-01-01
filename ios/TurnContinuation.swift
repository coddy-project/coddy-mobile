import Foundation
#if CODDY_CONTINUED_TASKS
import BackgroundTasks
#endif

// Keep one in-flight bridge call and remember a wake that overlapped the read.
struct StatusReads {
    private var reading = false
    private var queued = false
    private(set) var failures = 0

    mutating func begin() -> Bool {
        if reading { queued = true; return false }
        reading = true
        return true
    }

    mutating func finish() -> Bool {
        reading = false
        defer { queued = false }
        return queued
    }

    mutating func retry() -> Int? {
        guard failures < 2 else { return nil }
        failures += 1
        return failures
    }

    mutating func succeeded() { failures = 0 }
}

#if CODDY_CONTINUED_TASKS || TEST_TASKS
@available(iOS 26.0, *)
@MainActor final class TurnContinuation {
    static let shared = TurnContinuation()
    // The bar measures the explicitly requested allowance, not a prediction of turn length.
    static let limit: Int64 = 20
    private var pending: String?
    private var task: BGContinuedProcessingTask?
    private var run: Int64 = 0
    private var baseline: Int64 = 0
    private var completed: Int64 = 0
    var requested: Bool { run != 0 }
    var active: Bool { task != nil }
    var onChange: (() -> Void)?

    func start(run: Int64, steps: Int64) -> Bool {
        guard !requested, run > 0, steps >= 0 else { return false }
        // Each request has a concrete suffix under the permitted wildcard. A
        // delivery racing cancellation must not inherit the next request.
        let identifier = (Bundle.main.bundleIdentifier ?? "dev.coddy.mobile") + ".turn." + UUID().uuidString
        let registered = BGTaskScheduler.shared.register(forTaskWithIdentifier: identifier, using: .main) { [weak self] task in
            MainActor.assumeIsolated {
                guard let self, self.pending == identifier, let job = task as? BGContinuedProcessingTask else {
                    task.setTaskCompleted(success: false)
                    return
                }
                self.accept(job)
            }
        }
        guard registered else { return false }
        self.run = run
        baseline = steps
        completed = 0
        pending = identifier
        let request = BGContinuedProcessingTaskRequest(identifier: identifier, title: "Coddy", subtitle: subtitle)
        request.strategy = .fail
        do {
            try BGTaskScheduler.shared.submit(request)
            onChange?()
            return true
        } catch {
            pending = nil
            finish(success: false)
            return false
        }
    }

    private func accept(_ job: BGContinuedProcessingTask) {
        pending = nil
        task = job
        job.expirationHandler = { [weak self, weak job] in
            DispatchQueue.main.async {
                guard let self, let job, self.task === job else { return }
                self.finish(success: false)
            }
        }
        job.progress.totalUnitCount = Self.limit
        report()
        onChange?()
    }

    func update(run: Int64, steps: Int64, event: String) {
        guard requested else { return }
        guard run == self.run, event == "running" else {
            finish(success: event == "done")
            return
        }
        guard steps >= baseline, steps - baseline > completed else { return }
        completed = min(steps - baseline, Self.limit)
        report()
        if completed == Self.limit { finish(success: true) }
    }

    private var subtitle: String {
        let label = Locale.preferredLanguages.first?.hasPrefix("ru") == true ? "Шаги в фоне" : "Background steps"
        return "\(label): \(completed)/\(Self.limit)"
    }

    private func report() {
        task?.progress.completedUnitCount = completed
        task?.updateTitle("Coddy", subtitle: subtitle)
    }

    func finish(success: Bool) {
        guard requested else { return }
        run = 0
        if let identifier = pending {
            pending = nil
            BGTaskScheduler.shared.cancel(taskRequestWithIdentifier: identifier)
        }
        let previous = task
        task = nil
        previous?.expirationHandler = nil
        previous?.setTaskCompleted(success: success)
        onChange?()
    }
}
#endif
