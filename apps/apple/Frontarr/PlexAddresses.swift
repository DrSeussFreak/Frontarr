import SwiftUI

/// Plex's address at home and away; the server uses whichever answers. Shown as
/// text with Change, so a stray click changes nothing.
struct PlexAddresses: View {
    @Environment(Model.self) private var model
    struct Was: Codable { var home, away, mode: String }
    struct Info: Codable { var home, away, mode, using: String; var works: Bool; var before: Was? }
    static let modes = [("auto", "Automatic"), ("home", "Home only"), ("away", "Away only")]
    @State private var info: Info?
    @State private var changing = false
    @State private var back = false
    private var now: String { info.map { $0.works ? "Using the \($0.using) address." : "Plex doesn’t answer right now." } ?? "" }
    var body: some View {
        Section {
            if let i = info {
                line("Home", i.home, i.works && i.using == "home")
                line("Away", i.away, i.works && i.using == "away")
                LabeledContent("Use", value: Self.modes.first { $0.0 == i.mode }?.1 ?? "Automatic")
                HStack {
                    Button("Change…") { changing = true }
                    if let b = i.before, !b.home.isEmpty || !b.away.isEmpty { Button("Put back…") { back = true } }
                }
            }
        } header: { Text("Plex addresses") } footer: { Text(now + " Frontarr uses home when it can, and away when it can’t.") }
        .task(id: model.changes) { if let n: Info = try? await model.get("addresses") { info = n } }
        .sheet(isPresented: $changing) { if let i = info { PlexAddressEditor(home: i.home, away: i.away, mode: i.mode) { info = $0 } } }
        .confirmationDialog("Put back the addresses from before the last change?", isPresented: $back) {
            Button("Put back") { Task { await model.attempt { if let b = info?.before { info = try await model.ask("addresses", Was(home: b.home, away: b.away, mode: b.mode.isEmpty ? "auto" : b.mode)); model.notice = "Put back. " + now } } } }
        } message: { Text("Home: \(shown(info?.before?.home))\nAway: \(shown(info?.before?.away))") }
    }
    private func shown(_ s: String?) -> String { s?.isEmpty == false ? s! : "not set" }
    private func line(_ name: String, _ v: String, _ on: Bool) -> some View {
        LabeledContent(name) { HStack { if on { Text("In use").font(.caption.bold()).padding(.horizontal, 7).padding(.vertical, 2).background(.tint.opacity(0.25), in: .capsule) }; Text(v.isEmpty ? "Not set" : v).textSelection(.enabled) } }
    }
}

/// Nothing changes until Save, which first tries each address and says next to it what's wrong.
struct PlexAddressEditor: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    @State var home: String
    @State var away: String
    @State var mode: String
    let saved: (PlexAddresses.Info) -> Void
    struct Try: Codable { var address: String; var ok: Bool; var why: String }
    struct Tried: Codable { var home, away: Try }
    private struct Two: Encodable { var home, away: String }
    @State private var tried: Tried?
    @State private var problem = ""
    @State private var busy = false
    private var bad: Bool { tried.map { !$0.home.ok || !$0.away.ok } ?? false }
    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Plex addresses").font(.title2.bold())
            field("Home address", $home, "192.168.1.20 or http://192.168.1.20:32400", tried?.home)
            field("Away address", $away, "plex.example.com or https://plex.example.com", tried?.away)
            Picker("Use", selection: $mode) { ForEach(PlexAddresses.modes, id: \.0) { Text($0.1).tag($0.0) } }.fixedSize()
            if !problem.isEmpty { Text(problem).foregroundStyle(.orange).fixedSize(horizontal: false, vertical: true) }
            HStack {
                if busy { ProgressView().controlSize(.small); Text("Trying…").foregroundStyle(.secondary) }
                Spacer()
                Button("Cancel", role: .cancel) { dismiss() }.keyboardShortcut(.cancelAction)
                if bad { Button("Save anyway") { run { try await store() } }.disabled(busy) }
                Button("Save") { run { try await test() } }.keyboardShortcut(.defaultAction).disabled(busy)
            }
        }.padding(20).frame(width: 460)
        // Another address needs another try.
        .onChange(of: home) { if home != tried?.home.address { tried = nil; problem = "" } }
        .onChange(of: away) { if away != tried?.away.address { tried = nil; problem = "" } }
    }
    private func field(_ name: String, _ t: Binding<String>, _ eg: String, _ r: Try?) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(name).bold()
            TextField(name, text: t, prompt: Text("")).labelsHidden().textFieldStyle(.roundedBorder).autocorrectionDisabled().disabled(busy)
            Text("For example " + eg).font(.caption).foregroundStyle(.secondary)
            if let r, !r.why.isEmpty { Label(r.why, systemImage: r.ok ? "checkmark.circle" : "exclamationmark.triangle").font(.callout).foregroundStyle(r.ok ? .green : .orange).fixedSize(horizontal: false, vertical: true) }
        }
    }
    private func run(_ f: @escaping () async throws -> Void) {
        busy = true; problem = ""
        Task { do { try await f() } catch { problem = error.localizedDescription }; busy = false }
    }
    private func test() async throws {
        guard !(home + away).trimmingCharacters(in: .whitespaces).isEmpty else { problem = "Give at least one address."; return }
        let r: Tried = try await model.ask("addresses/test", Two(home: home, away: away))
        tried = r
        if !r.home.address.isEmpty { home = r.home.address }
        if !r.away.address.isEmpty { away = r.away.address }
        if r.home.ok && r.away.ok { try await store() } else { problem = "Not saved yet: one address doesn’t work from the server." }
    }
    private func store() async throws {
        let n: PlexAddresses.Info = try await model.ask("addresses", PlexAddresses.Was(home: home, away: away, mode: mode))
        saved(n); model.notice = "Saved. " + (n.works ? "Using the \(n.using) address." : "Plex doesn’t answer right now."); dismiss()
    }
}
