import Foundation

class BGTask {
    var expirationHandler: (() -> Void)?
    var results: [Bool] = []
    func setTaskCompleted(success: Bool) { results.append(success) }
}
final class BGContinuedProcessingTask: BGTask {
    let progress = Progress(totalUnitCount: -1)
    func updateTitle(_ title: String, subtitle: String) {}
}
final class BGContinuedProcessingTaskRequest {
    enum Strategy { case fail, queue }
    var strategy = Strategy.queue
    let identifier: String
    init(identifier: String, title: String, subtitle: String) { self.identifier = identifier }
}
@MainActor final class BGTaskScheduler {
    static let shared = BGTaskScheduler()
    var deliver: ((BGTask) -> Void)?
    var registered: Set<String> = []
    var cancelled: [String] = []
    var deny = false
    var acceptRegistration = true
    func register(forTaskWithIdentifier id: String, using queue: DispatchQueue?, launchHandler: @escaping (BGTask) -> Void) -> Bool {
        precondition(registered.insert(id).inserted && queue != nil)
        dispatchPrecondition(condition: .onQueue(queue!))
        deliver = launchHandler
        return acceptRegistration
    }
    func submit(_ request: BGContinuedProcessingTaskRequest) throws {
        precondition(registered.contains(request.identifier) && request.strategy == .fail)
        if deny { throw CancellationError() }
    }
    func cancel(taskRequestWithIdentifier id: String) { cancelled.append(id) }
}

@main struct TurnTests {
    @MainActor static func main() async {
        var reads = StatusReads()
        precondition(reads.begin() && !reads.begin() && !reads.begin())
        precondition(reads.finish() && reads.begin() && !reads.finish())
        precondition(reads.retry() == 1 && reads.retry() == 2 && reads.retry() == nil)
        reads.succeeded()
        precondition(reads.retry() == 1)
        let scheduler = BGTaskScheduler.shared
        let job = TurnContinuation()
        func start(_ run: Int64 = 7) -> Bool { job.start(run: run, steps: 4) }
        func deliver() -> BGContinuedProcessingTask {
            let task = BGContinuedProcessingTask()
            scheduler.deliver!(task)
            return task
        }
        precondition(!start(0))
        scheduler.acceptRegistration = false
        precondition(!start() && !job.requested)
        scheduler.acceptRegistration = true
        scheduler.deny = true
        precondition(!start() && !job.requested)
        scheduler.deny = false
        precondition(start() && job.requested && !job.active && !start())
        let first = deliver()
        precondition(job.active && first.progress.completedUnitCount == 0)
        job.update(run: 7, steps: 6, event: "running")
        precondition(first.progress.completedUnitCount == 2)
        job.update(run: 7, steps: 5, event: "running")
        precondition(first.progress.completedUnitCount == 2)
        job.update(run: 0, steps: 0, event: "permission")
        precondition(!job.requested && first.results == [false])
        precondition(start())
        let lateDelivery = scheduler.deliver!
        job.update(run: 9, steps: 0, event: "running")
        precondition(scheduler.cancelled.count == 1 && start(), "Stopping a pending job must allow immediate restart")
        let late = BGContinuedProcessingTask()
        lateDelivery(late)
        precondition(late.results == [false] && job.requested && !job.active)
        let next = deliver()
        let expire = next.expirationHandler!
        await withCheckedContinuation { completion in
            job.onChange = { completion.resume() }
            expire()
        }
        job.onChange = nil
        precondition(next.results == [false] && !job.requested)
        precondition(start(9))
        let last = deliver()
        expire()
        await withCheckedContinuation { completion in DispatchQueue.main.async { completion.resume() } }
        precondition(last.results.isEmpty && job.active)
        job.update(run: 0, steps: 0, event: "done")
        precondition(last.results == [true] && !job.active)
        precondition(start())
        let bounded = deliver()
        job.update(run: 7, steps: 4 + TurnContinuation.limit, event: "running")
        precondition(bounded.results == [true] && !job.active)
    }
}
