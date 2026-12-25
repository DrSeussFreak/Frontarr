import SwiftUI
import UniformTypeIdentifiers

struct Hook: Codable, Identifiable {
    var id = "", name = "", kind = "backtrackarr"
    var host: String?, events: [String]?, on: Bool?, signed: Bool?, channel: JSON?, gone: Bool?
}

/// Frontarr telling others what happens, and others telling Frontarr. Only the owner sees it.
struct WebhookSettings: View {
    @Environment(Model.self) private var model
    struct Note: Decodable { var at: Double; var name, what: String?; var ok: Bool? }
    struct Info: Decodable { var hooks: [Hook]; var events: [[String]]; var address: String?; var sent, came: [Note]? }
    private struct Turn: Encodable { var on: Bool }
    @State private var info: Info?
    @State private var problem = "Asking Frontarr…"
    @State private var editing: Hook?
    @State private var fresh = false
    @State private var off = false
    var body: some View {
        Section {
            if let i = info {
                ForEach(i.hooks) { h in
                    HStack {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(h.name + (h.on == false ? " (off)" : ""))
                            Text(h.gone == true ? "Needs a new channel" : h.host ?? "").font(.caption).foregroundStyle(h.gone == true ? .orange : .secondary)
                        }
                        Spacer()
                        Button("Change…") { editing = h }
                    }
                }
                Button("Add a webhook…") { editing = Hook() }
            } else { Text(problem).foregroundStyle(.secondary) }
            Text("Tell a Discord channel, ntfy, Home Assistant and others what happens here. Playing events come from Frontarr’s own apps. Watched and rated also come from other Plex apps, within about two minutes.").font(.callout).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
        } header: { Text("Frontarr tells others") }
        .task(id: model.changes) { await read() }
        .sheet(item: $editing) { h in WebhookEditor(hook: h, events: info?.events ?? []) { Task { await read() } } }
        if let i = info {
            Section {
                if let a = i.address, !a.isEmpty {
                    LabeledContent("Address") { Text(model.address + a).textSelection(.enabled).font(.callout.monospaced()) }
                    HStack {
                        Button("Copy address") { NSPasteboard.general.clearContents(); NSPasteboard.general.setString(model.address + a, forType: .string) }
                        Button("Make a new address…") { fresh = true }
                        Button("Turn off…") { off = true }
                    }
                } else { Button("Turn on") { turn(true) } }
                Text("New titles then appear in about a minute. Paste the address into Plex (Settings, Webhooks; needs Plex Pass), and into Sonarr and Radarr (Settings, Connect, Webhook). Anyone who has it can make Frontarr look for changes, so keep it private." + (model.onThisMac ? " If those apps run on another computer, put this Mac’s network address in place of 127.0.0.1." : "")).font(.callout).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
        } header: { Text("Others tell Frontarr") }
            .confirmationDialog("Make a new address?", isPresented: $fresh) { Button("Make a new address") { turn(true) } } message: { Text("The old one stops working.") }
            .confirmationDialog("Turn it off?", isPresented: $off) { Button("Turn off") { turn(false) } } message: { Text("The address stops working.") }
            Section("Sent lately") { notes(i.sent) }
            Section("Received lately") { notes(i.came) }
        }
    }
    @ViewBuilder private func notes(_ l: [Note]?) -> some View {
        if let l, !l.isEmpty {
            ForEach(Array(l.enumerated()), id: \.offset) { _, n in
                HStack {
                    Text(Date(timeIntervalSince1970: n.at).formatted(date: .abbreviated, time: .shortened)).foregroundStyle(.secondary)
                    Text(n.name ?? "").bold()
                    Text(n.what ?? "").foregroundStyle(n.ok == false ? .orange : .primary)
                }
            }
        } else { Text("Nothing yet.").foregroundStyle(.secondary) }
    }
    private func read() async { do { info = try await model.get("hooks") } catch { problem = error.localizedDescription } }
    private func turn(_ on: Bool) { Task { await model.attempt { try await model.tell("hooks/address", Turn(on: on)) }; await read() } }
}

