import Network
import SwiftUI

// Films and episodes kept on this device to watch with no connection, as on
// Android. A file the player opens as it is comes whole. A file whose picture
// and sound it plays but whose kind it can't open (MKV) is repackaged by Plex
// as a stream of MP4 pieces, joined here into one MP4: that runs over 100 times
// faster than playing. Only a smaller copy, asked for, is converted, which Plex
// does at just 1 to 3 times playing speed. Downloads come over the home address
// whenever it answers, and carry on where they stopped after the app quits. Where it was left, and
// whether it was watched, is kept here and sent to Plex once there is a
// connection again.

/// One download, by its Plex key.
struct Kept: Codable, Identifiable, Hashable {
    var key, type, title: String
    var show, showKey: String?
    var season, episode, year: Int?
    var duration: Double // ms
    var file = "" // where it is kept, once complete
    var path = "" // on the server
    var hls = false // fetched as a stream of MP4 pieces and kept as one MP4 file
    var asked: String? // the download quality chosen: auto, original or smaller ("" or "phone" from before)
    var plex: String? // the session of the copy Plex is making for it, stopped once it isn't needed
    var expect: Double = 0
    var size: Double = 0
    var position: Double = 0 // ms
    var watched = false
    var pending = false // where it was left hasn't reached Plex yet
    var who: String? // who watched it to there: sent to Plex only as that person
    var owner: String? // who made it (DownloadsWho.swift): only that person sees and plays it
    var ownerId: String? // their number on the server, so a rename in Plex doesn't lose it
    var done = false
    var failed = false
    var why: String?
    var markers: [Marker]?
    var chapters: [Chapter]?
    var added = Date.now
    var id: String { key }
    var heading: String { type == "episode" ? show ?? title : title }
    var detail: String { type == "episode" ? "S\(season ?? 0) E\(episode ?? 0) · \(title)" : (year ?? 0) > 0 ? String(year!) : "" }
    /// Where to carry on: from the start once it was nearly all watched.
    var resume: Double { duration > 0 && position >= duration * 0.9 ? 0 : position }
    var card: Card { Card(key: key, type: type, title: title, year: year, show: show, showKey: showKey, season: season, episode: episode, duration: duration, offset: resume, watched: watched) }
}

@MainActor @Observable final class Downloads {
    static let shared = Downloads()
    @ObservationIgnored weak var model: Model?
    /// The signed-in person's downloads, by Plex key. All that the pages, the player and the server ever see.
    private(set) var items: [String: Kept] = [:]
    /// Other people's downloads on this Mac: kept, never shown.
    @ObservationIgnored private var others: [Kept] = []
    /// What their finished downloads take.
    private(set) var othersSize: Double = 0
    /// Whose downloads show: the person signed in, or the last one while the server can't be reached.
    private(set) var person = ""
    private var personId = ""
    /// Set while one person is leaving and the next isn't known yet: nothing shows and nothing is sent.
    @ObservationIgnored private var between = false
    /// Someone is signed in and known: there is a list to report and to add to.
    var settled: Bool { !between && !person.isEmpty }

    /// The server said who is signed in. Their downloads show; anyone else's wait on this Mac, untouched.
    func signedIn(_ m: Me) {
        let was = between
        between = false
        be(downloadsPerson(now: person, signedIn: m.signedIn, locked: m.locked == true, name: m.name, server: m.server), id: downloadsId(id: m.id, server: m.server), again: was)
    }
    /// Someone is switching: nobody's downloads until the server says who it is now.
    func leaving() { guard !between else { return }; between = true; be(person, again: true) }
    private func be(_ who: String, id: String = "", again: Bool = false) {
        let changed = who != person
        // Their number, kept for when the server can't say (locked, or no connection): what they download then carries it too.
        let number = id.isEmpty ? (changed ? "" : personId) : id
        let numbered = number != personId
        if numbered { personId = number; UserDefaults.standard.set(number, forKey: "downloadsId") }
        guard changed || again || numbered || items.values.contains(where: { $0.owner != who }) || others.contains(where: { ($0.owner ?? "").isEmpty }) else { return }
        // What is being fetched for the person leaving stops, and carries on from there when they are back.
        if changed || between { for t in running.values { t.cancel() } }
        var all = Array(items.values) + others
        let claimed = !who.isEmpty && all.contains { ($0.owner ?? "").isEmpty }
        if claimed { for i in all.indices where (all[i].owner ?? "").isEmpty { all[i].owner = who } }
        let followed = downloadsFollowed(all.map { ($0.owner, $0.ownerId) }, who, number)
        var moved = false
        for i in all.indices where all[i].owner != followed[i].owner || all[i].ownerId != followed[i].id { all[i].owner = followed[i].owner; all[i].ownerId = followed[i].id; moved = true }
        person = who
        if changed { UserDefaults.standard.set(who, forKey: "downloadsPerson") }
        let show = between ? "" : who
        items = Dictionary(all.filter { downloadsMine($0.owner, show) }.map { ($0.key, $0) }) { a, _ in a }
        others = all.filter { !downloadsMine($0.owner, show) }
        othersSize = all.filter { !downloadsMine($0.owner, who) && $0.done }.reduce(0) { $0 + $1.size }
        told = Self.telling(items)
        if claimed || moved { write() }
        if changed || again { progress = [:]; speed = [:]; since = [:]; Tracked.shared.person(show) }
        if !between { go() }
    }
    /// This very download is still the signed-in person's (not deleted, and nobody else has taken over).
    private func still(_ d: Kept) -> Bool { !between && items[d.key].map { $0.owner == d.owner } == true }
    /// The owner clears away what others left here, such as after a person or the server was renamed.
    func deleteOthers() {
        guard settled else { return }
        for d in others { remove(d) }
        others = []; othersSize = 0
        write()
    }
    private func remove(_ d: Kept) {
        try? FileManager.default.removeItem(atPath: d.file)
        try? FileManager.default.removeItem(atPath: d.file + ".part")
        try? FileManager.default.removeItem(atPath: (d.file as NSString).deletingPathExtension + ".mp4.part")
        try? FileManager.default.removeItem(atPath: (d.file as NSString).deletingPathExtension + ".mp4.part.pieces")
        try? FileManager.default.removeItem(at: poster(d))
    }
    /// Bytes so far and in all (or a fraction, for converted copies), for downloads still running.
    private(set) var progress: [String: (done: Double, total: Double)] = [:]
    /// Bytes a second and seconds left, for downloads still running.
    private(set) var speed: [String: (rate: Double, left: Double)] = [:]
    @ObservationIgnored private var since: [String: (at: Date, done: Double, bytes: Double)] = [:]
    var quality = UserDefaults.standard.string(forKey: "downloadQuality") ?? "auto" { didSet { UserDefaults.standard.set(quality, forKey: "downloadQuality") } }
    static let qualities = [("auto", "Automatic (recommended)"), ("original", "Original, biggest and best"), ("smaller", "Smaller, about 1 GB an hour")]

