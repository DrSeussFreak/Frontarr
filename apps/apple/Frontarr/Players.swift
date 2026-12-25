import AVKit
import MediaPlayer
import SwiftUI

// Video uses the system's own player, so AirPlay, picture in picture, captions
// and the lock screen work as they do elsewhere on the device.

struct Progress: Encodable { var key, session, state: String; var time, duration: Int; var live = "" }

@MainActor @Observable final class VideoPlayerModel {
    let model: Model
    let player = AVPlayer()
    var info: PlayInfo?
    var title = ""
    var message: String? = "Starting…"
    var skip: Marker?
    var upNext: Card?
    var countdown = 0
    /// "Still watching?" is asked instead of Up next.
    var asking = false
    var ended = false
    var quality: String
    var version = 0
    var speed: Float = 1 { didSet { player.defaultRate = speed; if player.rate > 0 { player.rate = speed } } }
    private(set) var key: String
    private var queue: [Card]
    private var base = 0.0
    private var session = newSession()
    private var watching: [Any] = []
    private var status: NSKeyValueObservation?
    private var ticks = 0
    private var subTicks: Any?
    private var live: Channel?
    private var liveKey = ""
    private var count: Task<Void, Never>?
    /// Playing a download from this device, which needs no connection.
    private(set) var local = false
    let subs = Subtitles()
    @ObservationIgnored private var keeper: PlayOn?
    @ObservationIgnored private var path = ""

    private var from = 0
    init(_ model: Model, key: String, queue: [Card] = [], live: Channel? = nil, from: Int = 0) {
        self.model = model
        self.from = from
        self.key = key
        self.queue = queue
        self.live = live
        quality = model.prefs["quality"]?.text ?? ""
        player.allowsExternalPlayback = true
        _ = Idle.shared
        let k = PlayOn(player)
        k.lost = { [weak self] in self?.message = $0 ? "The connection was lost. Trying again…" : nil }
        k.act = { [weak self] in await self?.carryOn($0, $1) ?? true }
        keeper = k
        let t = player.addPeriodicTimeObserver(forInterval: CMTime(seconds: 1, preferredTimescale: 1), queue: .main) { [weak self] _ in MainActor.assumeIsolated { self?.tick() } }
        subTicks = player.addPeriodicTimeObserver(forInterval: CMTime(value: 1, timescale: 10), queue: .main) { [weak self] _ in MainActor.assumeIsolated { if let self { self.subs.tick(self.now) } } }
        watching.append(t)
        watching.append(NotificationCenter.default.addObserver(forName: AVPlayerItem.didPlayToEndTimeNotification, object: nil, queue: .main) { [weak self] n in
            let item = n.object as? AVPlayerItem
            MainActor.assumeIsolated { if let self, item === self.player.currentItem { self.finished() } }
        })
    }

    private struct Ask: Encodable { var session, quality: String; var offset, version: Int; var containers = ["mp4", "mov", "m4v"], video = ["h264", "hevc"], audio = ["aac", "mp3", "ac3", "eac3", "alac"]; var from = 0; var text = true }
    private struct Tune: Encodable { var dvr, channel, session, quality, live: String }
    private struct Tuned: Decodable { var url, live: String; var bedtimeIn: Double? }

    var isLive: Bool { live != nil }
    var now: Double { base + max(0, player.currentTime().seconds.isFinite ? player.currentTime().seconds : 0) }
    var total: Double { (info?.duration ?? 0) / 1000 }

