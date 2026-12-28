import AppKit
import SwiftUI

// Watch together, remote control from another device, share links and the
// Discord status switch. The server's side is together.go.

struct Room: Decodable {
    struct Member: Decodable, Hashable { var name, device: String; var me: Bool }
    var id, key, title, state, by, what: String
    var byMe: Bool
    var pos, at, now, v: Double
    var members: [Member]
    var link: String?
}
struct RemoteDevice: Decodable, Identifiable {
    struct Playing: Decodable { var key, title, state: String; var pos, duration, at: Double; var live: Bool? }
    var id, name: String
    var me, listening: Bool
    var playing: Playing?
}
struct RemoteDevices: Decodable { var devices: [RemoteDevice]; var now: Double }

@MainActor @Observable final class Together {
    static let shared = Together()
    private(set) var room: Room?
    /// The room's code from the moment Join is pressed, before the room has answered.
    private(set) var code = ""
    @ObservationIgnored weak var video: VideoPlayerModel?
    @ObservationIgnored var open: (PlayRequest) -> Void = { _ in }
    @ObservationIgnored private weak var model: Model?
    @ObservationIgnored private var skew = 0.0 // the server's clock minus ours, ms
    @ObservationIgnored private var quiet = Date.distantPast // until then, what the player does is our own doing
    @ObservationIgnored private var off = 0
    @ObservationIgnored private var gone = 0
    @ObservationIgnored private var settle = false
    @ObservationIgnored private var last: (t: Double, at: Date)?
    @ObservationIgnored private var after = "new" // what was sent before the app opened is not for now
    @ObservationIgnored private var loop: Task<Void, Never>?
    @ObservationIgnored private var begun = false
    private let device = Host.current().localizedName ?? "Mac"

    private struct Refused: LocalizedError { var code: Int; var errorDescription: String? }
    private struct Said: Decodable { var error: String? }
    @ObservationIgnored private let session: URLSession = {
        let c = URLSessionConfiguration.default
        c.timeoutIntervalForRequest = 40
        return URLSession(configuration: c)
    }()
    /// A question the server holds open. Quiet: it doesn't count as somebody being here, so the lock still comes.
    private func held<T: Decodable>(_ path: String, _ q: [String: String] = [:]) async throws -> T {
        guard let model, var c = URLComponents(string: model.address + "/api/" + path) else { throw Refused(code: 0, errorDescription: "That address isn’t valid.") }
        c.queryItems = (q.merging(["name": device]) { $1 }).map { .init(name: $0.key, value: $0.value) }
        c.percentEncodedQuery = c.percentEncodedQuery?.replacingOccurrences(of: "+", with: "%2B")
        var r = URLRequest(url: c.url!)
        r.setValue("1", forHTTPHeaderField: "X-Frontarr-Quiet")
        let (d, resp) = try await session.data(for: r)
        let code = (resp as? HTTPURLResponse)?.statusCode ?? 0
        guard code == 200 else { throw Refused(code: code, errorDescription: (try? JSONDecoder().decode(Said.self, from: d))?.error ?? "Frontarr couldn’t do that just now (error \(code)). Try again in a moment.") }
        return try JSONDecoder().decode(T.self, from: d)
    }

    func start(_ m: Model) {
        model = m
        guard !begun else { return }
        begun = true
        Task { while true { await listen() } }
        Task { while true { try? await Task.sleep(for: .milliseconds(500)); look() } }
    }