    @ObservationIgnored private var busy: Set<String> = []
    @ObservationIgnored private var workers = 0
    @ObservationIgnored private var tries: [String: Int] = [:]
    @ObservationIgnored private var running: [String: Task<Void, Error>] = [:]
    @ObservationIgnored private var sending = false
    @ObservationIgnored private let watch = NWPathMonitor()
    @ObservationIgnored private var online = true

    /// The app's own storage: Application Support, not the Downloads folder.
    let folder: URL = {
        let u = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0].appendingPathComponent("Frontarr/Downloads", isDirectory: true)
        try? FileManager.default.createDirectory(at: u, withIntermediateDirectories: true)
        return u
    }()
    private var list: URL { folder.appendingPathComponent("downloads.json") }

    func attach(_ m: Model) {
        guard model == nil else { return }
        model = m
        if let d = try? Data(contentsOf: list), let l = try? JSONDecoder().decode([Kept].self, from: d) { others = l }
        // The last person known, so their downloads show with no connection too. Before downloads had owners: whose copy the Mac kept.
        person = UserDefaults.standard.string(forKey: "downloadsPerson") ?? m.kept?.who ?? ""
        personId = UserDefaults.standard.string(forKey: "downloadsId") ?? ""
        be(person, again: true)
        // Back online: send what was watched meanwhile, and load the library again if it couldn't be.
        watch.pathUpdateHandler = { p in
            let up = p.status == .satisfied
            Task { @MainActor in
                let was = Downloads.shared.online
                Downloads.shared.online = up
                guard up, !was else { return }
                try? await Task.sleep(for: .milliseconds(2500))
                if let m = Downloads.shared.model, m.problem != nil, !Lock.shared.keepOffline { await m.load() }
                await Downloads.shared.send()
                Tracked.shared.soon()
            }
        }
        watch.start(queue: .global(qos: .utility))
        Tracked.shared.start()
    }

    @ObservationIgnored private var told = ""
    private static func telling(_ items: [String: Kept]) -> String { items.values.map { "\($0.key):\($0.done):\($0.failed)" }.sorted().joined(separator: ",") }
    private func save(track: Bool = true) {
        // A download started, ended or went: the server hears soon.
        let now = Self.telling(items)
        if now != told { told = now; if track { Tracked.shared.soon() } }
        write()
    }
    /// Everyone's, in one file: the signed-in person's and the others' as they were.
    private func write() {
        guard let d = try? JSONEncoder().encode(Array(items.values) + others) else { return }
        try? d.write(to: list, options: .atomic)
    }
    private func change(_ key: String, _ f: (inout Kept) -> Void) { guard var d = items[key] else { return }; f(&d); items[key] = d; save() }
    /// The same, for one download that was being fetched: left alone once it is no longer the signed-in person's.
    private func change(_ d: Kept, _ f: (inout Kept) -> Void) { if still(d) { change(d.key, f) } }

    func has(_ key: String) -> Bool { items[key] != nil }
    /// The download of this title when it is complete.
    func ready(_ key: String) -> Kept? { items[key].flatMap { $0.done && FileManager.default.fileExists(atPath: $0.file) ? $0 : nil } }
    func url(_ d: Kept) -> URL { URL(fileURLWithPath: d.file) }
    /// Beside its file: each person's files are in a folder of their own, so two people can keep the same film.
    func poster(_ d: Kept) -> URL { URL(fileURLWithPath: d.file).deletingLastPathComponent().appendingPathComponent(d.key + ".jpg") }

    // ---- getting ----

    private struct Ask: Encodable {
        var session, quality: String; var offset = 0, version = 0; var containers = ["mp4", "mov", "m4v"], video = ["h264", "hevc"], audio = ["aac", "mp3", "ac3", "eac3", "alac"]
        var home = false, smaller = false, remux = true
    }
    private struct Answer: Decodable { var url: String; var duration: Double?; var size: Double?; var direct: Bool?; var remux: Bool?; var markers: [Marker]?; var chapters: [Chapter]? }

    /// Asks the server how to fetch this title: the original, repackaged, or a smaller copy.
    private func ask(_ key: String, _ choice: String, home: Bool, session: String) async throws -> Answer {
        guard let model else { throw Failure("Not ready.") }
        let a: Answer = try await model.post("download/" + key, Ask(session: session, quality: choice == "original" ? "original" : "", home: home, smaller: choice == "smaller"))
        // A server from before December 21 converts to MKV, which this player can't open: ask for its stream of pieces instead.
        if a.direct != true, a.remux != true, !a.url.contains(".m3u8") { end(key, session); return try await model.post("play/" + key, Ask(session: session, quality: "phone")) }
        return a
    }

    /// Plex stops making a copy nobody will fetch: else it carries on, and slows the next one down.
    private func end(_ key: String, _ session: String?) {
        guard let session, let model else { return }
        // On its own, so a cancelled download still sends it.
        Task { try? await model.tell("progress", Progress(key: key, session: session, state: "ended", time: 0, duration: 0)) }
    }

    /// Starts downloading this film or episode. `size` is the original file's, when known.
    func get(_ c: Card, size: Double = 0) {
        guard ["movie", "episode"].contains(c.type), !has(c.key), settled, let model else { return }
        let mine = person
        Task {
            await model.attempt {
                // The server keeps the original whenever this Mac plays it (always at home), and repackages instead of converting.
                let home = await model.nearest().home
                let s = newSession()
                let a = try await ask(c.key, quality, home: home, session: s)
                let direct = a.direct == true && !a.url.contains(".m3u8")
                // A stream is asked for again when it's fetched, so Plex needn't keep making this one.
                if !direct { end(c.key, s) }
                var d = Kept(key: c.key, type: c.type, title: c.title, show: c.show, showKey: c.showKey, season: c.season, episode: c.episode, year: c.year,
                             duration: (c.duration ?? 0) > 0 ? c.duration! : a.duration ?? 0, path: a.url, hls: !direct, expect: direct ? a.size ?? 0 : 0,
                             position: c.offset ?? 0, watched: c.watched == true, markers: a.markers, chapters: a.chapters)
                guard settled, person == mine, !has(c.key) else { return } // someone else took over while the server was asked
                let own = folder.appendingPathComponent(downloadsTag(mine), isDirectory: true)
                try? FileManager.default.createDirectory(at: own, withIntermediateDirectories: true)
                d.file = own.appendingPathComponent(c.key + "." + (direct ? Self.kind(a.url) : "mp4")).path
                d.asked = quality
                d.owner = mine
                d.ownerId = personId.isEmpty ? nil : personId
                items[c.key] = d
                save()
                // The poster, so the Downloads page looks right with no connection.
                if let u = model.image(c.picture), let (data, r) = try? await URLSession.shared.data(from: u), (r as? HTTPURLResponse)?.statusCode == 200 { try? data.write(to: poster(d)) }
                go()
            }
        }
    }
    private static func kind(_ path: String) -> String {
        let k = (path.split(separator: "?").first.map(String.init) ?? path).split(separator: "/").last.flatMap { $0.contains(".") ? $0.split(separator: ".").last : nil }.map { $0.lowercased() } ?? "mp4"
        return (2...4).contains(k.count) && k.allSatisfy(\.isLetter) || k == "mp4" || k == "m4v" ? k : "mp4"
    }

    /// Downloads that stopped: start them again.
    func again(_ key: String) { tries[key] = 0; change(key) { $0.failed = false; $0.why = nil }; go() }

    /// quiet: the server asked for it, and hears it's gone straight away.
    func delete(_ key: String, quiet: Bool = false) {
        guard settled, let d = items[key] else { return }
        running[key]?.cancel()
        end(key, d.plex)
        remove(d)
        progress[key] = nil
        items[key] = nil
        save(track: !quiet)
        // What was watched still reaches Plex.
        if d.pending { Task { await sendOne(d) } }
    }

    /// Fetches whatever isn't finished, two at a time.
    func go() {
        while workers < 2, items.values.contains(where: { !$0.done && !$0.failed && !busy.contains($0.key) }) {
            workers += 1
            stayAwake()
            Task { await work(); workers -= 1; stayAwake() }
        }
    }

    @ObservationIgnored private var awake: NSObjectProtocol?
    /// Those waiting for the lock to be opened, which can take days: the Mac may sleep meanwhile.
    @ObservationIgnored private var held = 0
    /// While something downloads, macOS neither slows the app down (App Nap) nor puts the Mac to
    /// sleep for want of use, also with the window closed. The screen still turns off.
    private func stayAwake() {
        if workers > held, awake == nil { awake = ProcessInfo.processInfo.beginActivity(options: .userInitiated, reason: "Downloading films and episodes") }
        else if workers <= held, let a = awake { ProcessInfo.processInfo.endActivity(a); awake = nil }
    }

    private func work() async {
        while let d = items.values.sorted(by: { $0.added < $1.added }).first(where: { !$0.done && !$0.failed && !busy.contains($0.key) }) {
            let key = d.key
            busy.insert(key)
            let t = Task { try await fetch(d) }
            running[key] = t
            var why = ""
            do { try await t.value } catch { why = error.localizedDescription }
            running[key] = nil
            busy.remove(key)
            progress[key] = nil
            speed[key] = nil
            since[key] = nil
            guard still(d) else { continue } // deleted meanwhile, or someone else is signed in now
            if why.isEmpty { tries[key] = nil; continue }
            // No network at all: wait for it, however long, without counting it as a try.
            if !online {
                change(key) { $0.why = why }
                while !online, still(d) { try? await Task.sleep(for: .seconds(3)) }
                try? await Task.sleep(for: .seconds(3))
                continue
            }
            // The account's lock is shut: carry on when it's open again.
            if why.contains("423") || Lock.shared.serverShut {
                Lock.shared.refused()
                change(key) { $0.why = "Waiting for Frontarr to be unlocked." }
                held += 1; stayAwake()
                while Lock.shared.serverShut, still(d) { try? await Task.sleep(for: .seconds(2)) }
                held -= 1; stayAwake()
                continue
            }
            // Lost the connection: wait, and carry on from where it stopped.
            let n = (tries[key] ?? 0) + 1
            tries[key] = n
            change(key) { $0.why = why }
            if n >= 4 { change(key) { $0.failed = true } } else { try? await Task.sleep(for: .seconds(10 * n)) }
        }
    }

    /// How far, and how fast: bytes a second over the last few seconds, and the time left from how the fraction moves.
    private func moved(_ key: String, fraction f: Double, bytes: Double, total: Double) {
        progress[key] = (total > 0 ? bytes : f, total > 0 ? total : 1)
        let now = Date.now
        guard let s = since[key] else { since[key] = (now, f, bytes); return }
        let dt = now.timeIntervalSince(s.at)
        guard dt >= 2 else { return }
        if bytes > s.bytes { tries[key] = 0 } // it's coming in again, so earlier trouble no longer counts
        let rate = (bytes - s.bytes) / dt, pace = (f - s.done) / dt
        let left = pace > 0 ? (1 - f) / pace : 0
        // Smoothed, so the figures don't jump about.
        let old = speed[key]
        speed[key] = old.map { ($0.rate * 0.6 + rate * 0.4, left > 0 ? $0.left * 0.5 + left * 0.5 : $0.left) } ?? (rate, left)
        since[key] = (now, f, bytes)
    }

    private func fetch(_ d: Kept) async throws {
        guard let model else { throw Failure("Not ready.") }
        let key = d.key
        // The home address whenever it answers.
        let (base, home) = await model.nearest()
        if d.hls {
            // Each try asks for a new stream, so an ended Plex session never sticks.
            let choice = ["auto", "original", "smaller"].contains(d.asked ?? "") ? d.asked! : "auto"
            // The copy Plex was making when the app quit or the connection dropped isn't needed now.
            end(key, items[key]?.plex)
            let session = newSession()
            change(d) { $0.plex = session }
            let a = try await ask(key, choice, home: home, session: session)
            guard a.url.contains(".m3u8"), let s = URL(string: base + a.url) else { end(key, session); throw Failure("The server sent the original instead of a stream. Delete this and download it again.") }
            let to = URL(fileURLWithPath: (d.file as NSString).deletingPathExtension + ".mp4")
            let part = URL(fileURLWithPath: to.path + ".part")
            // Repackaged pieces are ready at once, so several come together; a converted copy is made in order.
            do {
                try await StreamFetch().run(s, to: part, together: a.remux == true ? 4 : 1) { [weak self] f, b in Task { @MainActor in if self?.still(d) == true { self?.moved(key, fraction: f, bytes: b, total: 0) } } }
            } catch {
                end(key, session)
                change(d) { $0.plex = nil }
                throw error
            }
            end(key, session)
            guard still(d) else { throw CancellationError() }
            change(d) { $0.plex = nil }
            try? FileManager.default.removeItem(at: to)
            try FileManager.default.moveItem(at: part, to: to)
            change(d) { $0.done = true; $0.file = to.path; $0.size = Self.bytes(to); $0.why = nil }
        } else {
            guard let u = URL(string: base + d.path) else { throw Failure("The address isn’t valid.") }
            let part = URL(fileURLWithPath: d.file + ".part")
            let got = try await FileFetch(part).run(u, expect: d.expect) { [weak self] a, b in Task { @MainActor in if self?.still(d) == true { self?.moved(key, fraction: b > 0 ? a / b : 0, bytes: a, total: b) } } }
            // The original must be exactly as big as Plex says.
            if d.expect > 0 && Double(got) != d.expect { try? FileManager.default.removeItem(at: part); throw Failure("incomplete: \(got) of \(Int64(d.expect)) bytes") }
            guard still(d) else { throw CancellationError() }
            try? FileManager.default.removeItem(atPath: d.file)
            try FileManager.default.moveItem(at: part, to: URL(fileURLWithPath: d.file))
            change(d) { $0.done = true; $0.size = Double(got); $0.why = nil }
        }
    }

    static func bytes(_ u: URL) -> Double {
        var isDir: ObjCBool = false
        guard FileManager.default.fileExists(atPath: u.path, isDirectory: &isDir) else { return 0 }
        if !isDir.boolValue { return Double((try? FileManager.default.attributesOfItem(atPath: u.path)[.size] as? Int64) ?? 0) }
        var n = 0.0
        for case let f as URL in FileManager.default.enumerator(at: u, includingPropertiesForKeys: [.fileSizeKey]) ?? FileManager.DirectoryEnumerator() { n += Double((try? f.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? 0) }
        return n
    }

    // ---- how far each one is ----

    func shownSize(_ d: Kept) -> Double { d.done ? d.size : d.hls ? 0 : progress[d.key]?.done ?? 0 }
    /// " · 12.4 MB/s · 2 min left"
    static func pace(_ s: (rate: Double, left: Double)?) -> String {
        guard let s, s.rate > 0 else { return "" }
        let left = s.left <= 0 ? "" : s.left < 60 ? " · under a minute left" : " · \(Int((s.left / 60).rounded())) min left"
        return " · " + ByteCountFormatter.string(fromByteCount: Int64(s.rate), countStyle: .file) + "/s" + left
    }
    var used: Double { items.values.reduce(0) { $0 + shownSize($1) } }
    var free: Double { Double((try? folder.resourceValues(forKeys: [.volumeAvailableCapacityForImportantUsageKey]).volumeAvailableCapacityForImportantUsage) ?? 0) }

    // ---- where it was left ----

    /// Where to start this download (seconds): where it was left on this device when that hasn't reached Plex yet.
    func startAt(_ key: String, _ asked: Double) -> Double {
        guard let d = ready(key), d.pending else { return asked }
        return d.resume / 1000
    }
    /// Plex said where this was left: keep that, unless this device knows better.
    func heard(_ c: Card) {
        guard let d = items[c.key], !d.pending, d.position != c.offset ?? 0 || d.watched != (c.watched == true) else { return }
        change(c.key) { $0.position = c.offset ?? 0; $0.watched = c.watched == true }
    }
    /// A downloaded title was played this far (ms). Kept, and sent to Plex when that works.
    func played(_ key: String, time: Double, duration: Double) {
        guard has(key), time > 0 else { return }
        Lock.shared.used(watching: true)
        let name = model?.me?.name
        change(key) { d in d.position = time; d.pending = true; d.who = name; if duration > 0 { d.duration = duration; if time >= duration * 0.9 { d.watched = true } } }
    }
    /// Plex has this position now.
    func sent(_ key: String, time: Double) { if items[key]?.position == time { change(key) { $0.pending = false } } }

    /// Sends every position Plex hasn't had yet. Kept for later when it fails.
    func send() async {
        guard !sending else { return }
        sending = true
        defer { sending = false }
        for d in items.values where d.pending { await sendOne(d) }
    }
    private func sendOne(_ d: Kept) async {
        guard let model, d.who == nil || d.who == model.me?.name else { return }
        let p = Progress(key: d.key, session: newSession(), state: "stopped", time: Int(d.position), duration: Int(d.duration))
        if (try? await model.tell("progress", p)) != nil { sent(d.key, time: d.position); model.changes += 1 }
    }

    /// The next downloaded episode of the same show.
    func after(_ key: String) -> Card? {
        guard let d = items[key], d.type == "episode" else { return nil }
        let s = d.season ?? 0, e = d.episode ?? 0
        return items.values.filter { $0.showKey == d.showKey && $0.done && (($0.season ?? 0) > s || ($0.season ?? 0) == s && ($0.episode ?? 0) > e) }
            .min { (($0.season ?? 0), ($0.episode ?? 0)) < (($1.season ?? 0), ($1.episode ?? 0)) }?.card
    }
}