    /// False when the server couldn’t be asked.
    @discardableResult func load(at: Double) async -> Bool {
        message = "Starting…"
        do {
            let path: String
            var at = at
            local = false
            if live == nil, let k = Downloads.shared.ready(key) {
                local = true
                at = Downloads.shared.startAt(key, at)
                info = PlayInfo(url: "", title: k.title, show: k.show, season: k.season, episode: k.episode, version: 0, duration: k.duration, direct: true, markers: k.markers, chapters: k.chapters, next: Downloads.shared.after(key))
                title = k.type == "episode" ? "\(k.show ?? "") · S\(k.season ?? 0) E\(k.episode ?? 0) · \(k.title)" : k.title
                path = ""
            } else if let live {
                let r: Tuned = try await model.post("tune", Tune(dvr: live.dvr, channel: live.id, session: session, quality: quality, live: liveKey))
                liveKey = r.live
                Bedtime.shared.from(r.bedtimeIn)
                path = r.url
                title = "\(live.number) \(live.name)"
                info = PlayInfo(url: r.url, title: title, duration: 0)
            } else {
                let i: PlayInfo = try await model.post("play/" + key, Ask(session: session, quality: quality, offset: Int(at), version: version, from: from))
                info = i
                Bedtime.shared.from(i.bedtimeIn)
                path = i.url
                title = i.show.flatMap { $0.isEmpty ? nil : "\($0) · S\(i.season ?? 0) E\(i.episode ?? 0) · \(i.title)" } ?? i.title
            }
            guard !ended, let u = local ? Downloads.shared.ready(key).map(Downloads.shared.url) : model.url(path) else { return true }
            let item = AVPlayerItem(asset: local ? AVURLAsset(url: u) : AVURLAsset(url: u, options: [AVURLAssetHTTPCookiesKey: model.cookies]))
            base = 0
            self.path = path
            if local { keeper?.rest() } else { keeper?.opened(model) }
            let begin = at
            status = item.observe(\.status) { [weak self] it, _ in
                let s = it.status, length = it.duration.seconds
                Task { @MainActor in self?.ready(s, length: length, at: begin) }
            }
            if let t = info?.text { subs.load(model, key: key, t) } else { subs.clear() }
            player.replaceCurrentItem(with: item)
            player.defaultRate = speed
            player.play()
            return true
        } catch { message = error.localizedDescription; return false }
    }

    private func ready(_ s: AVPlayerItem.Status, length: Double, at: Double) {
        if s == .failed, keeper?.playing == true { return } // it did play: opened again there
        if s == .failed { message = "This video couldn’t be played. Try a lower quality."; return }
        guard s == .readyToPlay else { return }
        message = nil
        guard at > 0, live == nil else { return }
        // Plex may list the whole film, or only what's left of it.
        if info?.direct != true, at > 60, length.isFinite, length < total - at + 60 { base = at } else { player.seek(to: CMTime(seconds: at, preferredTimescale: 600)) }
    }

    /// The stream goes on from the same second, at the address Frontarr has now.
    private func carryOn(_ a: PlayOn.Act, _ wanted: Bool) async -> Bool {
        guard !ended else { return true }
        switch a {
        case .unreachable: message = "Frontarr couldn’t be reached. Play it again once you’re connected; it goes on from here."
        case .unplayable: message = "This video couldn’t be played. Try a lower quality."
        case .again: let t = now, ok = await load(at: t); if !wanted { player.pause() }; return ok
        case .move:
            guard let u = model.url(path) else { return true }
            let was = player.currentItem, asset = AVURLAsset(url: u, options: [AVURLAssetHTTPCookiesKey: model.cookies])
            guard (try? await asset.load(.isPlayable)) == true else { return false } // the old one plays what it still has meanwhile
            guard !ended, was === player.currentItem else { return true }
            let at = player.currentTime(), item = AVPlayerItem(asset: asset), rate = speed
            status = item.observe(\.status) { [weak self] it, _ in
                let s = it.status
                Task { @MainActor in if s == .readyToPlay { self?.message = nil } }
            }
            if live == nil { item.seek(to: at, toleranceBefore: .zero, toleranceAfter: .zero, completionHandler: nil) } // where it begins
            player.replaceCurrentItem(with: item)
            player.defaultRate = rate
            if wanted { player.play() } else { player.pause() }
        }
        return true
    }

    func go(to t: Double) { if t < base { Task { await load(at: t) } } else { player.seek(to: CMTime(seconds: t - base, preferredTimescale: 600)) } }
    func reload() { let t = now; Task { await load(at: t) } }

    private struct Choice: Encodable { var key: String; var part: Int; var audio, subtitles: Int? }
    func choose(audio: Int? = nil, subtitles: Int? = nil) {
        guard let part = info?.part else { return }
        let t = now
        Task { if await model.attempt({ try await self.model.tell("tracks", Choice(key: self.key, part: part, audio: audio, subtitles: subtitles)) }) { await load(at: t) } }
    }

