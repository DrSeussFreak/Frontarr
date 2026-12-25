import SwiftUI

/// Everything happening on the server, for the owner: who is playing what,
/// what Plex and Frontarr are working on, and a history that can be searched.
struct ActivityInfo: Codable {
    struct Stream: Codable, Identifiable, Hashable {
        var id, who, title, type, thumb, device, app, state, mode, why, quality: String
        var show: String?; var season, episode: Int?
        var home: Bool; var mbps, offset, duration: Double
        var name: String { show.map { $0 + ": " + title } ?? title }
    }
    struct Job: Codable, Hashable { var title, subtitle: String; var progress: Int }
    struct Download: Codable, Hashable { var app, title: String; var status, left: String?; var done: Double? }
    struct Copy: Codable { var running: Bool; var step, who: String; var done, total: Int }
    struct Note: Codable, Hashable { var at: Double; var kind, who, what: String; var ok: Bool }
    var streams: [Stream]; var problem: String; var tasks: [Job]; var recording: [String]; var downloads: [Download]; var copy: Copy; var history: [Note]
}

struct ActivityView: View {
    @Environment(Model.self) private var model
    @State private var d: ActivityInfo?
    @State private var problem = ""
    @State private var search = ""
    @State private var kind = ""
    @State private var stopping: ActivityInfo.Stream?
    @State private var message = ""
    static let kinds = [("", "Everything"), ("play", "Playing"), ("signin", "Sign-ins"), ("stop", "Stopped by you"), ("hook", "Webhooks sent"), ("copy", "Plex copy"), ("later", "Offline changes not made"), ("clash", "Offline changes too old"), ("error", "Problems")]
    static let modes = ["direct": ("Direct", "Plays the file as it is."), "stream": ("Direct stream", "Only the file’s wrapper changes."), "convert": ("Converted", "Plex converts it while it plays.")]
    private var shown: [ActivityInfo.Note] {
        let q = search.trimmingCharacters(in: .whitespaces).lowercased(), names = Dictionary(uniqueKeysWithValues: Self.kinds)
        return (d?.history ?? []).filter { n in (kind.isEmpty || n.kind == kind) && (q.isEmpty || "\(n.who) \(model.person(n.who)) \(n.what) \(names[n.kind] ?? "")".lowercased().contains(q)) }
    }
    var body: some View {
        Form {
            if !problem.isEmpty { Text(problem).foregroundStyle(.red) }
            if let d {
                Section {
                    if !d.problem.isEmpty { Text(d.problem).foregroundStyle(.red) }
                    if d.streams.isEmpty { if d.problem.isEmpty { Text("Nobody is playing anything.").foregroundStyle(.secondary) } }
                    else {
                        summary(d.streams).font(.subheadline).foregroundStyle(.secondary)
                        ForEach(d.streams) { row($0) }
                    }
                } header: { Text(d.streams.isEmpty ? "Playing now" : "Playing now (\(d.streams.count))") }
                Section("Plex is working on") {
                    if d.tasks.isEmpty { Text("Nothing right now. Scans, matching and analysing show here while they run.").foregroundStyle(.secondary) }
                    ForEach(d.tasks, id: \.self) { t in job(t.title, t.subtitle, t.progress >= 0 ? Double(t.progress) / 100 : nil, "") }
                }
                if !d.recording.isEmpty { Section("Recording now") { ForEach(d.recording, id: \.self) { Text($0) } } }
                if !d.downloads.isEmpty {
                    Section("Downloading") { ForEach(d.downloads, id: \.self) { x in job(x.title, x.app.prefix(1).uppercased() + x.app.dropFirst(), x.done ?? 0, ["\(Int(((x.done ?? 0) * 100).rounded()))%", x.status ?? "", (x.left ?? "").isEmpty ? "" : "\(x.left ?? "") left"].filter { !$0.isEmpty }.joined(separator: " · ")) } }
                }
                if d.copy.running {
                    Section("Frontarr is copying from Plex") { job(d.copy.step + (d.copy.who.isEmpty ? "" : " for " + model.person(d.copy.who)), "", d.copy.total > 0 ? Double(d.copy.done) / Double(d.copy.total) : nil, d.copy.total > 0 ? "\(d.copy.done.formatted()) of \(d.copy.total.formatted())" : "") }
                }
                Section {
                    HStack {
                        TextField("Search the history", text: $search, prompt: Text("Search the history")).labelsHidden().textFieldStyle(.roundedBorder).frame(maxWidth: 320)
                        Picker("Show", selection: $kind) { ForEach(Self.kinds, id: \.0) { Text(L($0.1)).tag($0.0) } }.fixedSize()
                    }
                    if shown.isEmpty { Text(d.history.isEmpty ? L("Nothing yet. What starts and stops playing, sign-ins, streams you stopped, webhooks sent, copies and problems show here, from when Frontarr last started.") : L("Nothing matches.")).foregroundStyle(.secondary) }
                    ForEach(Array(shown.prefix(300).enumerated()), id: \.offset) { _, n in
                        HStack(alignment: .firstTextBaseline, spacing: 12) {
                            Text(Date(timeIntervalSince1970: n.at).formatted(date: .abbreviated, time: .standard)).font(.caption).monospacedDigit().foregroundStyle(.secondary).frame(width: 170, alignment: .leading)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(L(Dictionary(uniqueKeysWithValues: Self.kinds)[n.kind] ?? n.kind) + (n.who.isEmpty ? "" : " · " + model.person(n.who))).font(.subheadline.weight(.semibold))
                                Text(n.what).foregroundStyle(n.ok ? Color.primary : Color.red).textSelection(.enabled)
                            }
                        }.accessibilityElement(children: .combine)
                    }
                } header: { Text("History") }
            } else if problem.isEmpty { ProgressView() }
        }
        .formStyle(.grouped)
        .navigationTitle("Activity")
        // Live: looks again every 5 seconds while this page is open.
        .task { while !Task.isCancelled { await load(); try? await Task.sleep(for: .seconds(5)) } }
        .alert(stopping.map { "Stop \(model.person($0.who)) playing “\($0.name)” on \($0.device)?" } ?? "", isPresented: Binding(get: { stopping != nil }, set: { if !$0 { stopping = nil } }), presenting: stopping) { s in
            TextField("A message for them (optional)", text: $message)
            Button("Stop it now", role: .destructive) { stop(s) }
            Button("Cancel", role: .cancel) {}
        } message: { _ in Text("They see your message on their screen. Stopping streams needs Plex Pass.") }
    }
    private func summary(_ l: [ActivityInfo.Stream]) -> Text {
        let n = l.count.formatted() + " " + L(l.count == 1 ? "stream" : "streams"), mbps = String(format: "%.1f", l.reduce(0) { $0 + $1.mbps }), converted = l.filter { $0.mode == "convert" }.count.formatted()
        return Text("\(n) · \(mbps) Mbps in all · \(converted) converted")
    }
    private func load() async {
        do { d = try await model.get("activity"); problem = "" }
        catch is CancellationError {} catch { if !Task.isCancelled { problem = error.localizedDescription } }
    }
    private func stop(_ s: ActivityInfo.Stream) {
        struct Ask: Encodable { var session, reason: String }
        let why = message; message = ""
        Task { if await model.attempt({ try await model.tell("activity/stop", Ask(session: s.id, reason: why)) }) { model.notice = "Stopped."; await load() } }
    }
    @ViewBuilder private func tag(_ t: String, warn: Bool = false) -> some View {
        Text(L(t)).font(.caption).padding(.horizontal, 7).padding(.vertical, 2).background((warn ? Color.orange : Color.secondary).opacity(0.22), in: Capsule())
    }
    @ViewBuilder private func row(_ s: ActivityInfo.Stream) -> some View {
        let mode = Self.modes[s.mode] ?? Self.modes["direct"]!
        HStack(alignment: .top, spacing: 14) {
            Picture(path: s.thumb).frame(width: 70, height: 105).clipShape(RoundedRectangle(cornerRadius: 6)).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 5) {
                Text(s.show ?? s.title).font(.headline)
                if s.show != nil { Text(((s.season ?? 0) > 0 ? "S\(s.season ?? 0) E\(s.episode ?? 0) · " : "") + s.title).foregroundStyle(.secondary) }
                Text(model.person(s.who)) + Text(" on \(s.device)\(s.app.isEmpty ? "" : " · " + s.app)").foregroundStyle(.secondary)
                HStack(spacing: 6) {
                    if s.state == "paused" { tag("Paused") } else if s.state == "buffering" { tag("Waiting") }
                    tag(s.home ? "Home" : "Away")
                    tag(mode.0, warn: s.mode == "convert").help(L(mode.1))
                    if !s.quality.isEmpty { tag(s.quality) }
                    if s.mbps > 0 { tag(String(format: "%.1f Mbps", s.mbps)) }
                }
                if !s.why.isEmpty { Text(s.why).font(.subheadline).foregroundStyle(.secondary) }
                if s.duration > 0 {
                    ProgressView(value: min(s.offset, s.duration), total: s.duration).accessibilityLabel("How far")
                    Text("\(clock(s.offset / 1000)) of \(clock(s.duration / 1000))").font(.caption).monospacedDigit().foregroundStyle(.secondary)
                }
                Button("Stop") { message = ""; stopping = s }.accessibilityLabel("Stop \(model.person(s.who)) playing \(s.name)")
            }
        }.padding(.vertical, 4)
    }
    @ViewBuilder private func job(_ title: String, _ sub: String, _ done: Double?, _ extra: String) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title) + Text(sub.isEmpty ? "" : " · " + sub).foregroundStyle(.secondary)
            if let done { ProgressView(value: min(1, max(0, done))) } else { ProgressView().controlSize(.small) }
            if !extra.isEmpty { Text(extra).font(.caption).foregroundStyle(.secondary) }
        }
    }
}