/// Fetches one whole file, carrying on from where it stopped when the server allows.
final class FileFetch: NSObject, URLSessionDataDelegate, @unchecked Sendable {
    private let file: URL
    private var out: FileHandle?
    private var have: Int64 = 0
    private var total: Double = 0
    private var shown = Date.distantPast
    private var failure: Error?
    private var cont: CheckedContinuation<Int64, Error>?
    private var moved: ((Double, Double) -> Void)?
    private lazy var session: URLSession = {
        let c = URLSessionConfiguration.default
        c.timeoutIntervalForRequest = 120
        c.waitsForConnectivity = false
        return URLSession(configuration: c, delegate: self, delegateQueue: nil)
    }()
    init(_ file: URL) { self.file = file }

    /// Returns how big the file is once complete.
    func run(_ u: URL, expect: Double, moved: @escaping (Double, Double) -> Void) async throws -> Int64 {
        self.moved = moved
        total = expect
        have = (try? FileManager.default.attributesOfItem(atPath: file.path)[.size] as? Int64) ?? 0
        var r = URLRequest(url: u)
        if have > 0 { r.setValue("bytes=\(have)-", forHTTPHeaderField: "Range") }
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { c in cont = c; session.dataTask(with: r).resume() }
        } onCancel: { session.invalidateAndCancel() }
    }

    func urlSession(_ s: URLSession, dataTask: URLSessionDataTask, didReceive r: URLResponse) async -> URLSession.ResponseDisposition {
        let code = (r as? HTTPURLResponse)?.statusCode ?? 0
        guard code == 200 || code == 206 else { failure = Failure("HTTP \(code)"); return .cancel }
        if code == 200 { have = 0; FileManager.default.createFile(atPath: file.path, contents: nil) }
        else if !FileManager.default.fileExists(atPath: file.path) { FileManager.default.createFile(atPath: file.path, contents: nil) }
        out = try? FileHandle(forWritingTo: file)
        _ = try? out?.seekToEnd()
        if r.expectedContentLength > 0 { total = Double(have + r.expectedContentLength) }
        return out == nil ? .cancel : .allow
    }
    func urlSession(_ s: URLSession, dataTask: URLSessionDataTask, didReceive data: Data) {
        do { try out?.write(contentsOf: data) } catch { failure = error; dataTask.cancel(); return }
        have += Int64(data.count)
        if Date.now.timeIntervalSince(shown) > 0.5 { shown = .now; moved?(Double(have), max(total, Double(have) + 1)) }
    }
    func urlSession(_ s: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        try? out?.close()
        out = nil
        s.finishTasksAndInvalidate()
        let c = cont
        cont = nil
        if let e = failure ?? error { c?.resume(throwing: e) } else { c?.resume(returning: have) }
    }
}