    private func tick() {
        ticks += 1
        if ticks % 10 == 0, info != nil { report(player.rate > 0 ? "playing" : "paused") }
        let t = now * 1000
        skip = info?.markers?.first { ["intro", "credits"].contains($0.type) && t >= $0.startTimeOffset && t < $0.endTimeOffset - 1000 }
        guard player.rate > 0 else { return }
        let m = model
        if SleepTimer.shared.due || SleepTimer.shared.endNear(left: live == nil && total > 0 ? total - now : .infinity) { fade(player) { m.notice = "The sleep timer stopped this." } }
        switch Bedtime.shared.check() {
        case .warn(let n): m.notice = "Bedtime in \(n) minutes."
        case .stop: fade(player) { [weak self] in self?.close(); m.notice = "It’s bedtime now. Good night!" }
        case nil: break
        }
    }

    var next: Card? { queue.first ?? info?.next }
    func skipNow() {
        guard let s = skip else { return }
        if s.type == "credits", let n = next { start(n) } else { go(to: s.endTimeOffset / 1000) }
    }

    private func finished() {
        if SleepTimer.shared.takeEnd() || live != nil { return close() }
        guard let n = next, model.prefs["autoplay"]?.flag != false else { return close() }
        upNext = n
        // Nobody has touched anything for a while: ask, and stop if there's no answer in a minute.
        let after = Idle.shared.after(model.prefs)
        Idle.shared.run += 1
        asking = after > 0 && Idle.shared.run >= after
        countdown = asking ? 60 : 8
        count = Task {
            while countdown > 0 { try? await Task.sleep(for: .seconds(1)); if Task.isCancelled { return }; countdown -= 1 }
            if asking { Idle.shared.run = 0; close() } else { start(n) }
        }
    }
    func keepWatching() { Idle.shared.run = 0; if let n = upNext { start(n) } }

    func start(_ c: Card) {
        count?.cancel()
        report("stopped")
        let queued = queue.first == c
        if queued { queue.removeFirst() }
        upNext = nil
        asking = false
        info = nil
        key = c.key
        subs.clear()
        subs.delay = 0
        version = 0
        session = newSession()
        Task { await load(at: queued ? 0 : (c.offset ?? 0) / 1000) }
    }

    func report(_ state: String) {
        guard info != nil else { return }
        let p = Progress(key: key, session: session, state: state, time: Int(now * 1000), duration: Int(info?.duration ?? 0), live: liveKey), m = model
        // A download keeps where it was left, for Plex once there is a connection.
        let k = key, kept = local && live == nil
        if kept { Downloads.shared.played(k, time: Double(p.time), duration: Double(p.duration)) }
        Task { if (try? await m.tell("progress", p)) != nil, kept { Downloads.shared.sent(k, time: Double(p.time)) } }
    }

    /// The same, from here, for a Chromecast to carry on with.
    var here: PlayRequest? { live == nil ? PlayRequest(key: key, at: now, queue: queue, from: from) : nil }
    func close() {
        guard !ended else { return }
        ended = true
        keeper?.end()
        count?.cancel()
        report("stopped")
        player.pause()
        if let t = watching.first { player.removeTimeObserver(t) }
        if let t = subTicks { player.removeTimeObserver(t); subTicks = nil }
        subs.clear()
        watching.dropFirst().forEach { NotificationCenter.default.removeObserver($0) }
        watching = []
        player.replaceCurrentItem(with: nil)
        // Pages show the new place once the server has it.
        let m = model
        Task { try? await Task.sleep(for: .milliseconds(700)); m.changes += 1 }
    }
}

@MainActor @Observable final class SleepTimer {
    static let shared = SleepTimer()
    var choice = "" { didSet { at = Double(choice).map { Date.now.addingTimeInterval($0 * 60) } } }
    @ObservationIgnored private(set) var at: Date?
    var due: Bool { guard let at, Date.now > at else { return false }; choice = ""; return true }
    func takeEnd() -> Bool { if choice == "end" { choice = ""; return true }; return false }
    /// "At the end": the sound fades over the last ten seconds.
    func endNear(left: Double) -> Bool { choice == "end" && left <= 10 && takeEnd() }
    var left: String { at.map { clock(max(0, $0.timeIntervalSinceNow)) + " left" } ?? (choice == "end" ? "At the end" : "") }
}

