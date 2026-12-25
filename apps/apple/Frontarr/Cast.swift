import Network
import Security
import SwiftUI

// Films and episodes on a Chromecast. Google has no library for the Mac, so
// the few messages needed are written here: a TLS connection to the
// Chromecast, and small parcels of JSON over it. The Chromecast fetches the
// video from the server by itself, with an address that opens that one title.

/// One parcel: who it's from, who it's for, what it's about, and its JSON.
/// In Google's "protocol buffers" form, of which only these six fields are used.
struct CastParcel: Equatable {
    var from = "sender-0", to = "receiver-0", about = "", text = ""

    static func number(_ n: Int) -> Data {
        var d = Data(), v = UInt64(max(0, n))
        repeat { let b = UInt8(v & 0x7f); v >>= 7; d.append(v == 0 ? b : b | 0x80) } while v != 0
        return d
    }
    /// Ready to send: its length in four bytes, then the parcel.
    var data: Data {
        var d = Data([0x08, 0]) // the first version of the format
        for (tag, s) in [(0x12, from), (0x1a, to), (0x22, about)] { let u = Data(s.utf8); d.append(UInt8(tag)); d += Self.number(u.count) + u }
        let u = Data(text.utf8)
        d += [0x28, 0, 0x32]; d += Self.number(u.count) + u
        let n = UInt32(d.count)
        return Data([UInt8(n >> 24), UInt8(n >> 16 & 255), UInt8(n >> 8 & 255), UInt8(n & 255)]) + d
    }
    init(from: String = "sender-0", to: String = "receiver-0", about: String, text: String) { (self.from, self.to, self.about, self.text) = (from, to, about, text) }
    /// nil when it isn't one, or is one that carries no words.
    init?(_ raw: Data) {
        let d = [UInt8](raw)
        var i = 0, words = false
        func number() -> Int? {
            var v: UInt64 = 0, shift: UInt64 = 0
            while i < d.count, shift < 64 { let b = d[i]; i += 1; v |= UInt64(b & 0x7f) << shift; if b & 0x80 == 0 { return Int(exactly: v) }; shift += 7 }
            return nil
        }
        while i < d.count {
            guard let tag = number() else { return nil }
            switch tag & 7 {
            case 0: guard number() != nil else { return nil }
            case 1: i += 8
            case 5: i += 4
            case 2:
                guard let n = number(), n <= d.count - i else { return nil }
                let s = String(decoding: d[i..<i + n], as: UTF8.self)
                i += n
                switch tag >> 3 { case 2: from = s; case 3: to = s; case 4: about = s; case 6: text = s; words = true; default: break }
            default: return nil
            }
        }
        guard i == d.count, words else { return nil }
    }
}

/// The connection itself. It says what arrives and when it's over.
@MainActor final class CastLink {
    private let c: NWConnection
    private var waiting = Data()
    private var over = false
    private var beat: Task<Void, Never>?
    private var heard = Date.now
    var got: (CastParcel, [String: Any]) -> Void = { _, _ in }
    var opened: () -> Void = {}
    var closed: () -> Void = {}
    static let system = "urn:x-cast:com.google.cast.tp."

