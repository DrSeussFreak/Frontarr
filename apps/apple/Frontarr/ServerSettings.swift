import SwiftUI
import UniformTypeIdentifiers

/// Asks after a few in a row that nobody touched.
struct StillWatchingPicker: View {
    @Environment(Model.self) private var model
    var body: some View {
        Picker("Ask “Still watching?”", selection: Binding(
            get: { switch model.prefs["stillWatching"] { case .string("off"): 0; case .number(let n): Int(n); default: 3 } },
            set: { model.keep("stillWatching", $0 == 0 ? .string("off") : .number(Double($0))) })) {
            Text("Never").tag(0)
            ForEach([2, 3, 4, 6], id: \.self) { Text("After \($0) in a row").tag($0) }
        }
    }
}

/// When children can't play anything. Only the owner sets it.
struct BedtimeSettings: View {
    @Environment(Model.self) private var model
    private struct Person: Decodable, Identifiable { var id: Int; var title: String; var restricted, admin: Bool? }
    private struct People: Decodable { var people: [Person] }
    private struct Times: Codable { var from, to: String }
    private struct Info: Decodable { var bedtimes: [String: Times]?; var zone: String? }
    private struct Ask: Encodable { var id: Int; var from, to: String? }
    @State private var kids: [Person]?
    @State private var info: Info?
    @State private var typed: [Int: Times] = [:]
    @State private var note = "Asking Plex…"
    var body: some View {
        Section {
            if let kids, !kids.isEmpty {
                ForEach(kids) { k in
                    let on = info?.bedtimes?["\(k.id)"] != nil
                    HStack {
                        Text(model.person(k.title))
                        if !on { Text("Off").foregroundStyle(.secondary) }
                        Spacer()
                        DatePicker("Bedtime for \(k.title)", selection: time(k.id, \.from), displayedComponents: .hourAndMinute).labelsHidden()
                        Text("to")
                        DatePicker("Morning for \(k.title)", selection: time(k.id, \.to), displayedComponents: .hourAndMinute).labelsHidden()
                        Button(on ? "Save" : "Turn on") { let t = typed[k.id] ?? Self.usual; send(.init(id: k.id, from: t.from, to: t.to)) }
                        if on { Button("Turn off") { send(.init(id: k.id)) } }
                    }
                }
            } else { Text(kids == nil ? note : "No children in your Plex Home. Add one in Plex under Settings → Plex Home, then set a bedtime here.").foregroundStyle(.secondary) }
        } header: { Text("Bedtime") } footer: { Text("Children can’t play anything between these times. They get a warning 5 minutes before, then the player stops." + (info?.zone.map { " Times are in \($0)." } ?? "")) }
        .task(id: model.changes) { await read() }
    }
    private static let usual = Times(from: "20:00", to: "07:00")
    private func read() async {
        do {
            let p: People = try await model.get("people"), i: Info = try await model.get("bedtime")
            info = i
            kids = p.people.filter { $0.restricted == true && $0.admin != true }
            for (k, t) in i.bedtimes ?? [:] { if let id = Int(k) { typed[id] = t } }
        } catch { note = error.localizedDescription }
    }
    private func send(_ a: Ask) { Task { await model.attempt { try await model.tell("bedtime", a) }; await read() } }
    /// "20:00" as a time of day, whatever clock this Mac shows.
    private func time(_ id: Int, _ part: WritableKeyPath<Times, String>) -> Binding<Date> {
        Binding(get: {
            let p = (typed[id] ?? Self.usual)[keyPath: part].split(separator: ":").compactMap { Int($0) }
            return Calendar.current.date(from: DateComponents(year: 2026, month: 1, day: 15, hour: p.first ?? 0, minute: p.last ?? 0)) ?? .now
        }, set: { d in
            let c = Calendar.current.dateComponents([.hour, .minute], from: d)
            var t = typed[id] ?? Self.usual
            t[keyPath: part] = String(format: "%02d:%02d", c.hour ?? 0, c.minute ?? 0); typed[id] = t
        })
    }
}

/// The server's time zone, for dates in smart lists, bedtimes and the log.
struct TimeZoneSettings: View {
    @Environment(Model.self) private var model
    private struct Info: Decodable { var zone, using, fromEnv: String? }
    private struct Ask: Encodable { var zone: String }
    @State private var info: Info?
    var body: some View {
        Section {
            if let i = info {
                let env = i.fromEnv ?? "", zone = i.zone ?? "", here = TimeZone.current.identifier
                Picker("Time zone", selection: Binding(get: { zone }, set: { save($0) })) {
                    Text("Not set (\(env.isEmpty ? "UTC" : env))").tag("")
                    ForEach(Array(Set(TimeZone.knownTimeZoneIdentifiers + [zone]).subtracting([""])).sorted(), id: \.self) { Text($0).tag($0) }
                }
                if here != zone { Button("Use this Mac’s (\(here))") { save(here) } }
            } else { Text("Asking Frontarr…").foregroundStyle(.secondary) }
        } header: { Text("Time zone") } footer: { Text("For dates in smart-list rules, bedtimes and Frontarr’s log.") }
        .task { info = try? await model.get("timezone") }
    }
    private func save(_ z: String) { Task { await model.attempt { info = try await model.ask("timezone", Ask(zone: z)) } } }
}

/// Your own settings as a file, and back to how it all started.
struct KeepACopy: View {
    @Environment(Model.self) private var model
    @State private var asking = false
    var body: some View {
        Section {
            HStack {
                Button("Save my settings to a file…") { save() }
                Button("Load settings…") { load() }
                Button("Reset everything…") { asking = true }
            }
        } header: { Text("Keep a copy") } footer: { Text("Your theme, Home, sidebar and playing choices. The file works in Frontarr on the web, too.") }
        .confirmationDialog("Go back to the original look and order?", isPresented: $asking) {
            Button("Reset everything", role: .destructive) { Task { await put(.object(["themes": model.prefs["themes"] ?? .array([])])) } }
        } message: { Text("Themes you made stay in the list.") }
    }
    private func save() {
        let p = NSSavePanel()
        p.nameFieldStringValue = "frontarr-settings.json"; p.allowedContentTypes = [.json]
        guard p.runModal() == .OK, let u = p.url else { return }
        let e = JSONEncoder(); e.outputFormatting = [.prettyPrinted, .sortedKeys]
        do { try e.encode(model.prefs).write(to: u) } catch { model.notice = error.localizedDescription }
    }
    private func load() {
        let p = NSOpenPanel()
        p.allowedContentTypes = [.json]
        guard p.runModal() == .OK, let u = p.url else { return }
        guard let d = try? Data(contentsOf: u), let v = try? JSONDecoder().decode(JSON.self, from: d), case .object = v else { model.notice = "That isn’t a Frontarr settings file."; return }
        Task { await put(v) }
    }
    private func put(_ v: JSON) async {
        if await model.attempt({ try await model.tell("prefs", v) }) { await model.load(); model.changes += 1 }
    }
}