/// Turns the sound down over ten seconds, then pauses.
@MainActor func fade(_ p: AVPlayer, then: @escaping @MainActor () -> Void) {
    guard p.rate > 0, !fading.contains(ObjectIdentifier(p)) else { return }
    fading.insert(ObjectIdentifier(p))
    let v = p.volume
    Task { @MainActor in
        for k in 1...40 { try? await Task.sleep(for: .milliseconds(250)); p.volume = max(0, v * (1 - Float(k) / 40)) }
        p.pause(); p.volume = v
        fading.remove(ObjectIdentifier(p))
        then()
    }
}
@MainActor private var fading = Set<ObjectIdentifier>()

/// Bedtime for a child of the Plex Home: the server says how many seconds away
/// it is; five minutes before, a warning, and at the start the player stops.
@MainActor final class Bedtime {
    static let shared = Bedtime()
    enum Act { case warn(Int), stop }
    private var at: Date?
    private var warned = false
    func from(_ secs: Double?) {
        guard let secs else { at = nil; return }
        let d = Date.now.addingTimeInterval(secs)
        if at.map({ abs($0.timeIntervalSince(d)) > 5 }) ?? true { at = d; warned = false }
    }
    func check() -> Act? {
        guard let a = at else { return nil }
        let left = a.timeIntervalSinceNow
        if left <= 0 { at = nil; return .stop }
        if left <= 300, !warned { warned = true; return .warn(max(1, Int((left / 60).rounded()))) }
        return nil
    }
}

/// How many have played by themselves in a row with nobody touching a key, the
/// mouse or the trackpad. Customize → Playing sets when to ask.
@MainActor final class Idle {
    static let shared = Idle()
    var run = 0
    private var mouse = NSPoint.zero
    private init() {
        NSEvent.addLocalMonitorForEvents(matching: [.keyDown, .leftMouseDown, .rightMouseDown, .scrollWheel, .mouseMoved]) { e in
            MainActor.assumeIsolated {
                let i = Idle.shared
                if e.type != .mouseMoved || hypot(NSEvent.mouseLocation.x - i.mouse.x, NSEvent.mouseLocation.y - i.mouse.y) > 20 { i.run = 0; i.mouse = NSEvent.mouseLocation }
            }
            return e
        }
    }
    func after(_ p: JSON) -> Int {
        switch p["stillWatching"] { case .string("off"): 0; case .number(let n): Int(n); default: 3 }
    }
}
struct SleepPicker: View {
    @Bindable var timer = SleepTimer.shared
    var body: some View {
        HStack(spacing: 6) {
            Picker("Sleep timer", systemImage: "moon.zzz", selection: $timer.choice) {
                Text("Off").tag("")
                ForEach([15, 30, 45, 60, 90], id: \.self) { Text("In \($0) minutes").tag(String($0)) }
                Text("After this one").tag("end")
            }.pickerStyle(.menu)
            if !timer.choice.isEmpty { TimelineView(.periodic(from: .now, by: 1)) { _ in Text(timer.left).monospacedDigit().foregroundStyle(.secondary) } }
        }
    }
}

struct SystemPlayer: NSViewRepresentable {
    let player: AVPlayer
    let subs: SubtitleLayer
    func makeNSView(context: Context) -> AVPlayerView {
        let v = AVPlayerView(); v.player = player; v.controlsStyle = .floating; v.allowsPictureInPicturePlayback = true; v.showsFullScreenToggleButton = true
        if let o = v.contentOverlayView {
            let h = NSHostingView(rootView: subs); h.sizingOptions = []; h.frame = o.bounds; h.autoresizingMask = [.width, .height]; o.addSubview(h)
        }
        return v
    }
    func updateNSView(_ v: AVPlayerView, context: Context) {}
}

