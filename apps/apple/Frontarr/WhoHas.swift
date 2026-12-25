import SwiftUI

// Who has downloaded what, on every device: the same as the web's
// "Everyone's, on every device" tab. The owner (and anyone with "See
// everyone's downloads" in BackTrackarr) sees everyone's; anyone else sees
// their own. Removing asks first, and the device deletes the file the next
// time Frontarr opens on it. Hidden libraries never show: BackTrackarr
// leaves them out.

/// Downloads, with a switch between this device and every device.
struct DownloadsPage: View {
    @Environment(Model.self) private var model
    @AppStorage("downloadsTab") private var all = false
    var body: some View {
        VStack(spacing: 0) {
            if model.me?.signedIn == true {
                Picker("Show", selection: $all) {
                    Text(Tracked.here).tag(false)
                    Text(model.me?.owner == true ? "Everyone’s, on every device" : "On all my devices").tag(true)
                }
                .pickerStyle(.segmented).labelsHidden().frame(maxWidth: 460).padding([.horizontal, .top])
            }
            if all && model.me?.signedIn == true { WhoHasView() } else { DownloadsView() }
        }
    }
}

struct WhoHasView: View {
    @Environment(Model.self) private var model
    struct Bunch: Decodable, Identifiable {
        var id, name: String
        var person, app: String?
        var files: Int
        var bytes: Double
        var removing: Int
        var devices: Int?
        var last_seen: Double?
        var allowed, owner: Bool?
    }
    struct Item: Decodable, Identifiable {
        var id: Int
        var person, name, device, device_name, key, title, status: String
        var app: String?
        var size: Double
        var converted, removing: Bool
        var started, updated, last_seen: Double
        var remove_by: String?
    }
    struct Total: Decodable { var files, people, devices, removing: Int; var bytes: Double }
    struct Answer: Decodable {
        var connected: Bool?
        var everyone, can_stop: Bool?
        var people, devices: [Bunch]?
        var items: [Item]?
        var total: Total?
    }
    struct Pick: Encodable { var id: Int?; var person, device: String?; var all: Bool?; var stop: Bool? }
    struct Done: Decodable { var message: String? }
    /// A change waiting for a yes.
    struct Asking { var what: String; var pick: Pick; var question, button: String }

    @State private var d: Answer?
    @State private var problem = ""
    @State private var q = ""
    @State private var person = ""
    @State private var device = ""
    @State private var status = ""
    @State private var withRemoved = false
    @State private var asking: Asking?
    @State private var said = ""
    @State private var turn = 0

    static let apps = ["android": "Android app", "mac": "Mac app", "web": "Browser"]
    static let statuses = [("", "Any status"), ("done", "Downloaded"), ("downloading", "Downloading"), ("failed", "Failed"), ("removing", "Waiting for the device"), ("removed", "Removed")]

    var body: some View {
        ScrollView { VStack(alignment: .leading, spacing: 18) {
            if !said.isEmpty { Text(said).foregroundStyle(.secondary) }
            if !problem.isEmpty { Text(problem).foregroundStyle(.red) }
            if let d {
                if d.connected == false {
                    Text("Keeping track of downloads needs BackTrackarr. " + (model.me?.owner == true ? "Connect it under Connections." : "The owner hasn’t connected it yet.")).foregroundStyle(.secondary)
                } else { content(d) }
            } else if problem.isEmpty { ProgressView().frame(maxWidth: .infinity) }
        }.padding().frame(maxWidth: .infinity, alignment: .leading) }
        .searchable(text: $q, prompt: "Search titles, people, devices")
        .task(id: [q, person, device, status, String(withRemoved)]) {
            if !q.isEmpty { try? await Task.sleep(for: .milliseconds(300)); if Task.isCancelled { return } }
            await load()
        }
        .refreshable { await load() }
        .confirmationDialog(asking?.question ?? "", isPresented: Binding(get: { asking != nil }, set: { if !$0 { asking = nil } }), titleVisibility: .visible) {
            if let a = asking {
                Button(a.button, role: a.what == "remove" || a.pick.stop == true ? .destructive : nil) { Task { await act(a.what, a.pick) } ; asking = nil }
            }
            Button("Cancel", role: .cancel) { asking = nil }
        }
    }