/// Fetches a stream of MP4 pieces from Plex and joins them into one MP4 file,
/// which plays with no connection. How far it got is kept beside the file, so
/// it carries on there after the app quits or the connection drops.
final class StreamFetch: @unchecked Sendable {
    private let session: URLSession = {
        let c = URLSessionConfiguration.default
        c.timeoutIntervalForRequest = 300 // Plex may think a while before a piece is ready
        c.waitsForConnectivity = false
        return URLSession(configuration: c)
    }()
    deinit { session.finishTasksAndInvalidate() }

    private func text(_ u: URL) async throws -> String {
        let (d, r) = try await session.data(from: u)
        let code = (r as? HTTPURLResponse)?.statusCode ?? 0
        guard code == 200 else { throw Failure("HTTP \(code) for the stream’s list") }
        return String(decoding: d, as: UTF8.self)
    }
    private static func lines(_ t: String) -> [String] { t.split(whereSeparator: \.isNewline).map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty } }

    private func piece(_ u: URL, _ i: Int, of n: Int) async throws -> Data {
        var why = ""
        for k in 0..<3 {
            if k > 0 { try await Task.sleep(for: .seconds(3 * k)) }
            do {
                let (d, r) = try await session.data(from: u)
                let code = (r as? HTTPURLResponse)?.statusCode ?? 0
                if code == 200 && !d.isEmpty { return d }
                why = "HTTP \(code)"
            } catch is CancellationError { throw CancellationError() } catch { why = error.localizedDescription }
        }
        throw Failure("Piece \(i) of \(n) didn’t come: \(why)")
    }

    /// `together`: how many pieces to ask for at once. `moved` gets the fraction done and the bytes so far.
    func run(_ master: URL, to file: URL, together: Int = 1, moved: @escaping (Double, Double) -> Void) async throws {
        // The first list names the stream's own list, which names its pieces.
        var list = master, body = try await text(master)
        if body.contains("#EXT-X-STREAM-INF"), let v = Self.lines(body).first(where: { !$0.hasPrefix("#") }), let u = URL(string: v, relativeTo: master)?.absoluteURL {
            list = u
            body = try await text(u)
        }
        let all = Self.lines(body)
        guard let map = all.first(where: { $0.hasPrefix("#EXT-X-MAP:") }), let r = map.range(of: "URI=\""), let end = map[r.upperBound...].firstIndex(of: "\""),
              let start = URL(string: String(map[r.upperBound..<end]), relativeTo: list)?.absoluteURL else {
            throw Failure("Plex sent this copy in a form this Mac can’t keep (no MP4 pieces).")
        }
        let pieces = all.filter { !$0.hasPrefix("#") }.compactMap { URL(string: $0, relativeTo: list)?.absoluteURL }
        guard !pieces.isEmpty else { throw Failure("Plex’s stream had nothing in it.") }
        let urls = [start] + pieces
        // Where it got to last time: "pieces bytes of-pieces". Carried on only when the stream has as many pieces.
        let mark = URL(fileURLWithPath: file.path + ".pieces")
        var from = 0
        if let t = try? String(contentsOf: mark, encoding: .utf8) {
            let f = t.split(separator: " ").compactMap { Int64($0) }
            let have = (try? FileManager.default.attributesOfItem(atPath: file.path)[.size] as? Int64) ?? 0
            if f.count == 3, f[2] == Int64(urls.count), f[0] > 0, f[0] < f[2], f[1] <= have, let h = try? FileHandle(forWritingTo: file) {
                try? h.truncate(atOffset: UInt64(f[1])); try? h.close(); from = Int(f[0])
            }
        }
        if from == 0 { FileManager.default.createFile(atPath: file.path, contents: nil) }
        let out = try FileHandle(forWritingTo: file)
        defer { try? out.close() }
        var bytes = Double(try out.seekToEnd())
        var next = from
        // A few pieces in flight, written in order.
        try await withThrowingTaskGroup(of: (Int, Data).self) { g in
            var waiting: [Int: Data] = [:], asked = from
            func more() { while asked < urls.count, asked < next + max(1, together) { let i = asked, u = urls[i]; g.addTask { (i, try await self.piece(u, i, of: urls.count)) }; asked += 1 } }
            more()
            while let (i, d) = try await g.next() {
                waiting[i] = d
                while let d = waiting.removeValue(forKey: next) {
                    try out.write(contentsOf: d)
                    bytes += Double(d.count)
                    next += 1
                    try? "\(next) \(Int64(bytes)) \(urls.count)".write(to: mark, atomically: true, encoding: .utf8)
                    moved(Double(next) / Double(urls.count), bytes)
                }
                try Task.checkCancellation()
                more()
            }
        }
        try? FileManager.default.removeItem(at: mark)
    }
}

