import Foundation
import SwiftUI
import WidgetKit

// coddyWidgetAppGroup is provided by GeneratedWidgetConfig.swift, which
// build.sh writes from CODDY_WIDGET_GROUP into both the app and this appex.
private let sharedKey = "coddy.status"
private let widgetKind = "CoddyStatusWidget"
private let staleAfter: TimeInterval = 15 * 60

// Only whitelisted words ever enter the shared store; anything else the
// host reports maps to idle or running, so raw events cannot leak through.
enum CoddyWidgetState: String {
    case idle, running, done, error, permission, question, unknown

    var title: String {
        switch self {
        case .idle: return "Idle"
        case .running: return "Working"
        case .done: return "Done"
        case .error: return "Error"
        case .permission: return "Needs permission"
        case .question: return "Has a question"
        case .unknown: return "No data"
        }
    }

    var symbol: String {
        switch self {
        case .idle: return "moon.zzz.fill"
        case .running: return "arrow.triangle.2.circlepath"
        case .done: return "checkmark.circle.fill"
        case .error: return "exclamationmark.triangle.fill"
        case .permission: return "hand.raised.fill"
        case .question: return "questionmark.circle.fill"
        case .unknown: return "questionmark.app.dashed"
        }
    }

    var tint: Color {
        switch self {
        case .idle: return .secondary
        case .running: return .accentColor
        case .done: return .green
        case .error: return .red
        case .permission: return .orange
        case .question: return .purple
        case .unknown: return .secondary
        }
    }
}

struct StatusEntry: TimelineEntry {
    let date: Date
    let state: CoddyWidgetState
    let updatedAt: Date?
    let stale: Bool
}

struct Provider: TimelineProvider {
    func placeholder(in context: Context) -> StatusEntry {
        StatusEntry(date: Date(), state: .idle, updatedAt: Date(), stale: false)
    }

    func getSnapshot(in context: Context, completion: @escaping (StatusEntry) -> Void) {
        completion(read())
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<StatusEntry>) -> Void) {
        let entry = read()
        // Re-render once the entry ages out so a dead host is never shown as fresh.
        // The app also reloads the timeline on each status change.
        let refresh = entry.date.addingTimeInterval(staleAfter)
        completion(Timeline(entries: [entry], policy: .after(refresh)))
    }

    private func read() -> StatusEntry {
        let now = Date()
        guard let defaults = UserDefaults(suiteName: coddyWidgetAppGroup),
              let raw = defaults.dictionary(forKey: sharedKey),
              let state = CoddyWidgetState(rawValue: raw["state"] as? String ?? ""),
              let stamp = raw["updatedAt"] as? TimeInterval,
              stamp > 0, stamp <= now.timeIntervalSince1970 + 300 else {
            return StatusEntry(date: now, state: .unknown, updatedAt: nil, stale: true)
        }
        let updatedAt = Date(timeIntervalSince1970: stamp)
        return StatusEntry(date: now, state: state, updatedAt: updatedAt,
                           stale: now.timeIntervalSince(updatedAt) > staleAfter)
    }
}

struct StatusWidgetView: View {
    let entry: StatusEntry

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                Image(systemName: entry.state.symbol)
                    .foregroundStyle(entry.state.tint)
                Text("Coddy")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                Spacer(minLength: 0)
                if entry.stale {
                    Image(systemName: "clock.badge.exclamationmark")
                        .font(.caption2)
                        .foregroundStyle(.orange)
                }
            }
            Spacer(minLength: 2)
            Text(entry.state.title)
                .font(.headline)
                .foregroundStyle(entry.state == .unknown ? .secondary : .primary)
            if let updatedAt = entry.updatedAt {
                (Text("Updated ") + Text(updatedAt, style: .relative))
                    .font(.caption2)
                    .foregroundStyle(entry.stale ? .orange : .secondary)
            } else {
                Text("Open Coddy on the device")
                    .font(.caption2)
                    .foregroundStyle(.secondary)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}

@main
struct CoddyStatusWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: widgetKind, provider: Provider()) { entry in
            StatusWidgetView(entry: entry)
                .containerBackground(.fill.tertiary, for: .widget)
        }
        .configurationDisplayName("Coddy Status")
        .description("Shows whether Coddy is working, waiting for input or done.")
        .supportedFamilies([.systemSmall, .systemMedium])
    }
}