    init(_ e: NWEndpoint) {
        let tls = NWProtocolTLS.Options()
        // Every Chromecast signs its own certificate, so there's nothing to compare
        // it with. All it is ever told is the address of the one title to play.
        sec_protocol_options_set_verify_block(tls.securityProtocolOptions, { _, _, yes in yes(true) }, .main)
        let p = NWParameters(tls: tls)
        (p.defaultProtocolStack.internetProtocol as? NWProtocolIP.Options)?.version = .v4
        c = NWConnection(to: e, using: p)
    }
    func start() {
        c.stateUpdateHandler = { [weak self] s in MainActor.assumeIsolated {
            guard let self else { return }
            switch s {
            case .ready:
                self.heard = .now
                self.send("connection", ["type": "CONNECT"])
                self.beat = Task { [weak self] in
                    while !Task.isCancelled {
                        try? await Task.sleep(for: .seconds(5))
                        guard let self, !Task.isCancelled else { return }
                        if Date.now.timeIntervalSince(self.heard) > 20 { return self.end(tell: true) }
                        self.send("heartbeat", ["type": "PING"])
                    }
                }
                self.read(); self.opened()
            case .failed: self.end(tell: true)
            default: break
            }
        } }
        c.start(queue: .main)
        // One that's switched off never answers.
        Task { [weak self] in try? await Task.sleep(for: .seconds(10)); if let self, self.beat == nil { self.end(tell: true) } }
    }
    private func read() {
        c.receive(minimumIncompleteLength: 1, maximumLength: 1 << 16) { [weak self] d, _, done, e in MainActor.assumeIsolated {
            guard let self, !self.over else { return }
            if let d { self.waiting += d }
            while self.waiting.count >= 4 {
                let n = self.waiting.prefix(4).reduce(0) { $0 << 8 | Int($1) }
                if n > 1 << 20 { return self.end(tell: true) }
                guard self.waiting.count >= 4 + n else { break }
                let one = Data(self.waiting.dropFirst(4).prefix(n))
                self.waiting = Data(self.waiting.dropFirst(4 + n))
                self.heard = .now
                guard let p = CastParcel(one), let j = try? JSONSerialization.jsonObject(with: Data(p.text.utf8)) as? [String: Any] else { continue }
                if p.about == Self.system + "heartbeat" { if j["type"] as? String == "PING" { self.send("heartbeat", ["type": "PONG"], to: p.from) } } else { self.got(p, j) }
                if self.over { return }
            }
            if done || e != nil { self.end(tell: true) } else { self.read() }
        } }
    }
    func send(_ about: String, _ j: [String: Any], to: String = "receiver-0") {
        guard !over, let d = try? JSONSerialization.data(withJSONObject: j) else { return }
        c.send(content: CastParcel(to: to, about: about.hasPrefix("urn:") ? about : Self.system + about, text: String(decoding: d, as: UTF8.self)).data, completion: .idempotent)
    }
    /// This Mac's own address, as the Chromecast sees it.
    var mine: String? {
        guard case .hostPort(let h, _) = c.currentPath?.localEndpoint, case .ipv4(let a) = h else { return nil }
        return a.rawValue.map(String.init).joined(separator: ".")
    }
    func end(tell: Bool = false) {
        guard !over else { return }
        over = true; beat?.cancel()
        // What was just sent still goes out.
        c.send(content: nil, contentContext: .finalMessage, isComplete: true, completion: .contentProcessed { [c] _ in c.cancel() })
        if tell { closed() }
    }
}

@MainActor @Observable final class Cast {
    static let shared = Cast()
    struct Device: Identifiable { var id, name, model: String; var at: NWEndpoint }
    /// Those on this network that have a screen. Looked for only while the list is open.
    var found: [Device] = []
    /// The name of the one in use, or empty.
    private(set) var device = ""
    private(set) var connecting = ""
    var on: Bool { !device.isEmpty }
    private(set) var info: PlayInfo?
    private(set) var title = ""
    private(set) var message = ""
    private(set) var playing = false
    /// In seconds.
    private(set) var time = 0.0
    private(set) var upNext: Card?
    private(set) var asking = false
    private(set) var countdown = 0
    private(set) var volume = 1.0
    var quality = ""
    var version = 0
    var total: Double { (info?.duration ?? 0) / 1000 }
    var next: Card? { queue.first ?? info?.next }
    var skip: Marker? { let t = time * 1000; return info?.markers?.first { ["intro", "credits"].contains($0.type) && t >= $0.startTimeOffset && t < $0.endTimeOffset - 1000 } }