    // ---- remote control ----
    private struct Cmd: Codable { var n = 0; var `do`: String; var key: String?; var pos: Double? }
    private struct Cmds: Decodable { var cmds: [Cmd]; var after: Int }
    private func listen() async {
        guard let model, model.me?.signedIn == true, !Lock.shared.shut else { try? await Task.sleep(for: .seconds(4)); return }
        do {
            let r: Cmds = try await held("remote/wait", ["after": after])
            after = String(r.after)
            r.cmds.forEach(obey)
        } catch {
            // An older server doesn't know this: ask seldom.
            let c = (error as? Refused)?.code ?? 0
            try? await Task.sleep(for: .seconds(c == 404 ? 300 : c == 423 || c == 401 ? 15 : 6))
        }
    }
    private func obey(_ c: Cmd) {
        let pos = (c.pos ?? 0) / 1000
        if c.do == "open" { if let k = c.key { open(PlayRequest(key: k, at: pos)) }; return }
        if let v = video, !v.ended {
            switch c.do {
            case "pause": v.player.pause()
            case "play": v.player.play()
            case "stop": v.close()
            case "next": if let n = v.next { v.start(n) }
            case "seek": if !v.isLive { v.go(to: max(0, pos)) }
            case "jump": if !v.isLive { v.go(to: max(0, v.now + pos)) }
            default: break
            }
        } else if let s = model?.sound, s.info != nil {
            switch c.do {
            case "pause": s.pause()
            case "play": s.resume()
            case "stop": s.stop()
            case "next": s.go(1)
            case "seek": s.seek(max(0, pos))
            case "jump": s.seek(max(0, s.time + pos))
            default: break
            }
        }
    }
    func devices() async throws -> RemoteDevices { try await held("remote") }
    func tell(_ id: String, _ what: String, key: String? = nil, pos: Double = 0) async throws {
        try await model?.tell("remote/" + id, Cmd(do: what, key: key, pos: pos.rounded()))
    }

    // ---- share links ----
    private struct Link: Decodable { var url, title: String; var note: String? }
    func share(_ key: String, at: Double = 0) async {
        guard let model else { return }
        await model.attempt {
            let l: Link = try await model.get("share/" + key, at >= 1 ? ["t": String(Int(at))] : [:])
            Self.copy(l.url)
            model.notice = "Link to \(l.title) copied. " + (l.note ?? "It opens for anyone who signs in to this Frontarr.")
        }
    }
    static func copy(_ s: String) { NSPasteboard.general.clearContents(); NSPasteboard.general.setString(s, forType: .string) }

    // ---- watch together ----
    private struct Change: Encodable { var key, state, what: String?; var pos: Double; var duration = 0.0 }
    private var at: Double { // where the room is now, seconds
        guard let r = room else { return 0 }
        return (r.pos + (r.state == "playing" ? Date.now.timeIntervalSince1970 * 1000 + skew - r.at : 0)) / 1000
    }
    private func hush(_ s: Double) { quiet = Date.now.addingTimeInterval(s); last = nil }