struct VideoPage: View {
    @State var v: VideoPlayerModel
    let at: Double
    let done: () -> Void
    @State private var styling = false
    @State private var finding = false
    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 14) {
                Button("Close", systemImage: "xmark") { v.close() }.keyboardShortcut(.cancelAction)
                Text(v.title).font(.headline).lineLimit(1)
                Spacer()
                options
            }
            .labelStyle(.iconOnly).buttonStyle(.borderless).padding(.horizontal, 16).padding(.vertical, 10)
            ZStack {
                SystemPlayer(player: v.player, subs: SubtitleLayer(model: v.model, subs: v.subs)).onAppear { Door.shared.video = v.player }.onDisappear { if Door.shared.video === v.player { Door.shared.video = nil } }
                if let m = v.message { Text(m).padding(14).background(.regularMaterial, in: .rect(cornerRadius: 10)) }
                VStack(alignment: .trailing) {
                    Spacer()
                    if let n = v.upNext {
                        VStack(alignment: .leading, spacing: 10) {
                            Text(v.asking ? "Still watching?" : "Up next").font(.headline)
                            Text((v.asking ? "Next: " : "") + (n.type == "episode" ? "\(n.show ?? "") · \(n.detail)" : n.title))
                            if v.asking {
                                HStack { Button("Keep watching") { v.keepWatching() }.mainButton().keyboardShortcut(.defaultAction); Button("Stop") { v.close() } }
                                Text("Stops in \(v.countdown) s if nobody answers.").font(.caption).foregroundStyle(.secondary)
                            } else {
                                HStack { Button("Play now (\(v.countdown))") { v.start(n) }.mainButton().keyboardShortcut(.defaultAction); Button("Stop here") { v.close() } }
                            }
                        }.padding(18).background(.regularMaterial, in: .rect(cornerRadius: 14))
                    } else if let s = v.skip {
                        Button(s.type == "intro" ? "Skip intro" : v.next != nil ? "Next episode" : "Skip credits") { v.skipNow() }.mainButton().controlSize(.large)
                    }
                }.frame(maxWidth: .infinity, alignment: .trailing).padding(24).padding(.bottom, 70)
            }
        }
        .background(.black).environment(\.colorScheme, .dark)
        .task { Keyboard.shared.video = v; Together.shared.video = v; await v.load(at: at) }
        .onChange(of: v.ended) { done() }
        .onChange(of: Cast.shared.on) { if Cast.shared.on, let h = v.here { v.close(); Cast.shared.start(h) } } // it carries on from here
        .onDisappear { v.close() }
    }
    @ViewBuilder var options: some View {
        if let i = v.info {
            TogetherButton(v: v)
            if v.here != nil { CastButton() }
            if let a = i.audio, a.count > 1 { Menu("Sound", systemImage: "waveform") { choices(a) { v.choose(audio: $0) } } }
            if let s = i.subtitles, !s.isEmpty {
                Menu("Subtitles", systemImage: "captions.bubble") {
                    Button { v.choose(subtitles: 0) } label: { if s.contains(where: { $0.selected == true }) { Text("None") } else { Label("None", systemImage: "checkmark") } }
                    choices(s) { v.choose(subtitles: $0) }
                }
            }
            if let s = i.subtitles, !s.isEmpty { Button("Subtitle style and timing", systemImage: "textformat.size") { styling = true }.popover(isPresented: $styling) { SubtitleOptions(subs: v.subs, burnt: s.contains { $0.selected == true }) } }
            if let p = i.previews, !v.local { Button("Find a moment", systemImage: "film.stack") { finding = true }.popover(isPresented: $finding) { FindMoment(v: v, previews: p) } }
            if let c = i.chapters, c.count > 1 { Menu("Chapters", systemImage: "list.number") { ForEach(c, id: \.self) { x in Button("\(clock(x.start / 1000))  \(x.title)") { v.go(to: x.start / 1000) } } } }
            Menu("Playback", systemImage: "slider.horizontal.3") {
                if let vs = i.versions, vs.count > 1 { Picker("Version", selection: Binding(get: { v.version }, set: { v.version = $0; v.reload() })) { ForEach(vs) { Text($0.title).tag($0.id) } } }
                if !v.local { Picker("Quality", selection: Binding(get: { v.quality }, set: { v.quality = $0; v.reload() })) { Text("Original").tag(""); Text("1080p, 8 Mbps").tag("1080"); Text("720p, 4 Mbps").tag("720"); Text("480p, 1.5 Mbps").tag("480") } }
                Picker("Speed", selection: $v.speed) { ForEach([0.5, 0.75, 1, 1.25, 1.5, 2] as [Float], id: \.self) { Text("\($0.formatted())×").tag($0) } }
                SleepPicker()
            }
            if let n = v.next { Button("Next", systemImage: "forward.end") { v.start(n) } }
        }
    }
    func choices(_ l: [Track], _ f: @escaping (Int) -> Void) -> some View {
        ForEach(l) { t in Button { f(t.id) } label: { if t.selected == true { Label(t.title, systemImage: "checkmark") } else { Text(t.title) } } }
    }
}