    @ObservationIgnored weak var model: Model?
    @ObservationIgnored private var browser: NWBrowser?
    @ObservationIgnored private var link: CastLink?
    @ObservationIgnored private var app = "" // the player on the Chromecast: its address and its own number
    @ObservationIgnored private var appSession = ""
    @ObservationIgnored private var media = 0
    @ObservationIgnored private var asks = 0
    @ObservationIgnored private var loading = 0 // the number of the load being waited for
    @ObservationIgnored private var loaded = false
    @ObservationIgnored private var key = ""
    @ObservationIgnored private var who = ""
    @ObservationIgnored private var queue: [Card] = []
    @ObservationIgnored private var from = 0
    @ObservationIgnored private var session = ""
    @ObservationIgnored private var base = 0.0
    @ObservationIgnored private var spot = 0.0 // where it said it was, and when it said so
    @ObservationIgnored private var spotAt = Date.now
    @ObservationIgnored private var job: Task<Void, Never>?
    @ObservationIgnored private var count: Task<Void, Never>?
    @ObservationIgnored private var ticking: Task<Void, Never>?
    /// While it plays, macOS neither slows this app down behind other windows nor puts the Mac, which may be the server, to sleep.
    @ObservationIgnored private var awake: NSObjectProtocol?
    private static let player = "CC1AD845" // Google's own, on every Chromecast
    private static let mediaTalk = "urn:x-cast:com.google.cast.media", receiver = "urn:x-cast:com.google.cast.receiver"

    func look(_ yes: Bool) {
        if !yes { browser?.cancel(); browser = nil; return }
        guard browser == nil else { return }
        let b = NWBrowser(for: .bonjourWithTXTRecord(type: "_googlecast._tcp", domain: nil), using: .init())
        b.browseResultsChangedHandler = { [weak self] r, _ in MainActor.assumeIsolated {
            self?.found = r.compactMap { x in
                guard case .bonjour(let t) = x.metadata else { return nil }
                // "ca" says what it can do; the first bit is a picture. Speakers have none.
                if let ca = t["ca"].flatMap({ Int($0) }), ca & 1 == 0 { return nil }
                return Device(id: t["id"] ?? "\(x.endpoint)", name: t["fn"] ?? "Chromecast", model: t["md"] ?? "", at: x.endpoint)
            }.sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
        } }
        b.start(queue: .main)
        browser = b
    }

    func connect(_ e: NWEndpoint, name: String) {
        if on || link != nil { leave() }
        connecting = name
        let l = CastLink(e)
        link = l
        l.opened = { [weak self] in self?.ask(Self.receiver, ["type": "LAUNCH", "appId": Self.player]) }
        l.got = { [weak self, weak l] p, j in if let self, self.link === l { self.got(p, j) } }
        l.closed = { [weak self, weak l] in
            guard let self, self.link === l else { return }
            self.model?.notice = self.on ? "The connection to \(name) was lost. It may still be playing there." : "\(name) didn’t answer. Check that it’s on and on the same Wi-Fi."
            self.gone()
        }
        l.start()
    }
    @discardableResult private func ask(_ about: String, _ j: [String: Any], to: String = "receiver-0") -> Int {
        asks += 1
        link?.send(about, j.merging(["requestId": asks]) { $1 }, to: to)
        return asks
    }
    private func tell(_ j: [String: Any]) { if media > 0 { ask(Self.mediaTalk, j.merging(["mediaSessionId": media]) { $1 }, to: app) } }