struct WebhookEditor: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    @State var hook: Hook
    let events: [[String]]
    let done: () -> Void
    private struct Ready: Decodable { var id: JSON; var name: String? }
    private struct There: Decodable { var channel, discord_id: JSON?; var name, category: String? }
    private struct Place: Decodable { var name: String?; var channels: [There]? }
    private struct Channels: Decodable { var paired, bot: Bool?; var problem: String?; var channels: [Ready]?; var discord: [Place]? }
    private struct Pick: Identifiable, Hashable { var id: String; var name: String; var add: Bool; var value: JSON }
    private struct Add: Encodable { var discord_id: JSON }
    private struct Added: Decodable { var id: JSON }
    private struct Save: Encodable { var id, name, kind, url, secret: String; var channel: JSON; var on: Bool; var events: [String] }
    @State private var url = ""
    @State private var secret = ""
    @State private var channels: Channels?
    @State private var picks: [Pick] = []
    @State private var chosen = ""
    @State private var note = ""
    @State private var busy = false
    @State private var removing = false
    private var viaBT: Bool { hook.kind == "backtrackarr" }
    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(hook.id.isEmpty ? "Add a webhook" : "Change webhook").font(.title2.bold())
            Form {
                TextField("Name", text: $hook.name, prompt: Text("Family Discord"))
                Picker("Send to", selection: $hook.kind) {
                    Text("A Discord channel, picked from a list").tag("backtrackarr")
                    Text("Discord, with a pasted webhook address").tag("discord")
                    Text("ntfy").tag("ntfy")
                    Text("Home Assistant or anything else").tag("json")
                }
                if viaBT {
                    if channels == nil { Text("Reading the channels from BackTrackarr…").foregroundStyle(.secondary) }
                    else if channels?.paired == false { Text("Connect BackTrackarr first: it is the one that talks to Discord. Open Connections in the sidebar, or choose another kind above.").foregroundStyle(.secondary) }
                    else if picks.isEmpty { Text(channels?.problem ?? "BackTrackarr has no Discord channels yet. Add a Discord bot or a channel on its Notifications page.").foregroundStyle(.secondary) }
                    else { Picker("Discord channel", selection: $chosen) { Text("Choose a channel").tag(""); ForEach(picks) { Text($0.name).tag($0.id) } } }
                } else {
                    TextField("Address", text: $url, prompt: Text(hook.id.isEmpty ? "https://…" : "Saved (\(hook.host ?? ""))")).autocorrectionDisabled()
                    SecureField("Secret (optional)", text: $secret, prompt: Text(hook.signed == true ? "Secret saved" : "Signs the messages"))
                }
                Section("Send when") { ForEach(events, id: \.first) { e in if e.count > 1 { Toggle(e[1], isOn: has(e[0])) } } }
                Toggle("On", isOn: Binding(get: { hook.on != false }, set: { hook.on = $0 }))
            }.formStyle(.grouped)
            if !note.isEmpty { Text(note).foregroundStyle(.orange).fixedSize(horizontal: false, vertical: true) }
            HStack {
                if !hook.id.isEmpty {
                    Button("Send a test") { run { try await model.tell("hooks/\(hook.id)/test", [String: String]()); note = "It arrived." } }
                    Button("Remove…") { removing = true }
                }
                Spacer()
                Button("Cancel", role: .cancel) { dismiss() }.keyboardShortcut(.cancelAction)
                Button("Save") { run { try await save() } }.keyboardShortcut(.defaultAction)
            }.disabled(busy)
        }.padding(20).frame(width: 540, height: 500)
        .confirmationDialog("Remove “\(hook.name)”?", isPresented: $removing) { Button("Remove", role: .destructive) { run { try await model.delete("hooks/\(hook.id)"); done(); dismiss() } } }
        .task {
            if hook.events == nil { hook.events = ["added", "watched", "offline", "online"] }
            do { channels = try await model.get("hooks/channels") } catch { channels = Channels(paired: true, problem: error.localizedDescription) }
            read()
        }
    }
    private func has(_ e: String) -> Binding<Bool> { Binding(get: { hook.events?.contains(e) == true }, set: { on in hook.events = (hook.events ?? []).filter { $0 != e } + (on ? [e] : []) }) }
    private func run(_ f: @escaping () async throws -> Void) { busy = true; note = ""; Task { do { try await f() } catch { note = error.localizedDescription }; busy = false } }
    private static func set(_ j: JSON?) -> Bool { switch j { case nil, .null, .string(""): false; default: true } }
    /// Every Discord channel, whether BackTrackarr posts there already or not.
    private func read() {
        guard let c = channels else { return }
        var out: [Pick] = [], used = Set<JSON>()
        for p in c.discord ?? [] { for t in p.channels ?? [] {
            let name = "#\(t.name ?? "")" + (t.category.map { $0.isEmpty ? "" : " · \($0)" } ?? "")
            if Self.set(t.channel), let v = t.channel { used.insert(v); out.append(.init(id: "c\(v)", name: name, add: false, value: v)) }
            else if let v = t.discord_id { out.append(.init(id: "d\(v)", name: name + " (added when you save)", add: true, value: v)) }
        } }
        out = (c.channels ?? []).filter { !used.contains($0.id) }.map { .init(id: "c\($0.id)", name: $0.name ?? "", add: false, value: $0.id) } + out
        picks = out
        if hook.gone != true, let now = hook.channel, let p = out.first(where: { !$0.add && $0.value == now }) { chosen = p.id }
        if hook.gone == true { note = "BackTrackarr no longer has the channel this used (\(hook.host ?? "")). Choose a new one and save." }
    }
    private func save() async throws {
        var channel = JSON.string("")
        if viaBT {
            guard let p = picks.first(where: { $0.id == chosen }) else { note = "Choose a Discord channel."; return }
            if p.add { let a: Added = try await model.ask("hooks/channels", Add(discord_id: p.value)); channel = a.id } else { channel = p.value }
        }
        try await model.tell("hooks", Save(id: hook.id, name: hook.name, kind: hook.kind, url: viaBT ? "" : url, secret: viaBT ? "" : secret, channel: channel, on: hook.on != false, events: hook.events ?? []))
        done(); dismiss()
    }
}