// ---- music and audiobooks, which keep playing while you look around ----

@MainActor @Observable final class SoundPlayer {
    weak var model: Model?
    var queue: [Card] = []
    var index = 0
    var info: ListenInfo?
    var playing = false
    var time = 0.0
    var speed = UserDefaults.standard.object(forKey: "bookSpeed") as? Double ?? 1 { didSet { UserDefaults.standard.set(speed, forKey: "bookSpeed"); if playing, info?.audiobook == true { player.rate = Float(speed) } } }
    @ObservationIgnored private let player = AVQueuePlayer()
    /// The next song, already in the player's queue, so it follows with no gap.
    private struct Ready { var key, session: String; var info: ListenInfo; var item: AVPlayerItem }
    @ObservationIgnored private var ready: Ready?
    @ObservationIgnored private var preparing = ""
    @ObservationIgnored private var current: AVPlayerItem?
    @ObservationIgnored private var session = ""
    @ObservationIgnored private var ticks = 0
    @ObservationIgnored private var asked = 0
    @ObservationIgnored private var keeper: PlayOn?

    init() {
        let k = PlayOn(player)
        k.lost = { [weak self] in if $0 { self?.model?.notice = "The connection was lost. Trying again…" } }
        k.act = { [weak self] in await self?.carryOn($0, $1) ?? true }
        keeper = k
        player.addPeriodicTimeObserver(forInterval: CMTime(seconds: 1, preferredTimescale: 2), queue: .main) { [weak self] t in MainActor.assumeIsolated { self?.tick(t.seconds) } }
        NotificationCenter.default.addObserver(forName: AVPlayerItem.didPlayToEndTimeNotification, object: nil, queue: .main) { [weak self] n in
            let item = n.object as? AVPlayerItem
            MainActor.assumeIsolated { if let self, let item, item === self.current { if SleepTimer.shared.takeEnd() { self.stop() } else { self.shelfEnded(); if !self.follow() { self.go(1) } } } }
        }
        let c = MPRemoteCommandCenter.shared()
        func on(_ k: MPRemoteCommand, _ f: @escaping @MainActor (SoundPlayer) -> Void) { k.addTarget { [weak self] _ in guard let self else { return .commandFailed }; Task { @MainActor in if self.info != nil { f(self) } }; return .success } }
        on(c.playCommand) { $0.resume() }
        on(c.pauseCommand) { $0.pause() }
        on(c.togglePlayPauseCommand) { $0.toggle() }
        on(c.nextTrackCommand) { $0.go(1) }
        on(c.previousTrackCommand) { $0.back() }
        c.changePlaybackPositionCommand.addTarget { [weak self] e in guard let e = e as? MPChangePlaybackPositionCommandEvent else { return .commandFailed }; let t = e.positionTime; Task { @MainActor in self?.seek(t) }; return .success }
    }