    private func got(_ p: CastParcel, _ j: [String: Any]) {
        switch j["type"] as? String {
        case "RECEIVER_STATUS":
            let s = j["status"] as? [String: Any]
            if let v = (s?["volume"] as? [String: Any])?["level"] as? Double { volume = v }
            let a = (s?["applications"] as? [[String: Any]])?.first { $0["appId"] as? String == Self.player }
            if let a, app.isEmpty, let t = a["transportId"] as? String {
                app = t; appSession = a["sessionId"] as? String ?? ""
                link?.send("connection", ["type": "CONNECT"], to: t)
                device = connecting; connecting = ""
                awake = ProcessInfo.processInfo.beginActivity(options: .userInitiated, reason: "Playing on a Chromecast")
                tick()
            } else if !app.isEmpty, a?["transportId"] as? String != app { gone() } // someone else took it, or it was stopped there
        case "LAUNCH_ERROR": model?.notice = "\(connecting) couldn’t start its player. Try again."; gone()
        case "CLOSE": if p.from == app { gone() }
        case "MEDIA_STATUS":
            guard let s = (j["status"] as? [[String: Any]])?.first else { return }
            let mine = j["requestId"] as? Int == loading && loading > 0
            if let n = s["mediaSessionId"] as? Int { if mine { media = n; loading = 0; loaded = true } else if n != media { return } }
            guard loaded else { return }
            heard(s, first: mine)
        case "LOAD_FAILED", "LOAD_CANCELLED", "INVALID_REQUEST": if loading > 0, j["requestId"] as? Int == loading { loading = 0; if j["type"] as? String != "LOAD_CANCELLED" { failed() } }
        default: break
        }
    }
    private func heard(_ s: [String: Any], first: Bool) {
        if let t = s["currentTime"] as? Double { spot = t; spotAt = .now }
        let was = playing, state = s["playerState"] as? String
        playing = state == "PLAYING"
        message = state == "BUFFERING" || state == "LOADING" ? "Loading…" : ""
        // Plex may list the whole film instead of what's left of it.
        if base > 0, let d = (s["media"] as? [String: Any])?["duration"] as? Double, d > total - base + 60 { let t = base; base = 0; seek(t) }
        place()
        if was != playing || first { report(playing ? "playing" : "paused") }
        guard state == "IDLE" else { return }
        switch s["idleReason"] as? String {
        case "FINISHED": finished()
        case "ERROR": failed()
        // Something else was sent to it, or it was stopped with another remote.
        case "CANCELLED", "INTERRUPTED": report("stopped"); clear()
        default: break
        }
    }
    private func place() { if loaded { time = base + spot + (playing ? Date.now.timeIntervalSince(spotAt) : 0); if total > 0 { time = min(time, total) } } }
    private func tick() {
        ticking?.cancel()
        ticking = Task { [weak self] in
            var n = 0
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(1))
                guard let self, !Task.isCancelled else { return }
                self.place(); n += 1
                if self.loaded, n % 10 == 0 { self.report(self.playing ? "playing" : "paused"); self.tell(["type": "GET_STATUS"]) }
                guard self.playing else { continue }
                if SleepTimer.shared.due { self.pause(); self.model?.notice = "The sleep timer stopped this." }
                switch Bedtime.shared.check() {
                case .warn(let n): self.model?.notice = "Bedtime in \(n) minutes."
                case .stop: self.leave(); self.model?.notice = "It’s bedtime now. Good night!"
                case nil: break
                }
            }
        }
    }
    private func clear() { info = nil; title = ""; message = ""; playing = false; time = 0; loaded = false; loading = 0; media = 0; upNext = nil; asking = false; key = ""; queue = [] }
    private func gone() {
        let was = on
        place(); report("stopped")
        job?.cancel(); count?.cancel(); ticking?.cancel()
        if let a = awake { ProcessInfo.processInfo.endActivity(a); awake = nil }
        link?.end(); link = nil; app = ""; appSession = ""; device = ""; connecting = ""
        clear()
        if was { changed() }
    }
    private func changed() { let m = model; Task { try? await Task.sleep(for: .milliseconds(700)); m?.changes += 1 } }
    /// Stops the video and lets go of the Chromecast.
    func leave() {
        if !appSession.isEmpty { ask(Self.receiver, ["type": "STOP", "sessionId": appSession]) }
        gone()
    }

    private func failed() {
        let direct = info?.direct == true
        loaded = false; playing = false
        // A file it should have opened but couldn't: let Plex convert it.
        if direct, quality.isEmpty { quality = "1080"; load(at: time) } else { message = "This couldn’t be played on \(device). Try a lower quality." }
    }
    private var me: String { (model?.address ?? "") + " " + (model?.me?.name ?? "") }
    func start(_ p: PlayRequest) {
        if loaded { report("stopped") }
        count?.cancel(); upNext = nil; asking = false
        key = p.key; queue = p.queue; from = p.from; quality = model?.prefs["quality"]?.text ?? ""; version = 0; who = me; session = newSession(); info = nil; title = ""
        load(at: p.at)
    }
    private struct Ask: Encodable { var session, quality: String; var offset, version, from: Int }
    func load(at: Double) {
        job?.cancel()
        loaded = false; loading = 0; playing = false; time = at; message = "Starting…"
        guard let model else { return }
        job = Task {
            do {
                let i: PlayInfo = try await model.post("cast/" + key, Ask(session: session, quality: quality, offset: Int(at), version: version, from: from))
                let root = await Self.reachable(model.address, mine: link?.mine)
                guard !Task.isCancelled, on else { return }
                info = i
                Bedtime.shared.from(i.bedtimeIn)
                let show = i.show ?? "", number = "S\(i.season ?? 0) E\(i.episode ?? 0)", direct = i.direct == true
                title = show.isEmpty ? i.title : "\(show) · \(number) · \(i.title)"
                base = direct ? 0 : at; spot = direct ? at : 0; spotAt = .now
                var words: [String: Any] = ["metadataType": show.isEmpty ? 1 : 2, "title": show.isEmpty ? i.title : show]
                if !show.isEmpty { words["subtitle"] = "\(number) · \(i.title)" }
                if let p = i.picture, !p.isEmpty { words["images"] = [["url": root + p]] }
                loading = ask(Self.mediaTalk, ["type": "LOAD", "sessionId": appSession, "autoplay": true, "currentTime": direct ? at : 0,
                    "media": ["contentId": root + i.url, "contentUrl": root + i.url, "streamType": "BUFFERED", "contentType": i.mime ?? "video/mp4", "metadata": words] as [String: Any]], to: app)
            } catch { if !Task.isCancelled { message = error.localizedDescription } }
        }
    }
    /// The server's address as a Chromecast can use it. "This Mac" means
    /// something else over there, and it asks Google for names, not the router.
    nonisolated static func reachable(_ address: String, mine: String?) async -> String {
        guard var u = URLComponents(string: address), u.scheme == "http", let h = u.host else { return address }
        if h == "localhost" || h == "::1" || h == "[::1]" || h.hasPrefix("127.") { guard let mine else { return address }; u.host = mine; return u.string ?? address }
        return await Task.detached {
            var hints = addrinfo(), r: UnsafeMutablePointer<addrinfo>?
            hints.ai_family = AF_INET; hints.ai_socktype = SOCK_STREAM
            guard getaddrinfo(h, nil, &hints, &r) == 0, let a = r else { return address }
            defer { freeaddrinfo(r) }
            var b = [CChar](repeating: 0, count: Int(NI_MAXHOST))
            guard getnameinfo(a.pointee.ai_addr, a.pointee.ai_addrlen, &b, socklen_t(b.count), nil, 0, NI_NUMERICHOST) == 0 else { return address }
            let ip = String(cString: b), n = ip.split(separator: ".").compactMap { Int($0) }
            // A name this Mac knows as itself.
            if ip.hasPrefix("127.") { if let mine { u.host = mine; return u.string ?? address }; return address }
            guard n.count == 4, n[0] == 10 || n[0] == 192 && n[1] == 168 || n[0] == 172 && (16...31).contains(n[1]) else { return address }
            u.host = ip
            return u.string ?? address
        }.value
    }

    func pause() { tell(["type": "PAUSE"]) }
    func toggle() { tell(["type": playing ? "PAUSE" : "PLAY"]) }
    private func seek(_ t: Double) { spot = t; spotAt = .now; tell(["type": "SEEK", "currentTime": t]) }
    func go(to t: Double) {
        let t = min(max(0, t), max(0, total - 1))
        if !loaded || t < base { return load(at: t) }
        time = t; seek(t - base)
    }
    func skipNow() { guard let s = skip else { return }; if s.type == "credits", let n = next { play(n) } else { go(to: s.endTimeOffset / 1000) } }
    func loud(_ v: Double) { volume = v; ask(Self.receiver, ["type": "SET_VOLUME", "volume": ["level": v]]) }
    private struct Choice: Encodable { var key: String; var part: Int; var audio, subtitles: Int? }
    func choose(audio: Int? = nil, subtitles: Int? = nil) {
        guard let part = info?.part, let model else { return }
        let t = time, k = key
        Task { if await model.attempt({ try await model.tell("tracks", Choice(key: k, part: part, audio: audio, subtitles: subtitles)) }), k == key { load(at: t) } }
    }

    private func finished() {
        time = total; report("stopped")
        loaded = false; playing = false
        guard let model, !SleepTimer.shared.takeEnd(), let n = next, model.prefs["autoplay"]?.flag != false else { clear(); return changed() }
        let after = Idle.shared.after(model.prefs)
        Idle.shared.run += 1
        asking = after > 0 && Idle.shared.run >= after
        upNext = n; countdown = asking ? 60 : 8
        count?.cancel()
        count = Task {
            while countdown > 0 { try? await Task.sleep(for: .seconds(1)); if Task.isCancelled { return }; countdown -= 1 }
            if asking { Idle.shared.run = 0; leave() } else { play(n) }
        }
    }
    func play(_ c: Card) {
        let queued = queue.first == c
        start(PlayRequest(key: c.key, at: queued ? 0 : (c.offset ?? 0) / 1000, queue: queued ? Array(queue.dropFirst()) : queue, from: from))
    }
    func keepWatching() { Idle.shared.run = 0; if let n = upNext { play(n) } }

    private func report(_ state: String) {
        // Someone else is using the app now: this isn't theirs.
        guard let model, let info, !key.isEmpty, who == me else { return }
        let p = Progress(key: key, session: session, state: state, time: Int(time * 1000), duration: Int(info.duration))
        Task { try? await model.tell("progress", p) }
    }
}