// ---- what shows ----

func fileSize(_ n: Double) -> String { ByteCountFormatter.string(fromByteCount: Int64(n), countStyle: .file) }

/// Download, cancel or remove one film or episode.
struct DownloadButton: View {
    @Environment(Model.self) private var model
    let card: Card
    var size: Double = 0
    @State private var asking = false
    var body: some View {
        let dl = Downloads.shared, d = dl.items[card.key]
        Group {
            if let d {
                if d.failed { Button("Download failed: try again", systemImage: "exclamationmark.arrow.circlepath") { dl.again(card.key) }.help(d.why ?? "") }
                else if !d.done {
                    let p = dl.progress[card.key]
                    Button("Cancel download" + (p.map { $0.total > 0 ? " (\(Int($0.done * 100 / $0.total))%)" : "" } ?? ""), systemImage: "arrow.down.circle.dotted") { asking = true }
                } else { Button("Downloaded · Remove", systemImage: "checkmark.circle.fill") { asking = true } }
            } else {
                Button("Download" + (size > 0 && dl.quality == "original" ? " (\(fileSize(size)))" : ""), systemImage: "arrow.down.circle") { dl.get(card, size: size) }
            }
        }
        .onAppear { dl.heard(card) }
        .confirmationDialog(d?.done == true ? "Remove the download of “\(card.title)” from this Mac? It stays in Plex." : "Stop downloading “\(card.title)”?", isPresented: $asking) {
            Button(d?.done == true ? "Remove" : "Cancel download", role: .destructive) { dl.delete(card.key) }
            Button("Keep it", role: .cancel) {}
        }
    }
}

