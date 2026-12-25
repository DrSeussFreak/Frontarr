import SwiftUI

/// How a Refresh Frontarr stands, as the server tells it.
struct FreshState: Decodable {
    struct Job: Decodable { let name: String; let state: String? }
    struct BT: Decodable { let state: String; let message: String?; let already: Bool?; let jobs: [Job]? }
    var running = false
    var finished: Double = 0
    var step: String?
    var done: Int?
    var total: Int?
    var titles = 0
    var added = 0
    var removed = 0
    var error: String?
    var backtrackarr: BT?

    /// In lines: the same words as the web and Android.
    func lines(now: Double = Date.now.timeIntervalSince1970) -> [String] {
        if running { return [(step?.isEmpty == false ? step! : "Starting") + ((total ?? 0) > 0 ? " (\(done ?? 0) of \(total ?? 0))" : "") + "…"] }
        if finished == 0 { return ["Not refreshed from here yet."] }
        var out = ["Last refreshed \(Self.ago(finished, now))."]
        if let error, !error.isEmpty { out.append("Reading Plex stopped: " + error) }
        else { out.append(Self.plural(titles, "title") + " in your copy. " + (added > 0 || removed > 0 ? "\(added) new, \(removed) gone." : "Nothing was added or removed.")) }
        if let bt = backtrackarr {
            switch bt.state {
            case "running":
                let named = (bt.jobs ?? []).map { ($0.name + " " + ($0.state ?? "")).trimmingCharacters(in: .whitespaces) }.joined(separator: ", ")
                out.append((bt.already == true ? "BackTrackarr was already refreshing" : "BackTrackarr is reading") + (named.isEmpty ? "" : ": " + named) + "…")
            case "done": out.append("BackTrackarr is up to date.")
            default: out.append(bt.message ?? "")
            }
        }
        return out
    }
    /// Seconds to wait before asking again; 0 when there is nothing to wait for.
    var wait: Double { running ? 1 : backtrackarr?.state == "running" ? 5 : 0 }

    static func plural(_ n: Int, _ one: String) -> String { "\(n) \(one)\(n == 1 ? "" : "s")" }
    static func ago(_ t: Double, _ now: Double) -> String {
        let s = max(0, now - t)
        if s < 90 { return "just now" }
        if s < 3600 { return "\(Int((s / 60).rounded())) minutes ago" }
        if s < 86400 * 2 { return plural(Int((s / 3600).rounded()), "hour") + " ago" }
        return plural(Int((s / 86400).rounded()), "day") + " ago"
    }
}

/// Refresh Frontarr: the server reads this person's copy from Plex again and, for the owner, asks
/// BackTrackarr to do the same. Plex is asked to scan nothing: that is "Scan Plex libraries".
struct RefreshFrontarr: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    struct Answer: Decodable { let state: FreshState }
    @State private var state: FreshState?
    @State private var note = ""
    @State private var tick = 0

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Refresh Frontarr").font(.title2.bold())
            Text("Reads Plex again, so every screen shows how things are now. Nothing is scanned: to have Plex look for new files, use “Scan Plex libraries”.")
                .font(.caption).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            if let state { ForEach(state.lines(), id: \.self) { Text($0).fixedSize(horizontal: false, vertical: true) } }
            else if note.isEmpty { ProgressView() }
            if !note.isEmpty { Text(note).foregroundStyle(.red) }
            HStack {
                Button("Close") { dismiss() }
                Spacer()
                Button("Refresh now") { Task { await go() } }.keyboardShortcut(.defaultAction).disabled(state == nil || state?.running == true)
            }
        }
        .padding(24).frame(width: 420)
        .task(id: tick) {
            do {
                let a: Answer = try await model.get("fresh")
                state = a.state; note = ""
                if a.state.wait > 0 {
                    try await Task.sleep(for: .seconds(a.state.wait))
                    tick += 1
                }
            } catch is CancellationError {} catch { note = error.localizedDescription }
        }
    }

    private func go() async {
        do {
            let a: Answer = try await model.post("fresh", [String: String]())
            state = a.state; note = ""; tick += 1
        } catch { note = error.localizedDescription }
    }
}

/// The way in from Settings.
struct FreshButton: View {
    @State private var open = false
    var body: some View { Button("Refresh Frontarr") { open = true }.sheet(isPresented: $open) { RefreshFrontarr() } }
}