/// "Cast", in the toolbar and over a playing video.
struct CastButton: View {
    @Environment(Model.self) private var model
    @State private var open = false
    private var cast: Cast { .shared }
    var body: some View {
        Button(cast.on ? "Casting" : "Cast", systemImage: cast.on ? "tv.fill" : "tv") { open = true }
            .help("Play films and episodes on a Chromecast")
            .popover(isPresented: $open, arrowEdge: .bottom) {
                VStack(alignment: .leading, spacing: 10) {
                    if cast.on {
                        Text("Playing on \(cast.device)").font(.headline)
                        Text("Films and episodes you start here play there.").foregroundStyle(.secondary)
                        Button("Stop casting") { open = false; cast.leave() }
                    } else {
                        Text("Play on").font(.headline)
                        ForEach(cast.found) { d in
                            Button { cast.model = model; cast.connect(d.at, name: d.name) } label: {
                                HStack { Image(systemName: "tv"); VStack(alignment: .leading) { Text(verbatim: d.name); if !d.model.isEmpty { Text(verbatim: d.model).font(.caption).foregroundStyle(.secondary) } }; Spacer(); if cast.connecting == d.name { ProgressView().controlSize(.small) } }.contentShape(Rectangle())
                            }.buttonStyle(.plain).disabled(!cast.connecting.isEmpty)
                        }
                        if cast.found.isEmpty { HStack { ProgressView().controlSize(.small); Text("Looking for a Chromecast on this Wi-Fi…").foregroundStyle(.secondary) } }
                    }
                }.padding(16).frame(width: 300, alignment: .leading).labelStyle(.titleAndIcon)
                    .onAppear { cast.model = model; if !cast.on { cast.look(true) } }.onDisappear { cast.look(false) }
                    .onChange(of: cast.on) { if cast.on { open = false } }
            }
    }
}