/// Everything kept on this device. Also what shows when Frontarr can't be reached.
struct DownloadsView: View {
    @Environment(Model.self) private var model
    @Environment(\.play) private var play
    var offline = false
    @State private var removing: Kept?
    @State private var clearing = false
    var body: some View {
        @Bindable var dl = Downloads.shared
        let all = dl.items.values.sorted { (($0.show ?? $0.title).lowercased(), $0.season ?? 0, $0.episode ?? 0) < (($1.show ?? $1.title).lowercased(), $1.season ?? 0, $1.episode ?? 0) }
        List {
            if !Tracked.shared.removed.isEmpty {
                Section {
                    let r = Tracked.shared.removed
                    Text(r.count == 1 ? "The owner removed “\(r[0])” from this Mac." : "The owner removed \(r.count) downloads from this Mac: \(r.joined(separator: ", ")).")
                    Button("OK") { Tracked.shared.removed = [] }
                }
            }
            if !Tracked.shared.stopped.isEmpty { Text(Tracked.shared.stopped).foregroundStyle(.red) }
            Section {
                Text((offline ? "You’re offline, so only downloads can be played.\n" : "") + "Downloads use \(fileSize(dl.used)) · \(fileSize(dl.free)) free on this Mac").foregroundStyle(.secondary)
                LabeledContent("Download quality", value: Downloads.qualities.first { $0.0 == dl.quality }?.1 ?? "")
                Button("Change in Settings") { Door.shared.ask(.page("settings")) }
            }
            // Other people's downloads are never listed, only that they take room. The owner can clear them away.
            if dl.othersSize > 0 {
                Section {
                    Text("Other people’s downloads on this Mac use \(fileSize(dl.othersSize)). They show when that person is signed in.").foregroundStyle(.secondary)
                    if model.me?.owner == true, !model.onCopy { Button("Delete them") { clearing = true } }
                }
            }
            if all.isEmpty { Text("Nothing is downloaded yet.\n\nOpen a film or an episode and choose Download to watch it with no connection.").foregroundStyle(.secondary).padding(.vertical) }
            ForEach(all) { d in row(d) }
        }
        .task { await dl.send() }
        .confirmationDialog("Delete the download of “\(removing?.title ?? "")” from this Mac? It stays in Plex.", isPresented: Binding(get: { removing != nil }, set: { if !$0 { removing = nil } })) {
            Button("Delete", role: .destructive) { if let k = removing?.key { dl.delete(k) }; removing = nil }
            Button("Keep it", role: .cancel) { removing = nil }
        }
        .confirmationDialog("Delete every download on this Mac that other people made? They stay in Plex.", isPresented: $clearing) {
            Button("Delete", role: .destructive) { dl.deleteOthers() }
            Button("Keep them", role: .cancel) {}
        }
    }
    func row(_ d: Kept) -> some View {
        let dl = Downloads.shared, p = dl.progress[d.key]
        return HStack(spacing: 14) {
            LocalPicture(url: dl.poster(d), name: d.heading).frame(width: 56)
            VStack(alignment: .leading, spacing: 3) {
                Text(d.heading).font(.body.weight(.medium)).lineLimit(1)
                if !d.detail.isEmpty { Text(d.detail).foregroundStyle(.secondary).lineLimit(1) }
                if d.failed {
                    Text("Download failed").foregroundStyle(.red)
                    if let w = d.why { Text("Why: " + w).font(.caption).foregroundStyle(.secondary).lineLimit(3) }
                } else if !d.done {
                    let f = p.map { $0.total > 0 ? $0.done / $0.total : 0 } ?? 0
                    Text(p == nil ? (d.why.map { "Trying again soon. " + $0 } ?? "Waiting to download…") : (d.hls ? "Downloading \(Int(f * 100))%" : "Downloading \(Int(f * 100))% · \(fileSize(p!.done)) of \(fileSize(p!.total))") + Downloads.pace(dl.speed[d.key])).font(.caption).foregroundStyle(.secondary)
                    ProgressView(value: f).frame(maxWidth: 360)
                } else {
                    let c = d.card
                    Text([fileSize(d.size), c.watched == true && (c.offset ?? 0) == 0 ? "Watched" : (c.offset ?? 0) > 0 ? "Left at " + clock((c.offset ?? 0) / 1000) : length(d.duration) ?? "", d.pending ? "not sent to Plex yet" : ""].filter { !$0.isEmpty }.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary)
                }
            }
            Spacer(minLength: 0)
            if d.done { Button((d.card.offset ?? 0) > 0 ? "Resume" : "Play", systemImage: "play.fill") { play.card(d.card) }.mainButton() }
            if d.failed { Button("Try again") { dl.again(d.key) } }
            Button(d.done || d.failed ? "Delete" : "Cancel") { removing = d }.buttonStyle(.borderless)
        }.padding(.vertical, 4)
    }
}