/// The server's own backup: everyone's settings and lists in one file, and back again.
struct ServerBackup: View {
    @Environment(Model.self) private var model
    private struct Sent: Encodable { var file: JSON }
    private struct Plan: Decodable, Identifiable { var id: Double { made ?? 0 }; var made: Double?; var server: String?; var changes: [String]; var skipped: [String]? }
    private struct Undo: Decodable { var at: Double? }
    @State private var file: JSON?
    @State private var plan: Plan?
    @State private var undoing = false
    @State private var last = 0.0
    @State private var note = ""
    var body: some View {
        Section {
            HStack {
                Button("Save a backup…") { Task { await save() } }
                Button("Restore from a backup…") { Task { await look() } }
                Text(note).foregroundStyle(.secondary)
            }
            if last > 0 { LabeledContent("Last restore: \(Date(timeIntervalSince1970: last).formatted(date: .abbreviated, time: .shortened))") { Button("Undo it…") { undoing = true } } }
            Text("Everyone’s settings and Home rows, bedtimes, the time zone and the lists people made here, in one file. No passwords, tokens, keys or addresses go in it.").font(.callout).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
        } header: { Text("Back up Frontarr") }
        .task { await readUndo() }
        .sheet(item: $plan) { p in
            VStack(alignment: .leading, spacing: 12) {
                Text("Restore a backup").font(.title2.bold())
                Text("From \(p.server?.isEmpty == false ? p.server! : "Frontarr")\(p.made.map { ", " + Date(timeIntervalSince1970: $0).formatted() } ?? ""). Lists you have here that the file doesn’t are kept. You can undo this afterwards.").foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                List {
                    Section("What changes") { ForEach(p.changes, id: \.self) { Text($0) } }
                    if let s = p.skipped, !s.isEmpty { Section("Skipped") { ForEach(s, id: \.self) { Text($0) } } }
                }.frame(minHeight: 220)
                HStack { Spacer(); Button("Cancel", role: .cancel) { plan = nil }.keyboardShortcut(.cancelAction); Button("Restore") { plan = nil; Task { await restore() } } }
            }.padding(20).frame(width: 480)
        }
        .confirmationDialog("Put everything back as it was before the last restore?", isPresented: $undoing) { Button("Undo the last restore") { Task {
            if await model.attempt({ try await model.tell("backup/undo", [String: String]()) }) { note = "Undone."; await again() }
        } } }
    }
    private func readUndo() async { let u: Undo? = try? await model.get("backup/undo"); last = u?.at ?? 0 }
    private func again() async { await readUndo(); await model.load(); model.changes += 1 }
    private func save() async {
        await model.attempt {
            try await Lock.shared.beforeRisk()
            let b: JSON = try await model.get("backup")
            let p = NSSavePanel()
            p.nameFieldStringValue = "frontarr-backup-\(Date.now.formatted(Date.ISO8601FormatStyle(timeZone: .current).year().month().day())).json"; p.allowedContentTypes = [.json]
            guard p.runModal() == .OK, let u = p.url else { return }
            try JSONEncoder().encode(b).write(to: u); note = "Saved."
        }
    }
    private func look() async {
        let p = NSOpenPanel(); p.allowedContentTypes = [.json]
        guard p.runModal() == .OK, let u = p.url else { return }
        guard let d = try? Data(contentsOf: u), let v = try? JSONDecoder().decode(JSON.self, from: d), v["frontarr_backup"] != nil else { model.notice = "That isn’t a Frontarr backup. Choose a file made with “Save a backup”."; return }
        await model.attempt {
            let a: Plan = try await model.ask("backup/check", Sent(file: v))
            if a.changes.isEmpty { note = "Nothing would change: this server already matches the file." } else { note = ""; file = v; plan = a }
        }
    }
    private func restore() async {
        guard let file else { return }
        if await model.attempt({ try await model.tell("backup/restore", Sent(file: file)) }) { note = "Restored."; await again() }
    }
}