    func begin(_ v: VideoPlayerModel) async {
        guard let model else { return }
        await model.attempt {
            let r: Room = try await model.post("together", Change(key: v.key, state: v.player.rate > 0 ? "playing" : "paused", pos: (v.now * 1000).rounded(), duration: v.total * 1000))
            code = r.id
            take(r)
            hush(1.5)
            follow(r.id)
        }
    }
    /// A code, or a whole link with one in it.
    func join(_ text: String) {
        var c = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if let r = c.range(of: "together/") { c = String(c[r.upperBound...]) }
        c = c.uppercased().filter { $0.isLetter || $0.isNumber }
        guard !c.isEmpty, c != room?.id else { return }
        if room != nil { leave(silent: true) }
        code = c
        follow(c)
    }
    private func follow(_ id: String) {
        off = 0; gone = 0; settle = false
        loop?.cancel()
        loop = Task {
            var misses = 0
            while !Task.isCancelled, code == id {
                do {
                    let was = room
                    let r: Room = try await held("together/" + id, was.map { ["v": String(Int($0.v))] } ?? [:])
                    guard !Task.isCancelled, code == id else { return }
                    misses = 0
                    let mine = room
                    // Someone coming or going is news too, but nothing for the player to do.
                    let acted = mine == nil || r.at != mine!.at
                    if r.v != mine?.v { take(r); if acted, mine == nil || !r.byMe { obey(r, first: mine == nil) } }
                } catch {
                    guard !Task.isCancelled, code == id else { return }
                    misses += 1
                    let c = (error as? Refused)?.code ?? 0
                    if c == 404 || c == 403 || c == 409 || misses > 6 {
                        leave(silent: true)
                        model?.notice = c > 0 ? error.localizedDescription : "The room can’t be reached. You’ve left it."
                        return
                    }
                    try? await Task.sleep(for: .seconds(3))
                }
            }
        }
    }
    private func take(_ r: Room) {
        skew = r.now - Date.now.timeIntervalSince1970 * 1000
        var n = r
        if n.link == nil { n.link = room?.link }
        room = n
    }
    /// What happened last, for a line in the player.
    private(set) var news = ""
    private func say(_ s: String) {
        news = s
        Task { try? await Task.sleep(for: .seconds(4)); if news == s { news = "" } }
    }
    private func obey(_ r: Room, first: Bool) {
        let to = max(0, at)
        guard let v = video, !v.ended, v.key == r.key else {
            hush(6); settle = true
            open(PlayRequest(key: r.key, at: to))
            return
        }
        hush(2)
        if r.state == "paused" { v.player.pause() } else if v.player.rate == 0 { v.player.play() }
        if abs(v.now - to) > (r.state == "paused" ? 0.3 : 0.6) { v.go(to: to) }
        if !first {
            switch r.what {
            case "paused": say("\(r.by) paused.")
            case "played": say("\(r.by) pressed play.")
            case "jumped": say("\(r.by) jumped to \(clock(to)).")
            case "chose": say("\(r.by) chose \(r.title).")
            default: break
            }
        }
    }
    private func send(_ v: VideoPlayerModel, _ what: String, key: String? = nil) {
        guard let model, let id = room?.id else { return }
        let state = v.player.rate > 0 ? "playing" : "paused", pos = (v.now * 1000).rounded()
        hush(2.5); off = 0
        // Until the answer comes, take it as said, or the next look would undo it.
        room?.state = state; room?.pos = pos; room?.at = Date.now.timeIntervalSince1970 * 1000 + skew
        if let key { room?.key = key }
        Task {
            await model.attempt {
                let r: Room = try await model.post("together/" + id, Change(key: key, state: state, what: what, pos: pos, duration: v.total * 1000))
                if self.room?.id == r.id { self.take(r) }
            }
        }
    }
    func leave(silent: Bool = false) {
        let id = code, playing = video.map { !$0.ended } ?? false
        room = nil; code = ""; news = ""
        loop?.cancel(); loop = nil
        if !id.isEmpty, let model { Task { try? await model.delete("together/" + id) } }
        if !silent { model?.notice = playing ? "You left the room. Your player carries on by itself." : "You left the room." }
    }
    func reopen() { if let r = room { obey(r, first: true) } }
    /// The player reports its place by the film's own clock, which stands still
    /// while it is paused. So a pause, a jump and a long pause are reported from here.
    private var told: (v: ObjectIdentifier, paused: Bool, t: Double, at: Date, sent: Date)?
    private func report(_ v: VideoPlayerModel) {
        guard v.info != nil, v.message == nil else { return }
        let paused = v.player.rate == 0, now = v.now, id = ObjectIdentifier(v)
        guard let l = told, l.v == id else { told = (id, paused, now, .now, .now); return }
        let moved = abs(now - l.t - (l.paused ? 0 : Date.now.timeIntervalSince(l.at))) > 3
        let send = paused != l.paused || moved || (paused && Date.now.timeIntervalSince(l.sent) > 10)
        if send { v.report(paused ? "paused" : "playing") }
        told = (id, paused, now, .now, send ? .now : l.sent)
    }
    /// Twice a second: is this person doing something the room should hear of?
    private func look() {
        if let v = video, !v.ended { report(v) }
        guard let r = room else { return }
        guard let v = video, !v.ended else {
            if Date.now > quiet { gone += 1; if gone >= 3 { gone = 0; leave() } }
            return
        }
        gone = 0
        if v.speed != 1 { v.speed = 1 } // everyone at the same speed
        guard Date.now > quiet, v.message == nil, v.info != nil, v.upNext == nil else { last = nil; return }
        if v.key != r.key { send(v, "chose", key: v.key); return }
        let paused = v.player.timeControlStatus == .paused, now = v.now
        if settle { // just opened for the room: line it up now that it plays
            settle = false
            if r.state == "paused" { v.player.pause() } else if paused { v.player.play() }
            if abs(now - at) > 0.6 { v.go(to: max(0, at)) }
            hush(2.5)
            return
        }
        // A jump goes back, or further ahead than the time that passed. A stall does neither.
        if let l = last, now < l.t - 1.5 || now > l.t + Date.now.timeIntervalSince(l.at) + 1.5 { send(v, "jumped"); return }
        last = (now, .now)
        if paused != (r.state == "paused") {
            off += 1
            if off >= 2 { send(v, paused ? "paused" : "played") }
            return
        }
        off = 0
        // Drifted apart (a slow connection, a stall): catch up quietly.
        if !paused, abs(now - at) > 4, at < v.total - 2 { v.go(to: at); hush(3) }
    }
}