/// What shows when Frontarr can't be reached but something is downloaded.
struct OfflineView: View {
    @Environment(Model.self) private var model
    let problem: String
    var body: some View {
        NavigationStack {
            VStack(alignment: .leading, spacing: 0) {
                Text(problem).foregroundStyle(.secondary).padding(.horizontal).padding(.top, 8)
                DownloadsView(offline: true)
            }
            .navigationTitle("Downloads")
            .toolbar { Button("Try connecting") { Task { await model.load() } }; Button("Change addresses") { model.moving = true } }
        }
        // A VPN can hide the network coming back, so look quietly every little while.
        .task { while !Task.isCancelled { try? await Task.sleep(for: .seconds(15)); if model.problem != nil, !Lock.shared.keepOffline, let u = model.url("/healthz"), (try? await URLSession.shared.data(for: URLRequest(url: u, timeoutInterval: 3)))?.1 != nil { await model.load(); await Downloads.shared.send() } } }
    }
}

/// A poster kept on this device.
struct LocalPicture: View {
    let url: URL
    var name = ""
    var body: some View {
        Color.secondary.opacity(0.15).aspectRatio(2 / 3, contentMode: .fit)
            .overlay {
                if let i = NSImage(contentsOf: url) { Image(nsImage: i).resizable().scaledToFill() } else { Text(name).font(.caption2).foregroundStyle(.secondary).padding(3) }
            }
            .clipShape(.rect(cornerRadius: 6)).accessibilityHidden(true)
    }
}