/// Along the bottom of the window while a Chromecast is in use.
struct CastBar: View {
    @State private var more = false
    @State private var drag: Double?
    private var cast: Cast { .shared }
    var body: some View {
        HStack(spacing: 14) {
            Image(systemName: "tv.fill").foregroundStyle(.secondary)
            VStack(alignment: .leading) {
                if let n = cast.upNext {
                    Text(cast.asking ? "Still watching?" : "Up next").lineLimit(1)
                    Text(verbatim: n.type == "episode" ? "\(n.show ?? "") · \(n.detail)" : n.title).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                } else {
                    if cast.title.isEmpty { Text("Nothing playing") } else { Text(verbatim: cast.title).lineLimit(1) }
                    if cast.message.isEmpty { Text("Playing on \(cast.device)").font(.caption).foregroundStyle(.secondary) } else { Text(LocalizedStringKey(cast.message)).font(.caption).foregroundStyle(.secondary) }
                }
            }
            Spacer()
            if let n = cast.upNext {
                if cast.asking { Button("Keep watching") { cast.keepWatching() }.mainButton() } else { Button("Play now (\(cast.countdown))") { cast.play(n) }.mainButton() }
            } else if let i = cast.info {
                Text(verbatim: clock(drag ?? cast.time)).monospacedDigit().font(.caption)
                Slider(value: Binding(get: { drag ?? min(cast.time, cast.total) }, set: { drag = $0 }), in: 0...max(1, cast.total)) { if !$0, let d = drag { cast.go(to: d); drag = nil } }.frame(width: 220).accessibilityLabel("Place in the video")
                Text(verbatim: clock(cast.total)).monospacedDigit().font(.caption)
                if let s = cast.skip { Button(s.type == "intro" ? "Skip intro" : cast.next != nil ? "Next episode" : "Skip credits") { cast.skipNow() } }
                Button("Back 10 s", systemImage: "gobackward.10") { cast.go(to: cast.time - 10) }
                Button(cast.playing ? "Pause" : "Play", systemImage: cast.playing ? "pause.fill" : "play.fill") { cast.toggle() }
                Button("On 30 s", systemImage: "goforward.30") { cast.go(to: cast.time + 30) }
                if let n = cast.next { Button("Next", systemImage: "forward.end") { cast.play(n) } }
                Button("Playback", systemImage: "slider.horizontal.3") { more = true }.popover(isPresented: $more) { options(i).padding(16).frame(width: 320) }
            }
            Button("Stop casting", systemImage: "xmark") { cast.leave() }
        }.labelStyle(.iconOnly).buttonStyle(.borderless).padding(.horizontal, 16).padding(.vertical, 8).background(.bar)
    }
    @ViewBuilder func options(_ i: PlayInfo) -> some View {
        Form {
            if let a = i.audio, a.count > 1 { Picker("Sound", selection: Binding(get: { a.first { $0.selected == true }?.id ?? 0 }, set: { cast.choose(audio: $0) })) { ForEach(a) { Text(verbatim: $0.title).tag($0.id) } } }
            if let s = i.subtitles, !s.isEmpty { Picker("Subtitles", selection: Binding(get: { s.first { $0.selected == true }?.id ?? 0 }, set: { cast.choose(subtitles: $0) })) { Text("None").tag(0); ForEach(s) { Text(verbatim: $0.title).tag($0.id) } } }
            if let v = i.versions, v.count > 1 { Picker("Version", selection: Binding(get: { cast.version }, set: { cast.version = $0; cast.load(at: cast.time) })) { ForEach(v) { Text(verbatim: $0.title).tag($0.id) } } }
            Picker("Quality", selection: Binding(get: { cast.quality }, set: { cast.quality = $0; cast.load(at: cast.time) })) { Text("Original").tag(""); Text("1080p, 8 Mbps").tag("1080"); Text("720p, 4 Mbps").tag("720"); Text("480p, 1.5 Mbps").tag("480") }
            Slider(value: Binding(get: { cast.volume }, set: { cast.loud($0) }), in: 0...1) { Text("Volume") }
            SleepPicker()
        }
    }
}