/// In the player: start a room, or see its code and who is in it.
struct TogetherButton: View {
    let v: VideoPlayerModel
    @State private var showing = false
    private var t: Together { .shared }
    var body: some View {
        if !v.isLive {
            if !t.news.isEmpty { Text(t.news).font(.callout).foregroundStyle(.secondary) }
            Button { if t.room == nil { Task { await t.begin(v); showing = t.room != nil } } else { showing = true } } label: {
                if let r = t.room { Label("Together (\(r.members.count))", systemImage: "person.2.fill").labelStyle(.titleAndIcon) } else { Label("Watch together", systemImage: "person.2") }
            }.help(t.room == nil ? "Watch together with someone else" : "Watching together: the code, the link and who is here")
                .popover(isPresented: $showing) { RoomView { showing = false }.padding(18).frame(width: 360) }
            Button("Share", systemImage: "square.and.arrow.up") { Task { await t.share(v.key, at: v.now) } }.help("Copy a link to this moment")
        }
    }
}

struct RoomView: View {
    var done: () -> Void = {}
    private var t: Together { .shared }
    var body: some View {
        if let r = t.room {
            VStack(alignment: .leading, spacing: 12) {
                Text("Watching together").font(.headline)
                Text("Anyone who signs in to this Frontarr can join with this code or link. Pause, play or jump, and it happens for everyone.").foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                Text(r.id).font(.system(size: 34, weight: .bold, design: .monospaced)).textSelection(.enabled).accessibilityLabel("Room code " + r.id.map(String.init).joined(separator: " "))
                HStack {
                    if let l = r.link { Button("Copy the link") { Together.copy(l) }.mainButton() }
                    Button("Leave the room") { t.leave(); done() }
                }
                ForEach(r.members, id: \.self) { m in Label("\(m.name) on \(m.device)\(m.me ? " (you)" : "")", systemImage: "person") }
            }
        }
    }
}

struct TogetherPage: View {
    @State private var code = ""
    private var t: Together { .shared }
    var body: some View {
        Form {
            Section { Text("Watch the same film or episode with someone else, each on your own screen. When one of you pauses, plays or jumps, it happens for everyone.") }
            if let r = t.room {
                Section("Room \(r.id)") { Text(r.title); RoomView(); Button("Open the player") { t.reopen() } }
            } else if !t.code.isEmpty { Section { ProgressView("Joining room \(t.code)…") } }
            Section("Join a room") {
                HStack {
                    TextField("Room code or link", text: $code).onSubmit(join)
                    Button("Join", action: join).disabled(code.trimmingCharacters(in: .whitespaces).isEmpty)
                }
            }
            Section("Start a room") { Text("Play something, then choose Watch together at the top of the player. You get a code and a link to send.") }
        }.formStyle(.grouped)
    }
    func join() { t.join(code); code = "" }
}