    @ViewBuilder func content(_ d: Answer) -> some View {
        let ev = d.everyone == true, t = d.total ?? Total(files: 0, people: 0, devices: 0, removing: 0, bytes: 0)
        let people = d.people ?? [], devices = d.devices ?? [], items = d.items ?? []
        box(nil) {
            if t.files > 0 {
                HStack(spacing: 24) {
                    stat("Downloads", "\(t.files)")
                    stat("Space", fileSize(t.bytes))
                    if ev { stat("People", "\(t.people)") }
                    stat("Devices", "\(t.devices)")
                    if t.removing > 0 { stat("Waiting to be removed", "\(t.removing)") }
                }.padding(.vertical, 4)
                Button(ev ? "Remove everything, everywhere" : "Remove all my downloads", role: .destructive) {
                    asking = Asking(what: "remove", pick: Pick(all: true), question: "Remove ALL of \(ev ? "everyone’s" : "your") downloads, on every device? \(Self.count(t.files, t.bytes)). Each device deletes its files the next time it checks in. Nothing is removed from Plex.", button: "Remove everything")
                }
            } else {
                Text(ev ? "Nobody has downloaded anything yet." : "You haven’t downloaded anything in the apps yet.").foregroundStyle(.secondary)
            }
        }
        box("Show") {
            if ev {
                Picker("Person", selection: $person) { Text("Everyone").tag(""); ForEach(people) { Text($0.name).tag($0.id) } }
            }
            Picker("Device", selection: $device) { Text("Every device").tag(""); ForEach(devices) { g in Text(g.name + (ev && g.person != nil ? " (\(g.person!))" : "")).tag(g.id) } }
            Picker("Status", selection: $status) { ForEach(Self.statuses, id: \.0) { Text($0.1).tag($0.0) } }
            Toggle("Show removed too", isOn: $withRemoved)
        }
        if ev && !people.isEmpty {
            box("People") { ForEach(people) { g in personRow(g, canStop: d.can_stop == true) } }
        }
        if !devices.isEmpty {
            box("Devices") { ForEach(devices) { g in deviceRow(g, ev) } }
        }
        let narrowed = !q.isEmpty || !person.isEmpty || !device.isEmpty || !status.isEmpty
        box("Downloads" + (narrowed ? " (\(items.count) shown)" : "")) {
            if items.isEmpty { Text(narrowed ? "Nothing matches." : "Nothing here.").foregroundStyle(.secondary) }
            ForEach(items) { x in itemRow(x, ev) }
        }
        box(nil) { Text("Titles in hidden libraries never show here. A device hears about a removal when Frontarr is next opened on it, and every 15 minutes while it’s open.").font(.caption).foregroundStyle(.secondary) }
    }