    func play(_ q: [Card], at i: Int = 0, fresh: Bool = false) {
        let l = q.filter { $0.type == "track" }
        guard l.indices.contains(i) else { return }
        report("stopped")
        queue = l
        index = i
        load(fresh: fresh)
    }
    func add(_ c: [Card], next: Bool) {
        let l = c.filter { $0.type == "track" }
        if queue.isEmpty { return play(l) }
        queue.insert(contentsOf: l, at: next ? index + 1 : queue.count)
        model?.notice = next ? "Plays next." : "Added to the queue."
    }
    /// An Audiobookshelf book or episode: its files are the queue, its place is Audiobookshelf's.
    func play(shelf q: [Card], at i: Int, from: Double) {
        guard q.indices.contains(i) else { return }
        report("stopped")
        queue = q
        index = i
        begin = from
        load()
    }
    @ObservationIgnored private var begin = 0.0
    private func shelfEnded() {
        guard index == queue.count - 1, queue.indices.contains(index), let p = ShelfPart.all[queue[index].key], let model else { return }
        ShelfPart.tell(model, p, "finished", at: p.total)
        info = nil // the end was told: nothing more to report
    }
    private struct Ask: Encodable { var session, quality: String }
    private var quality: String { model?.prefs["musicQuality"]?.text ?? "" }
    private func item(_ u: URL) -> AVPlayerItem { AVPlayerItem(asset: AVURLAsset(url: u, options: [AVURLAssetHTTPCookiesKey: model?.cookies ?? []])) }
    /// Every song as loud as the next, when that is chosen and Plex has measured it.
    func level() { player.volume = Read.evenVolume(info?.loudness, model?.prefs["evenMusic"]?.text ?? "off") }
    /// The same song again from the same place, after the quality changed.
    func reload() { guard info != nil else { return }; let t = time; load(at: t) }
    private func unready() { if let r = ready { player.remove(r.item); ready = nil }; preparing = "" }
    /// Shortly before a song ends the next is put behind it.
    private func prepare() {
        let next = queue.indices.contains(index + 1) ? queue[index + 1].key : ""
        if let r = ready, r.key != next || SleepTimer.shared.choice == "end" { unready() }
        guard let model, let i = info, i.audiobook != true, !next.isEmpty, SleepTimer.shared.choice != "end", ready == nil, preparing != next, i.duration / 1000 - time < 20 else { return }
        preparing = next
        let mine = asked, s = newSession()
        Task {
            guard let n: ListenInfo = try? await model.post("listen/" + next, Ask(session: s, quality: quality)), mine == asked, preparing == next, let u = model.url(n.url) else { return }
            let it = item(u)
            guard player.canInsert(it, after: nil) else { return }
            player.insert(it, after: nil)
            ready = Ready(key: next, session: s, info: n, item: it)
        }
    }
    /// The player has gone on to the next song by itself: say so everywhere.
    private func follow() -> Bool {
        guard let r = ready, queue.indices.contains(index + 1), queue[index + 1].key == r.key else { unready(); return false }
        report("stopped")
        ready = nil; preparing = ""; asked += 1
        index += 1; session = r.session; info = r.info; current = r.item; time = 0
        Bedtime.shared.from(r.info.bedtimeIn)
        level(); report("playing"); show()
        if let model { keeper?.opened(model) }
        return true
    }
    /// The song goes on from the same second, at the address Frontarr has now.
    private func carryOn(_ a: PlayOn.Act, _ wanted: Bool) async -> Bool {
        guard let i = info, let model else { return true }
        switch a {
        case .unreachable: playing = false; show(); model.notice = "Frontarr couldn’t be reached, so the music stopped."
        case .unplayable: playing = false; show(); model.notice = "That couldn’t be played."
        case .again: load(at: time)
        case .move:
            guard let u = model.url(i.url) else { return true }
            unready()
            let mine = asked, it = item(u)
            guard (try? await it.asset.load(.isPlayable)) == true else { return false }
            guard mine == asked else { return true }
            it.seek(to: CMTime(seconds: time, preferredTimescale: 600), completionHandler: nil) // where it begins
            current = it
            player.replaceCurrentItem(with: it)
            if wanted { player.play(); if i.audiobook == true { player.rate = Float(speed) } }
        }
        return true
    }
    private func load(fresh: Bool = false, at: Double? = nil) {
        guard let model else { return }
        unready()
        asked += 1
        let mine = asked, key = queue[index].key
        session = newSession()
        info = nil
        time = 0
        let file = ShelfPart.all[key].map { "/api/abs/audio/\($0.item)/\($0.ino)" }
        if let p = ShelfPart.all[key], let file, let u = model.url(file) {
            let from = at ?? begin
            begin = 0
            info = ListenInfo(url: file, title: p.title, artist: p.author, album: p.album, albumKey: nil, thumb: "abs:" + p.item, audiobook: true, duration: p.length * 1000, offset: from * 1000, bedtimeIn: nil)
            time = from
            Bedtime.shared.from(p.bedtimeIn)
            let it = item(u)
            current = it
            player.removeAllItems()
            player.insert(it, after: nil)
            keeper?.opened(model)
            level()
            Task { if from > 0 { await player.seek(to: CMTime(seconds: from, preferredTimescale: 600)) }; if mine == asked { resume() } }
            return
        }
        Task {
            await model.attempt {
                let i: ListenInfo = try await model.post("listen/" + key, Ask(session: session, quality: quality))
                guard mine == asked, let u = model.url(i.url) else { return }
                info = i
                Bedtime.shared.from(i.bedtimeIn)
                let it = item(u)
                current = it
                player.removeAllItems()
                player.insert(it, after: nil)
                keeper?.opened(model)
                level()
                if let at { await player.seek(to: CMTime(seconds: at, preferredTimescale: 600)) }
                if i.audiobook == true, !fresh, i.offset > 0 { await player.seek(to: CMTime(seconds: i.offset / 1000, preferredTimescale: 600)) }
                resume()
            }
        }
    }
    func resume() { player.play(); if info?.audiobook == true { player.rate = Float(speed) }; playing = true; report("playing"); show() }
    func pause() { player.pause(); playing = false; report("paused"); show() }
    func toggle() { playing ? pause() : resume() }
    func seek(_ t: Double) { time = t; player.seek(to: CMTime(seconds: t, preferredTimescale: 600)); show() }
    func back() { if time > 5 { seek(0) } else { go(-1) } }
    func go(_ n: Int) { jump(index + n) }
    func jump(_ i: Int) {
        // The next file of the same book is the same listening: its session stays open.
        let same = queue.indices.contains(i) && queue.indices.contains(index) && ShelfPart.same(queue[index].key, queue[i].key)
        report(same ? "paused" : "stopped"); guard queue.indices.contains(i) else { return stop() }; index = i; load()
    }
    func stop() { report("stopped"); asked += 1; unready(); keeper?.rest(); current = nil; player.removeAllItems(); playing = false; info = nil; queue = []; MPNowPlayingInfoCenter.default().nowPlayingInfo = nil }
    private func tick(_ t: Double) {
        guard info != nil, t.isFinite, player.currentItem === current else { return }
        time = t
        prepare()
        ticks += 1
        if playing, ticks % 10 == 0 { report("playing") }
        guard playing else { return }
        let m = model
        if SleepTimer.shared.due { fade(player) { [weak self] in self?.pause(); m?.notice = "The sleep timer stopped this." } }
        switch Bedtime.shared.check() {
        case .warn(let n): m?.notice = "Bedtime in \(n) minutes."
        case .stop: fade(player) { [weak self] in self?.stop(); m?.notice = "It’s bedtime now. Good night!" }
        case nil: break
        }
    }
    private func report(_ s: String) {
        guard let info, let model, queue.indices.contains(index) else { return }
        if let p = ShelfPart.all[queue[index].key] { return ShelfPart.tell(model, p, s, at: p.start + time) }
        let p = Progress(key: queue[index].key, session: session, state: s, time: Int(time * 1000), duration: Int(info.duration))
        Task { try? await model.tell("progress", p) }
    }
    private func show() {
        guard let i = info else { return }
        MPNowPlayingInfoCenter.default().nowPlayingInfo = [MPMediaItemPropertyTitle: i.title, MPMediaItemPropertyArtist: i.artist ?? "", MPMediaItemPropertyAlbumTitle: i.album ?? "", MPMediaItemPropertyPlaybackDuration: i.duration / 1000, MPNowPlayingInfoPropertyElapsedPlaybackTime: time, MPNowPlayingInfoPropertyPlaybackRate: playing ? (i.audiobook == true ? speed : 1) : 0]
        MPNowPlayingInfoCenter.default().playbackState = playing ? .playing : .paused
    }
}