struct RemotePage: View {
    @Environment(Model.self) private var model
    @State private var list: RemoteDevices?
    @State private var problem: String?
    @State private var skew = 0.0
    var body: some View {
        Form {
            Section { Text("Your devices that have Frontarr open, and what each is playing. Pause, jump or stop one from here.") }
            if let problem { Section { Text(problem) } }
            ForEach(list?.devices ?? []) { d in Section(d.name + (d.me ? " (this one)" : "")) { row(d) } }
            if let l = list, !l.devices.contains(where: { !$0.me }) { Section { Text("No other device is open. Open Frontarr on your TV, phone or another computer, signed in as you, and it appears here.") } }
        }.formStyle(.grouped)
            .task {
                while !Task.isCancelled {
                    await refresh()
                    try? await Task.sleep(for: .seconds(2))
                }
            }
    }
    func refresh() async {
        do { let l = try await Together.shared.devices(); skew = l.now - Date.now.timeIntervalSince1970 * 1000; list = l; problem = nil } catch { if !Task.isCancelled { problem = error.localizedDescription } }
    }
    @ViewBuilder func row(_ d: RemoteDevice) -> some View {
        if let p = d.playing {
            Text((p.state == "paused" ? "Paused: " : "Playing: ") + p.title)
            if !d.me, d.listening {
                if p.live != true, p.duration > 0 { RemoteSeek(d: d, p: p, skew: skew) { act(d, "seek", $0 * 1000) } }
                HStack {
                    Button(p.state == "paused" ? "Play" : "Pause") { act(d, p.state == "paused" ? "play" : "pause") }.mainButton()
                    if p.live != true { Button("−10 s") { act(d, "jump", -10000) }; Button("+30 s") { act(d, "jump", 30000) }; Button("Next") { act(d, "next") } }
                    Button("Stop") { act(d, "stop") }
                }
            } else if !d.me { Text("Frontarr is closed there, or older than this one, so it can’t be told what to do.").foregroundStyle(.secondary) }
        } else { Text("Nothing is playing.").foregroundStyle(.secondary) }
    }
    func act(_ d: RemoteDevice, _ what: String, _ pos: Double = 0) {
        Task { await model.attempt { try await Together.shared.tell(d.id, what, pos: pos) }; try? await Task.sleep(for: .milliseconds(500)); await refresh() }
    }
}
private struct RemoteSeek: View {
    let d: RemoteDevice
    let p: RemoteDevice.Playing
    let skew: Double
    let go: (Double) -> Void
    @State private var drag: Double?
    var body: some View {
        TimelineView(.periodic(from: .now, by: 1)) { c in
            let total = p.duration / 1000, now = min(total, max(0, (p.pos + (p.state == "playing" ? c.date.timeIntervalSince1970 * 1000 + skew - p.at : 0)) / 1000))
            HStack {
                Slider(value: Binding(get: { drag ?? now }, set: { drag = $0 }), in: 0...total) { on in if !on, let t = drag { go(t); drag = nil } }.accessibilityLabel("Position on \(d.name)")
                Text(clock(drag ?? now) + " / " + clock(total)).monospacedDigit().foregroundStyle(.secondary)
            }
        }
    }
}

/// On a title: a link, and starting it on another device.
struct ShareItems: View {
    @Environment(Model.self) private var model
    let key: String
    let next: Card?
    @State private var others: [RemoteDevice]?
    var body: some View {
        Button("Copy a link", systemImage: "square.and.arrow.up") { Task { await Together.shared.share(key) } }
        if let n = next {
            Button("Play on another device…", systemImage: "tv.and.mediabox") {
                Task { await model.attempt {
                    let l = try await Together.shared.devices().devices.filter { !$0.me && $0.listening }
                    guard !l.isEmpty else { model.notice = "No other device has Frontarr open. Open it there, signed in as you, and try again."; return }
                    let a = NSAlert()
                    a.messageText = "Play on another device"
                    a.informativeText = n.type == "episode" ? "\(n.show ?? "") · \(n.detail)" : n.title
                    let pick = NSPopUpButton(frame: NSRect(x: 0, y: 0, width: 260, height: 26))
                    l.enumerated().forEach { pick.addItem(withTitle: $1.name + (l.prefix($0).contains { x in x.name == l[pick.numberOfItems].name } ? " (\($0 + 1))" : "")) }
                    a.accessoryView = pick
                    a.addButton(withTitle: "Play there"); a.addButton(withTitle: "Cancel")
                    guard a.runModal() == .alertFirstButtonReturn, l.indices.contains(pick.indexOfSelectedItem) else { return }
                    try await Together.shared.tell(l[pick.indexOfSelectedItem].id, "open", key: n.key, pos: n.offset ?? 0)
                } }
            }
        }
    }
}

/// Settings: whether this person's watching shows in Discord. The channel is chosen on the web.
struct DiscordStatus: View {
    @Environment(Model.self) private var model
    private struct Status: Decodable { var paired, on, owner: Bool; var channel, channelName: String }
    private struct Set: Encodable { var on: Bool }
    @State private var s: Status?
    var body: some View {
        Group {
            if let s, s.paired {
                Section {
                    Toggle("Show what I’m watching in Discord", isOn: Binding(get: { s.on }, set: { on in Task { await model.attempt { self.s = try await model.post("status", Set(on: on)) as Status } } })).disabled(s.channel.isEmpty)
                } header: { Text("Discord status") } footer: {
                    Text(s.channel.isEmpty ? (s.owner ? "Choose the Discord channel in Frontarr in a browser, under Customize." : "The owner hasn’t chosen a Discord channel yet.") : "Shown in \(s.channelName.isEmpty ? "Discord" : s.channelName) while you watch, and taken away when you stop.")
                }
            }
        }.task { s = try? await model.get("status") }
    }
}