    /// A heading and a rounded panel, with a line between rows.
    func box<C: View>(_ title: String?, @ViewBuilder _ rows: () -> C) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            if let title { Text(title).font(.headline) }
            VStack(alignment: .leading, spacing: 10) { rows() }
                .padding(12).frame(maxWidth: .infinity, alignment: .leading)
                .background(.quaternary.opacity(0.5), in: RoundedRectangle(cornerRadius: 10))
        }
    }

    func stat(_ k: String, _ v: String) -> some View {
        VStack(alignment: .leading, spacing: 2) { Text(k).font(.caption).foregroundStyle(.secondary); Text(v).font(.title2.weight(.semibold)).monospacedDigit() }
    }

    func personRow(_ g: Bunch, canStop: Bool) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(g.name + (g.owner == true ? " (owner)" : "")).font(.body.weight(.medium))
            Text([Self.plural(g.files, "download"), fileSize(g.bytes), Self.plural(g.devices ?? 0, "device"), g.removing > 0 ? "\(g.removing) waiting to be removed" : "", g.allowed == false ? "downloads turned off" : ""].filter { !$0.isEmpty }.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary)
            HStack {
                Button(person == g.id ? "Show everyone" : "Show only theirs") { person = person == g.id ? "" : g.id; device = "" }
                Button("Remove all of theirs") {
                    asking = Asking(what: "remove", pick: Pick(person: g.id), question: "Remove everything \(g.name) has downloaded, on all their devices? \(Self.count(g.files, g.bytes)). Each device deletes its files the next time it checks in. Nothing is removed from Plex.", button: "Remove all of theirs")
                }
                if canStop && g.owner != true {
                    if g.allowed == false {
                        Button("Let them download again") { Task { await act("stop", Pick(person: g.id, stop: false)) } }
                    } else {
                        Button("Stop them downloading") {
                            asking = Asking(what: "stop", pick: Pick(person: g.id, stop: true), question: "Stop \(g.name) downloading? They can still watch. What they have already stays until you remove it.", button: "Stop them downloading")
                        }
                    }
                }
            }.buttonStyle(.bordered)
        }.padding(.vertical, 4)
    }

    func deviceRow(_ g: Bunch, _ ev: Bool) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(g.name).font(.body.weight(.medium))
            Text([ev ? g.person ?? "" : "", Self.apps[g.app ?? ""] ?? g.app ?? "", Self.plural(g.files, "download"), fileSize(g.bytes), "last checked in " + Self.ago(g.last_seen ?? 0)].filter { !$0.isEmpty }.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary)
            HStack {
                Button(device == g.id ? "Show every device" : "Show only this device") { device = device == g.id ? "" : g.id; person = "" }
                Button("Remove everything on it") {
                    asking = Asking(what: "remove", pick: Pick(device: g.id), question: "Remove everything on \(g.name)? \(Self.count(g.files, g.bytes)). It deletes its files the next time it checks in. Nothing is removed from Plex.", button: "Remove everything on it")
                }
            }.buttonStyle(.bordered)
        }.padding(.vertical, 4)
    }

    func itemRow(_ x: Item, _ ev: Bool) -> some View {
        let (label, color): (String, Color) = x.status == "removed" ? ("Removed", .secondary) : x.removing ? ("Waiting for the device", .orange)
            : x.status == "done" ? (x.app == "web" ? "Saved" : "Downloaded", .green) : x.status == "failed" ? ("Failed", .red) : ("Downloading", .secondary)
        return HStack(alignment: .center, spacing: 12) {
            VStack(alignment: .leading, spacing: 3) {
                Text(x.title.isEmpty ? "A title" : x.title).font(.body.weight(.medium)).lineLimit(2)
                Text([ev ? x.name : "", x.device_name, x.converted ? "Smaller copy" : "Original", fileSize(x.size), x.status == "removed" ? "removed " + Self.ago(x.updated) : "started " + Self.ago(x.started)].filter { !$0.isEmpty }.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary)
                if x.removing {
                    Text((x.app == "web" ? "A browser saved this file on their computer. They’ll be asked to delete it when they next open Frontarr there. " : "It’s deleted the next time \(x.device_name) checks in. ") + "Last checked in " + Self.ago(x.last_seen) + (x.remove_by.map { " · asked by " + $0 } ?? "") + ".").font(.caption).foregroundStyle(.secondary)
                }
            }
            Spacer(minLength: 0)
            Text(label).font(.caption.weight(.semibold)).foregroundStyle(color)
            if x.status != "removed" {
                if x.removing {
                    Button("Keep it after all") { Task { await act("keep", Pick(id: x.id)) } }.buttonStyle(.bordered)
                } else {
                    Button("Remove") {
                        asking = Asking(what: "remove", pick: Pick(id: x.id), question: "Remove “\(x.title)” from \(x.device_name)\(ev ? " (\(x.name))" : "")? The file is deleted there the next time it checks in. It stays in Plex.", button: "Remove")
                    }.buttonStyle(.bordered)
                }
            }
        }.padding(.vertical, 4)
    }

    func load() async {
        turn += 1
        let my = turn
        var p: [String: String] = [:]
        if !q.isEmpty { p["q"] = q }
        if !person.isEmpty { p["person"] = person }
        if !device.isEmpty { p["device"] = device }
        if !status.isEmpty { p["status"] = status }
        if withRemoved { p["removed"] = "1" }
        do {
            let a: Answer = try await model.get("offline", p)
            if my == turn { d = a; problem = "" }
        } catch { if my == turn { problem = error.localizedDescription } }
    }

    func act(_ what: String, _ pick: Pick) async {
        do {
            let r: Done = try await model.post("offline/" + what, pick)
            said = r.message ?? "Done."
        } catch { said = ""; problem = error.localizedDescription }
        await load()
    }

    static func plural(_ n: Int, _ one: String) -> String { "\(n) \(one)\(n == 1 ? "" : "s")" }
    static func count(_ n: Int, _ bytes: Double) -> String { plural(n, "download") + (bytes > 0 ? ", " + fileSize(bytes) : "") }
    static func ago(_ t: Double) -> String {
        if t <= 0 { return "never" }
        let s = max(0, Date.now.timeIntervalSince1970 - t)
        if s < 90 { return "just now" }
        if s < 3600 { return "\(Int((s / 60).rounded())) minutes ago" }
        if s < 86400 * 2 { return plural(Int((s / 3600).rounded()), "hour") + " ago" }
        return plural(Int((s / 86400).rounded()), "day") + " ago"
    }
}

extension Tracked {
    /// What this device is called on the switch.
    static var here: String {
        "This Mac"
    }
}
