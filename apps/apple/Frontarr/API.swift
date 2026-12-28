import CryptoKit
import SwiftUI

// What the Frontarr server sends. Everything the apps show comes from it.

struct Card: Codable, Hashable, Identifiable {
    var key, type, title: String
    var year: Int?
    var thumb, show, showKey, showThumb: String?
    var season, episode: Int?
    var duration, offset: Double?
    var watched: Bool?
    var left: Int?
    var plain: Bool? // on Plex, not in Frontarr’s copy yet
    var nth: Int?    // in a whole list: how many times it came earlier in it
    var note: String? // a line under the title in place of the year: a show’s newest episode in “New TV”
    var id: String { key }
    var picture: String? { ["episode", "track"].contains(type) ? (showThumb ?? thumb) : thumb }
    var isSound: Bool { ["artist", "album", "track"].contains(type) }
    var number: String { "S\(season ?? 0) E\(episode ?? 0)" }
    var heading: String { type == "episode" ? show ?? title : title }
    var detail: String {
        switch type {
        case "episode": "\(number) · \(title)"
        case "album", "track": show ?? ""
        default: note ?? year.flatMap { $0 > 0 ? String($0) : nil } ?? ""
        }
    }
    var spoken: String { [heading, detail, watched == true ? "watched" : (left ?? 0) > 0 ? "\(left!) unwatched" : nil].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: ", ") }
}

struct Library: Codable, Hashable, Identifiable { var id, kind, title, type: String }

struct SideOrder: Codable, Hashable {
    var order: [String]?; var hidden: [String]?; var names: [String: String]?
    /// Groups and dividers, lists pinned from their page, and folded groups. Made in any Frontarr app.
    var extra: [SideExtra]?; var pins: [SidePin]?; var closed: [String]?
    /// The person's own arrangement: which group an entry was moved into (entry id to group id), and the groups in their order.
    var into: [String: String]?; var groups: [String]?
}
struct SideExtra: Codable, Hashable { var id, kind: String; var title: String? }
struct SidePin: Codable, Hashable { var id, href, title: String; var icon: String? }
/// One Home row's own poster size, filters and sorting, the same on every device.
struct RowOpt: Codable, Hashable { var size, sort, genre, decade, library: String?; var desc, unwatched: Bool? }

struct Me: Codable {
    var signedIn: Bool
    /// The account has a lock and it's shut; the server says nothing else then.
    var locked: Bool?
    var setUp: Bool?
    /// The server's number for this person: the same after a rename in Plex.
    var id: Int?
    var name, server: String?
    var owner, live, backtrackarr, dvr, reports: Bool?
    var sections: [Library]?
    var prefs: JSON?
    var names: [ShownName]?
}

/// One person's "Name to show", set in BackTrackarr.
struct ShownName: Codable, Hashable { var name: String; var display: String? }

struct Row: Codable, Identifiable { var title: String; var link: String?; var cards: [Card]; var total: Int?; var id: String { title } }
struct Home: Codable { var rows: [Row] }
struct Cards: Codable { var total: Int?; var cards: [Card]; var marks: [ListMark]? }

struct Person: Codable, Hashable { var tag: String; var role: String? }
struct FileInfo: Codable, Hashable {
    struct Stream: Codable, Hashable { var kind, title: String }
    var title: String
    var size: Double?
    var streams: [Stream]?
}
struct Detail: Codable {
    var card: Card
    var myRating: Double?
    var inContinue: Bool?
    var summary, tagline, studio, contentRating, art, resume: String?
    var genres, directors, badges, scores: [String]?
    var cast: [Person]?
    var links: [String: String]?
    var files: [FileInfo]?
    var seasons, episodes, albums, tracks: [Card]?
    /// What the Play button on a series starts, by Up next's logic.
    var next: Card?
}
struct Extra: Codable, Hashable, Identifiable { var key, title: String; var thumb: String?; var duration: Double?; var id: String { key } }
struct More: Codable { var extras: [Extra]?; var similar: [Card]? }

struct ListInfo: Codable, Hashable, Identifiable {
    var id: Int
    var name, kind, source: String
    var note: String?
    var edited: Bool?
    var rules: Smart?
    var plex: String?
    var count: Int?
    var group: String?
    var cards: [Card]?
    var isSmart: Bool { rules != nil || !(plex ?? "").isEmpty || kind == "smart" }
    var onPlex: Bool { source != "own" && !inBT && edited != true }
    /// Kept in BackTrackarr: changes go there, and its own changes come here.
    var inBT: Bool { source == "backtrackarr" }
    var whereNote: String { inBT ? " · kept in BackTrackarr" : onPlex ? " · on Plex" : " · only in Frontarr" }
}
/// next: what the Play button starts, by Up next's logic.
struct ListPage: Codable {
    var list: ListInfo; var total: Int; var cards: [Card]; var home: Bool?; var next: Card?
    /// Where this person is in the list, and whether they reached the end.
    var place: String?; var end, again: Bool?
    /// Smart lists: titles left out by hand, and how many are hidden.
    var out: [Card]?; var counts: [String: Int]?
    /// What Play all plays, whole series and seasons as their episodes. Not sent with a whole list.
    var queue: [Card]?
    /// A whole list (Whole.swift): its name on the server, whether there is anything to play, and the title at `place`.
    var view: String?; var plays: Bool?; var at: Card?
    /// The ordinary Plex playlist Frontarr keeps matching this one.
    struct Mirror: Codable { var on, made, gone: Bool?; var at: Double?; var note: String? }
    var mirror: Mirror?
}

struct Rule: Codable, Hashable, Identifiable {
    var id = UUID()
    var field, op, value, scope, match, kind: String?
    var rules: [Rule]?
    enum CodingKeys: String, CodingKey { case field, op, value, scope, match, rules, kind }
    var ready: Bool { rules != nil ? !rules!.isEmpty && rules!.allSatisfy(\.ready) : !(value ?? "").trimmingCharacters(in: .whitespaces).isEmpty }
}
struct Smart: Codable, Hashable {
    var type = "movie", match = "all"
    var rules: [Rule] = []
    var sort = "title"
    var desc = false
    var limit = 0
    var then: String?
    var thenDesc: Bool?
    /// "mixed": films, series, seasons and episodes together.
    var kinds: [String]?
    var unwatched: Bool?
    var newAt: String?
}
extension Smart {
    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: CodingKeys.self)
        type = try c.decodeIfPresent(String.self, forKey: .type) ?? ""
        match = try c.decodeIfPresent(String.self, forKey: .match) ?? "all"
        if match.isEmpty { match = "all" }
        rules = try c.decodeIfPresent([Rule].self, forKey: .rules) ?? []
        sort = try c.decodeIfPresent(String.self, forKey: .sort) ?? "title"
        if sort.isEmpty { sort = "title" }
        desc = try c.decodeIfPresent(Bool.self, forKey: .desc) ?? false
        limit = try c.decodeIfPresent(Int.self, forKey: .limit) ?? 0
        then = try c.decodeIfPresent(String.self, forKey: .then)
        thenDesc = try c.decodeIfPresent(Bool.self, forKey: .thenDesc)
        kinds = try c.decodeIfPresent([String].self, forKey: .kinds)
        unwatched = try c.decodeIfPresent(Bool.self, forKey: .unwatched)
        newAt = try c.decodeIfPresent(String.self, forKey: .newAt)
    }
}
struct SmartMenu: Codable {
    struct Group: Codable { var name: String; var fields: [String] }
    var fields, names: [String: String]
    var ops: [String: [String]]
    var groups: [Group]
    var sorts: [[String]]
    struct Starter: Codable, Hashable { var name: String; var blank: String?; var rules: Smart }
    var starters: [Starter]?
}

struct Track: Codable, Hashable, Identifiable { var id: Int; var title: String; var selected: Bool? }
struct Marker: Codable, Hashable { var type: String; var startTimeOffset, endTimeOffset: Double }
struct Chapter: Codable, Hashable { var title: String; var start: Double }
struct PlayInfo: Codable {
    var url, title: String
    var show: String?
    var season, episode, part, version: Int?
    var duration: Double
    var direct: Bool?
    var audio, subtitles, versions: [Track]?
    var markers: [Marker]?
    var chapters: [Chapter]?
    var next: Card?
    var bedtimeIn: Double?
    /// Subtitles this app draws itself, and where Plex's pictures for scrubbing are.
    var text: StreamText?
    var previews: String?
    var picture, mime: String? // for a Chromecast
}
struct ListenInfo: Codable { var url, title: String; var artist, album, albumKey, thumb: String?; var audiobook: Bool?; var duration, offset: Double; var bedtimeIn: Double?; var loudness: Loudness?; var lyrics: StreamText? }

struct Airing: Codable, Hashable { var title: String; var show, summary: String?; var begins, ends: Double; var channel, status: String?; var season, episode: Int?; var guid, type, logo, number, sub: String?; var series, new: Bool?; var kind, op, channelId: String?; var clash: Bool? }
struct Channel: Codable, Hashable, Identifiable { var id, dvr, number, name: String; var logo: String?; var fav, hidden: Bool?; var airings: [Airing] }
/// owner: whether this person may record (the owner, or someone the owner lets).
struct Guide: Codable { var channels: [Channel]; var now: Double; var from, until: Double?; var days: Int?; var owner: Bool? }
struct Recordings: Codable {
    struct Rule: Codable, Hashable { var title: String; var what, airings, library, state, thumb, sub, folder: String?; var next, last: Double?; var series: Bool?; var order: Int? }
    struct Recorded: Codable, Hashable { var key, type, title: String; var show, thumb: String?; var season, episode: Int?; var added: Double? }
    var now: Double?
    var rules: [Rule]
    var scheduled: [Airing]
    var failed: [Airing]?
    var recorded: [Recorded]?
    var tuners: Int?
    var canRecord, owner: Bool?
}
struct Photo: Codable, Hashable, Identifiable { var key, title: String; var album: Bool?; var thumb, taken: String?; var video: Bool?; var id: String { key } }
struct ArrApp: Codable, Identifiable {
    struct Job: Codable, Hashable { var title, status, left: String; var done: Double }
    var name: String
    var kind: String?
    var canAdd: Bool?
    var `default`: Bool?
    var next: String?
    var title: String?
    var label: String { title ?? name.capitalized }
    var connected: Bool
    var url: String?
    var error: String?
    var health, facts: [String]
    var queue: [Job]
    var missing: Int
    var id: String { name }
}

// Settings hold things this app doesn't know, so they are kept as they are.
enum JSON: Codable, Hashable {
    case object([String: JSON]), array([JSON]), string(String), number(Double), bool(Bool), null
    init(from d: Decoder) throws {
        let c = try d.singleValueContainer()
        if c.decodeNil() { self = .null }
        else if let v = try? c.decode(Bool.self) { self = .bool(v) }
        else if let v = try? c.decode(Double.self) { self = .number(v) }
        else if let v = try? c.decode(String.self) { self = .string(v) }
        else if let v = try? c.decode([JSON].self) { self = .array(v) }
        else { self = .object(try c.decode([String: JSON].self)) }
    }
    func encode(to e: Encoder) throws {
        var c = e.singleValueContainer()
        switch self {
        case .object(let v): try c.encode(v)
        case .array(let v): try c.encode(v)
        case .string(let v): try c.encode(v)
        case .number(let v): try c.encode(v)
        case .bool(let v): try c.encode(v)
        case .null: try c.encodeNil()
        }
    }
    subscript(k: String) -> JSON? {
        get { if case .object(let o) = self { o[k] } else { nil } }
        set { var o: [String: JSON] = [:]; if case .object(let x) = self { o = x }; o[k] = newValue; self = .object(o) }
    }
    var text: String? { if case .string(let s) = self { s } else { nil } }
    var flag: Bool? { if case .bool(let b) = self { b } else { nil } }
    func read<T: Decodable>(_ t: T.Type) -> T? { (try? JSONEncoder().encode(self)).flatMap { try? JSONDecoder().decode(t, from: $0) } }
    static func of<T: Encodable>(_ v: T) -> JSON { (try? JSONDecoder().decode(JSON.self, from: JSONEncoder().encode(v))) ?? .null }
}

/// The accounts used on this device, which the server remembers; the device still holds one sign-in only.
struct DeviceAccounts: Decodable {
    struct Account: Decodable, Identifiable { var id: Int; var name: String; var thumb: String?; var on, keep, pin, lock: Bool? }
    var accounts: [Account] = []
    /// "Keep me signed in as me" is on for whoever is signed in.
    var keep = false
    /// Opening the app asks who is watching.
    var pick = false
}

struct Failure: LocalizedError { var errorDescription: String?; var signedOut = false; var code = 0; init(_ s: String, signedOut: Bool = false, code: Int = 0) { errorDescription = s; self.signedOut = signedOut; self.code = code } }
private struct Said: Decodable { var error: String?; var locked, confirm: Bool? }
struct Done: Codable { var id: Int? }

@MainActor @Observable final class Model {
    /// Entering other addresses for Frontarr; the ones in use stay until new ones work.
    var moving = false
    /// The Settings window is the one in front, so messages show there.
    var settingsFront = false
    /// Audiobookshelf's libraries, through BackTrackarr; see Shelf.swift.
    var shelf: [BookShelf.Library] = []
    var address: String { didSet { UserDefaults.standard.set(address, forKey: "address") } }
    var me: Me?
    /// Names BackTrackarr sent along with something else, newer than `me`'s.
    var moreNames: [ShownName] = []
    /// The name a person goes by: their "Name to show" from BackTrackarr when
    /// there is one, else their own. Only for showing; what is sent stays the real name.
    func person(_ name: String) -> String {
        (moreNames + (me?.names ?? [])).first { $0.name.caseInsensitiveCompare(name) == .orderedSame && !($0.display ?? "").isEmpty }?.display ?? name
    }
    /// Home is used whenever it answers; away is for everywhere else.
    private(set) var home = "" { didSet { UserDefaults.standard.set(home, forKey: "home") } }
    private(set) var away = "" { didSet { UserDefaults.standard.set(away, forKey: "away") } }
    /// "auto" uses home when it answers; "home" and "away" stay with that one.
    private(set) var which = UserDefaults.standard.string(forKey: "which") ?? "auto" { didSet { UserDefaults.standard.set(which, forKey: "which") } }
    func pick(_ w: String) { which = w; Task { if await choose() { await load(); changes += 1 } } }
    @ObservationIgnored private var lostAt = Date.distantPast
    @ObservationIgnored private let quick: URLSession = {
        let c = URLSessionConfiguration.ephemeral
        c.timeoutIntervalForRequest = 2.5; c.httpShouldSetCookies = false; c.waitsForConnectivity = false
        return URLSession(configuration: c)
    }()
    var problem: String?
    /// The address in use didn't answer when last asked: the sign says so (Way).
    private(set) var noServer = false
    private func answered(_ yes: Bool) { if noServer == yes { noServer = !yes } }
    /// Back to home when it answers again, over to away when it stops, and whether anything answers at all.
    func lookAtWay() async {
        if await choose(afterLoss: noServer) { changes += 1 }
        let now = address
        let yes = await there(now, ticket(now))
        guard now == address else { return }
        // On the Mac's own copy: back to the server once it answers, and the pages ask again.
        if onCopy { if yes { await load(); if !onCopy { changes += 1 } }; return }
        let was = noServer
        answered(yes)
        if was, yes { changes += 1; catchUp() } // it is back: the pages ask again
        // Two looks without an answer: what the Mac kept is shown meanwhile.
        if was, !yes, keptReady, me?.signedIn == true, me?.locked != true, !Lock.shared.shut { enterCopy() }
    }

    // ---- the Mac's own copy, for reading when no server answers (Kept.swift) ----
    @ObservationIgnored let kept: KeptStore? = {
        let dir = URL.applicationSupportDirectory.appending(path: "Frontarr", directoryHint: .isDirectory)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return KeptStore(path: dir.appending(path: "kept.db").path)
    }()
    /// What shows comes from the copy: nothing is asked of the server, and nothing can be changed.
    private(set) var onCopy = false
    /// When the copy was last brought up to date, for the line that says so.
    private(set) var keptAsOf: Date?
    /// Changes made here that the server doesn't have yet.
    private(set) var keptWaiting = 0
    var keptReady: Bool { kept?.has == true }
    static let offlineSays = "You’re offline, so this can’t be done now. Frontarr is tried again by itself."
    @ObservationIgnored private var lastMe: Data?
    @ObservationIgnored private var lastMenu: Data?
    @ObservationIgnored private var catching = false
    /// Shows what the Mac kept, as whoever was signed in here last.
    func enterCopy() {
        guard let kept, let d = kept.answer("me"), let m = try? JSONDecoder().decode(Me.self, from: d) else { return }
        me = m
        menu = kept.answer("smart").flatMap { try? JSONDecoder().decode(SmartMenu.self, from: $0) }
        device = DeviceAccounts(); shelf = []; adding = false
        keptAsOf = kept.asOf; keptWaiting = kept.waiting
        problem = nil; onCopy = true
        answered(false)
        changes += 1
        Live.shared.sync()
    }
    private func fromCopy<T: Decodable>(_ method: String, _ path: String, _ q: [String: String]) -> T? {
        guard method == "GET", let d = kept?.answer(path, q) else { return nil }
        return try? JSONDecoder().decode(T.self, from: d)
    }
    /// A change that can't reach the server now: kept on this Mac with an id and the time, made in the copy so the pages show it, and sent when the server answers.
    private func keptLater<T: Decodable, B: Encodable>(_ method: String, _ path: String, _ body: B?) -> T? {
        let said = Data(#"{"ok":true,"later":true}"#.utf8)
        guard method == "POST", let kept, let body, let v = try? JSONDecoder().decode(T.self, from: said),
              let d = try? JSONEncoder().encode(body), kept.keep(path, d) != nil else { return nil }
        keptWaiting = kept.waiting
        return v
    }
    /// Sends what was kept, oldest first. True when the server took anything.
    private func sendKept(_ kept: KeptStore) async -> Bool {
        var any = false, out = 0
        for _ in 0..<20 {
            guard !onCopy, let asked = kept.outgoing(device: "Mac"), let u = URL(string: address + "/api/later") else { break }
            var r = URLRequest(url: u)
            r.httpMethod = "POST"; r.httpBody = asked
            r.setValue("application/json", forHTTPHeaderField: "Content-Type")
            guard let (d, resp) = try? await session.data(for: r), (resp as? HTTPURLResponse)?.statusCode == 200 else { break }
            let t = await Task.detached(priority: .utility) { kept.sent(asked, d) }.value
            any = any || t.taken > 0; out += t.out
            if t.left > 0 || t.taken == 0 { break }
        }
        keptWaiting = kept.waiting
        if out > 0 { notice = out == 1 ? "One change made offline was left out: something newer was there already." : "\(out) changes made offline were left out: something newer was there already." }
        return any
    }
    /// Sends what was changed here with no server, then asks the server what changed since the copy was last up to date, and takes it in. Small when little changed.
    func catchUp() {
        guard let kept, !catching, !onCopy, me?.signedIn == true, me?.locked != true, !address.isEmpty else { return }
        catching = true
        Task {
            defer { catching = false }
            // What was changed here goes first, so what comes back already has it; then the pages and settings as the server has them.
            if await sendKept(kept) { await refreshPrefs(); changes += 1 }
            for _ in 0..<400 {
                guard !onCopy, var c = URLComponents(string: address + "/api/changes") else { return }
                c.queryItems = [.init(name: "since", value: kept.marker)]
                guard let u = c.url else { return }
                var r = URLRequest(url: u)
                r.setValue("1", forHTTPHeaderField: "X-Frontarr-Quiet") // the app asking by itself isn't someone being here
                guard let (d, resp) = try? await session.data(for: r), (resp as? HTTPURLResponse)?.statusCode == 200 else { return }
                let t = await Task.detached(priority: .utility) { kept.take(d) }.value
                guard t.ok, t.more else { return }
            }
        }
    }
    var device = DeviceAccounts()
    /// Another account is signing in, with someone signed in already.
    var adding = false
    /// "Who's watching?" was answered since the app opened.
    var opened = false
    func loadDevice() async { device = (try? await get("accounts")) ?? DeviceAccounts() }
    func signOut() async {
        if onCopy { notice = Self.offlineSays; return }
        sound.stop()
        await Downloads.shared.send()
        try? await tell("logout", [String: String]())
        await load()
    }
    var menu: SmartMenu?
    var notice: String?
    var changes = 0 // pages reload when this moves
    let sound = SoundPlayer()
    @ObservationIgnored private var saving: Task<Void, Never>?
    @ObservationIgnored private var unsaved = false
    /// Pages asking again because the server said something changed (Live) don't count as someone being here.
    @ObservationIgnored var quietUntil = Date.distantPast
    /// The list comes from the server, so new themes need no new app.
    var themes = [Model.plum]
    @ObservationIgnored private let session: URLSession = {
        let c = URLSessionConfiguration.default
        c.timeoutIntervalForRequest = 40
        c.waitsForConnectivity = false
        return URLSession(configuration: c)
    }()
    /// Indexers and subtitle sites can take over a minute to answer.
    @ObservationIgnored private let patient: URLSession = {
        let c = URLSessionConfiguration.default
        c.timeoutIntervalForRequest = 100
        c.waitsForConnectivity = false
        return URLSession(configuration: c)
    }()

    init() {
        address = UserDefaults.standard.string(forKey: "address") ?? (Self.keptHere ? Self.thisMac : "")
        home = UserDefaults.standard.string(forKey: "home") ?? ""
        away = UserDefaults.standard.string(forKey: "away") ?? ""
        if home.isEmpty && away.isEmpty { if address.hasPrefix("https://") { away = address } else { home = address } }
        sound.model = self
        Lock.shared.attach(self)
        Live.shared.attach(self)
        WayWatch.shared.attach(self)
        _ = WhatsNewState.shared // decided now, before a new install saves anything
        Downloads.shared.attach(self)
    }

    static let thisMac = "http://127.0.0.1:8788"
    /// The server inside this app was used before, so it goes on being used.
    /// A new Mac is asked where the server is: it normally runs in Docker.
    static var keptHere: Bool {
        guard let d = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first else { return false }
        return FileManager.default.fileExists(atPath: d.appendingPathComponent("Frontarr/frontarr.db").path)
    }
    /// The server inside this Mac app, not one that runs somewhere else.
    var onThisMac: Bool { address == Self.thisMac }
    func url(_ path: String) -> URL? { URL(string: address + path) }
    func image(_ path: String?, _ kind: String = "poster") -> URL? {
        guard let path, !path.isEmpty, !path.hasPrefix("/:/") else { return nil }
        var c = URLComponents(string: address + "/img")
        c?.queryItems = [.init(name: "k", value: kind), .init(name: "p", value: path)]
        return c?.url
    }
    /// The player asks for video by itself, so it needs the sign-in too.
    var cookies: [HTTPCookie] { url("/").flatMap { HTTPCookieStorage.shared.cookies(for: $0) } ?? [] }

    func get<T: Decodable>(_ path: String, _ q: [String: String] = [:]) async throws -> T { try await send("GET", path, q, nil as Int?) }
    func post<T: Decodable, B: Encodable>(_ path: String, _ body: B) async throws -> T { try await send("POST", path, [:], body) }
    func delete(_ path: String) async throws { let _: JSON = try await send("DELETE", path, [:], [String: String]()) }
    func delete<B: Encodable>(_ path: String, saying body: B) async throws { let _: JSON = try await send("DELETE", path, [:], body) }
    func ask<B: Encodable, T: Decodable>(_ path: String, _ body: B) async throws -> T { try await send("POST", path, [:], body) }
    func tell<B: Encodable>(_ path: String, _ body: B) async throws { let _: JSON = try await send("POST", path, [:], body) }

    private static func between(_ code: Int) -> Bool { (502...504).contains(code) || (520...524).contains(code) }
    private func send<T: Decodable, B: Encodable>(_ method: String, _ path: String, _ q: [String: String], _ body: B?, direct: Bool = false) async throws -> T {
        // On the Mac's own copy nothing is asked of the server: reading comes from the copy, and nothing is changed.
        if onCopy, !direct {
            if let v: T = fromCopy(method, path, q) { return v }
            if let v: T = keptLater(method, path, body) { return v }
            throw Failure(Self.offlineSays)
        }
        guard var c = URLComponents(string: address + "/api/" + path) else { throw Failure("That address isn’t valid.") }
        if !q.isEmpty { c.queryItems = q.map { .init(name: $0.key, value: $0.value) } }
        // A plus would be read as a space.
        c.percentEncodedQuery = c.percentEncodedQuery?.replacingOccurrences(of: "+", with: "%2B")
        guard let u = c.url else { throw Failure("That address isn’t valid.") }
        var r = URLRequest(url: u)
        r.httpMethod = method
        if method == "GET", Date.now < quietUntil { r.setValue("1", forHTTPHeaderField: "X-Frontarr-Quiet") }
        if let body { r.httpBody = try JSONEncoder().encode(body); r.setValue("application/json", forHTTPHeaderField: "Content-Type") }
        var data: Data, resp: URLResponse
        let session = path == "arr/releases" || path.hasPrefix("arr/subs") ? patient : session
        do {
            (data, resp) = try await session.data(for: r)
            // The way there failed, not Frontarr: a proxy such as Cloudflare answered. Reading again is harmless.
            if method == "GET", Self.between((resp as? HTTPURLResponse)?.statusCode ?? 0) {
                try await Task.sleep(for: .milliseconds(700))
                (data, resp) = try await session.data(for: r)
            }
        } catch let e as URLError where e.code != .cancelled {
            answered(false); lost()
            if let v: T = copyInstead(method, path, q, direct) ?? laterInstead(method, path, body, direct) { return v }
            throw Failure("Couldn’t reach Frontarr. Check that the computer it runs on is awake and on the same network.")
        }
        let code = (resp as? HTTPURLResponse)?.statusCode ?? 0
        if Self.between(code) { answered(false); lost(); if let v: T = copyInstead(method, path, q, direct) ?? laterInstead(method, path, body, direct) { return v }; throw Failure("Your server couldn’t be reached just now (\(code)). Try again in a moment.") }
        answered(true)
        if let p = body as? Progress, p.state == "playing" { Lock.shared.used(watching: true) }
        // Plex marks every answer; 32400 is its usual port.
        if path == "me", (resp as? HTTPURLResponse)?.value(forHTTPHeaderField: "X-Plex-Protocol") != nil || u.port == 32400 {
            throw Failure("That’s Plex’s address, not Frontarr’s (\(address)). Frontarr usually answers on port 8788, or use the server in this Mac app.")
        }
        guard code == 200 else {
            let answer = try? JSONDecoder().decode(Said.self, from: data)
            if path == "me", answer?.error == nil { throw Failure("That isn’t Frontarr. Something else answers at \(address). Enter the address Frontarr shows under Settings, not the one for Plex.") }
            if code == 423, answer?.locked == true { Lock.shared.refused() }
            if code == 423, answer?.confirm == true { try await Lock.shared.again(); return try await send(method, path, q, body) }
            let said = answer?.error
            throw Failure(said ?? "Frontarr couldn’t do that just now (error \(code)). Try again in a moment.", signedOut: code == 401, code: code)
        }
        if method == "GET", path == "me" { lastMe = data } else if method == "GET", path == "smart" { lastMenu = data }
        do { return try JSONDecoder().decode(T.self, from: data) } catch { throw Failure("This app doesn’t understand the server’s answer. Update both to the same version.") }
    }

    /// No server answered a page that was reading: the same from the Mac's own copy, which then shows until a server answers.
    private func copyInstead<T: Decodable>(_ method: String, _ path: String, _ q: [String: String], _ direct: Bool) -> T? {
        guard !direct, path != "me", me?.signedIn == true, me?.locked != true, !Lock.shared.shut, keptReady, let v: T = fromCopy(method, path, q) else { return nil }
        enterCopy()
        return v
    }
    /// No server answered a change: kept here, and sent when one does.
    private func laterInstead<T: Decodable, B: Encodable>(_ method: String, _ path: String, _ body: B?, _ direct: Bool) -> T? {
        guard !direct, me?.signedIn == true, me?.locked != true, !Lock.shared.shut, keptReady else { return nil }
        return keptLater(method, path, body)
    }

    // ---- two addresses for one server ----
    private func ticket(_ base: String) -> String? { URL(string: base + "/").flatMap { HTTPCookieStorage.shared.cookies(for: $0) }?.first { $0.name == "frontarr" }?.value }
    private func plain(_ u: String) async -> String? {
        guard let u = URL(string: u), let (d, r) = try? await quick.data(from: u), (r as? HTTPURLResponse)?.statusCode == 200 else { return nil }
        return String(decoding: d, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
    }
    /// True when the server there knows this sign-in. It is not sent to anyone before that.
    private func mine(_ base: String, _ ticket: String) async -> Bool {
        let hex = { (b: any Sequence<UInt8>) in b.map { String(format: "%02x", $0) }.joined() }
        let hash = hex(Array(SHA256.hash(data: Data(ticket.utf8))))
        let n = hex((0..<16).map { _ in UInt8.random(in: 0...255) })
        let proof = hex(Array(HMAC<SHA256>.authenticationCode(for: Data("frontarr-hello:\(n)".utf8), using: SymmetricKey(data: Data(hash.utf8)))))
        return await plain("\(base)/api/hello?id=\(hash.prefix(16))&n=\(n)") == proof
    }
    private func there(_ base: String, _ ticket: String?) async -> Bool {
        if let ticket { return await mine(base, ticket) }
        return await plain(base + "/healthz") == "ok"
    }
    /// The same sign-in, for the server's other address.
    private func carry(_ ticket: String?, to base: String) {
        guard let ticket, let u = URL(string: base), let host = u.host() else { return }
        var p: [HTTPCookiePropertyKey: Any] = [.domain: host, .path: "/", .name: "frontarr", .value: ticket,
                                               .expires: HTTPCookieStorage.shared.cookies?.first { $0.name == "frontarr" && $0.value == ticket }?.expiresDate ?? Date.now.addingTimeInterval(90 * 86400)]
        if u.scheme == "https" { p[.secure] = "TRUE" }
        if let c = HTTPCookie(properties: p) { HTTPCookieStorage.shared.setCookie(c) }
    }
    /// Home when it answers, otherwise away. True when that changed the address in use.
    /// The Home Wi-Fi names are only a hint: on one of them home gets more
    /// patience, on another Wi-Fi away is used without asking home first. After
    /// an address stopped answering the hint is set aside, so a cable or a VPN
    /// at home still works.
    func choose(afterLoss: Bool = false) async -> Bool {
        let h = home, a = away, now = address
        guard !now.isEmpty, !h.isEmpty, !a.isEmpty else { return false }
        let t = ticket(now), w = which
        var near = w == "home"
        if w == "auto" {
            let wifi = HomeWiFi.shared, on = wifi.current
            switch wifi.place {
            case .elsewhere where !afterLoss && on != provedOn: near = false
            case .home:
                near = await there(h, t)
                for _ in 0..<2 where !near { try? await Task.sleep(for: .seconds(1)); near = await there(h, t) }
            default:
                near = await there(h, t)
                if near, wifi.place == .elsewhere { provedOn = on } // home answers here after all
            }
        }
        let to = near ? h : a
        guard to != now, which == w, address == now, home == h, away == a else { return false }
        carry(t, to: to); address = to
        return true
    }
    /// A Wi-Fi that isn't named as home, where the home address answered anyway.
    @ObservationIgnored private var provedOn: String?
    /// Where downloads come from: the home address whenever it answers, which is
    /// many times quicker than going out and back in through the away one.
    func nearest() async -> (base: String, home: Bool) {
        let now = address, h = home
        if h.isEmpty || now == h { return (now, !h.isEmpty) }
        let wifi = HomeWiFi.shared
        if wifi.place == .elsewhere, wifi.current != provedOn { return (now, false) }
        if which != "away", await there(h, ticket(now)) { carry(ticket(now), to: h); return (h, true) }
        return (now, false)
    }
    /// Playing broke off: the address that answers is used. False when neither does.
    func reach() async -> Bool {
        if await choose(afterLoss: true) { changes += 1 }
        return await there(address, ticket(address))
    }
    /// An address stopped answering: try the other one, and let the pages load again.
    private func lost() {
        guard Date.now.timeIntervalSince(lostAt) > 8 else { return }
        lostAt = .now
        Task { if await choose(afterLoss: true) { changes += 1 } }
    }
    /// What answers at an address, in plain words, before it is saved.
    func tryOut(_ base: String) async -> (ok: Bool, why: String) {
        guard let u = URL(string: base + "/healthz"), u.host() != nil else { return (false, "That address isn’t valid.") }
        guard let (d, r) = try? await quick.data(from: u), let http = r as? HTTPURLResponse else { return (false, u.port == 32400 ? "No answer from there. Port 32400 is Plex’s; Frontarr usually answers on 8788." : "No answer from there.") }
        if http.value(forHTTPHeaderField: "X-Plex-Protocol") != nil || u.port == 32400 { return (false, "That’s Plex’s address, not Frontarr’s. Frontarr usually answers on port 8788.") }
        guard http.statusCode == 200, String(decoding: d, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines) == "ok" else { return (false, "Something answers there, but it isn’t Frontarr.") }
        if let t = ticket(address), me?.signedIn == true, base != address, !(await mine(base, t)) { return (false, "That’s another Frontarr server, so you’d sign in again there.") }
        return (true, "Works")
    }
    /// New addresses for the server in use. One that doesn't answer right now is
    /// kept as well; the one in use stays while it is still one of the two.
    func keepAddresses(_ h: String, _ a: String) async -> String? {
        guard [h, a].contains(address) else { return await connect(h, a) }
        home = h; away = a
        if await choose() { await load(); changes += 1 }
        return nil
    }
    /// Starts using these addresses. Returns what went wrong, if anything did; then nothing has changed.
    func connect(_ h: String, _ a: String) async -> String? {
        let was = (home, away, address)
        // Still the same server? Then the sign-in stays.
        var t: String?
        for b in [was.0, was.1] where t == nil && !b.isEmpty { t = ticket(b) }
        if let k = t {
            var known = false
            for b in [h, a] where !known && !b.isEmpty { known = await mine(b, k) }
            if !known { t = nil }
        }
        home = h; away = a
        let to = h.isEmpty ? a : a.isEmpty ? h : await there(h, t) ? h : a
        carry(t, to: to); address = to; me = nil
        await LocalServer.shared.start(for: self) // only starts something for this Mac's own address
        guard let p = problem else { which = "auto"; return nil }
        home = was.0; away = was.1; address = was.2; problem = nil
        return p
    }

    func load() async {
        problem = nil
        _ = await choose()
        do {
            // On the Mac's own copy: nothing else is asked until the server says who is signed in.
            if onCopy { let _: Me = try await send("GET", "me", [:], nil as Int?, direct: true); onCopy = false }
            await loadThemes()
            await Lock.shared.appOpened()
            var m: Me = try await send("GET", "me", [:], nil as Int?, direct: true)
            await loadDevice()
            await Lock.shared.read(m)
            // It opened by itself, with what was given while the server was away: now it says everything.
            if m.locked == true, !Lock.shared.shut { m = try await send("GET", "me", [:], nil as Int?, direct: true) }
            me = m
            Downloads.shared.signedIn(m) // whose downloads show, before anything of theirs is sent
            // Signed out here: what the Mac kept for reading is forgotten too.
            if !m.signedIn, m.locked != true { let k = kept; Task.detached { k?.wipe() } }
            if m.signedIn { Servers.shared.note(home, away, m.server) }
            if me?.signedIn == true, me?.locked != true {
                menu = try? await get("smart")
                if me?.backtrackarr == true { shelf = (try? await get("abs") as BookShelf)?.libraries ?? [] } else { shelf = [] }
                // Where downloads were left while offline reaches Plex now.
                Task { await Downloads.shared.send() }
                Notifier.shared.start(self)
                Together.shared.start(self)
                // The Mac's own copy: whose it is, then whatever changed since it was last up to date.
                if let d = lastMe, let k = kept {
                    let who = (m.name ?? "") + "\n" + (m.server ?? ""), menu = lastMenu
                    await Task.detached(priority: .utility) { k.signedIn(who: who, me: d, menu: menu) }.value
                    catchUp()
                }
            }
        } catch {
            // No server answers: what the Mac kept shows instead, unless the lock is shut (it opens first).
            if onCopy { answered(false) }
            else if noServer, keptReady, !Lock.shared.shut { enterCopy() }
            else { problem = error.localizedDescription }
        }
        Live.shared.sync()
    }

    var prefs: JSON { me?.prefs ?? .object([:]) }
    /// Puts a list on Home or takes it off.
    func showOnHome(_ id: Int, _ name: String, _ on: Bool) async -> Bool {
        struct Ask: Encodable { var on: Bool }
        struct Answer: Decodable { var prefs: JSON }
        return await attempt {
            let r: Answer = try await self.send("POST", "list/\(id)/home", [:], Ask(on: on))
            self.me?.prefs = r.prefs; self.notice = "“\(name)” is \(on ? "on" : "off") Home."; self.changes += 1
        }
    }
    func keep(_ k: String, _ v: JSON?) {
        var p = prefs
        p[k] = v
        me?.prefs = p
        saving?.cancel()
        unsaved = true
        saving = Task { try? await Task.sleep(for: .milliseconds(400)); if !Task.isCancelled { await attempt { try await self.tell("prefs", p) }; if !Task.isCancelled { unsaved = false } } }
    }
    /// Runs something and says what went wrong, if anything did.
    @discardableResult func attempt(_ f: () async throws -> Void) async -> Bool {
        do { try await f(); return true } catch is CancellationError { return false } catch {
            // a request dropped because the page moved on (typing in Search) is not a failure
            if Task.isCancelled || (error as? URLError)?.code == .cancelled { return false }
            notice = error.localizedDescription; return false
        }
    }

    // ---- the sidebar, in the order chosen in any Frontarr app ----
    struct Place: Identifiable, Hashable { var id, title, icon: String; var library: Library?; var kind = ""; var list: Int? }
    var allPlaces: [Place] {
        let icons = ["movie": "film", "show": "tv", "artist": "music.note", "audiobook": "headphones", "photo": "photo.on.rectangle"], order = ["movie", "show", "artist", "audiobook", "photo"]
        let libs = (me?.sections ?? []).enumerated().sorted { (order.firstIndex(of: $0.element.kind) ?? 9, $0.offset) < (order.firstIndex(of: $1.element.kind) ?? 9, $1.offset) }.map { Place(id: "lib" + $0.element.id, title: $0.element.title, icon: icons[$0.element.kind] ?? "square.stack", library: $0.element) }
        let shelfNamed = shelfTitles(plex: libs.map(\.title), names: shelf.map(\.name))
        var out = [Place(id: "home", title: "Home", icon: "house"), Place(id: "search", title: "Search", icon: "magnifyingglass")] + libs + shelf.enumerated().map { n, l in Place(id: "abs" + l.id, title: shelfNamed[n], icon: l.kind == "podcast" ? "mic" : "books.vertical") }
        if me?.live == true { out += [Place(id: "live", title: "Live TV", icon: "antenna.radiowaves.left.and.right")] }
        if me?.live == true && me?.dvr != false { out.append(Place(id: "dvr", title: "DVR", icon: "record.circle")) } // an older server doesn't say
        if me?.backtrackarr == true { out.append(Place(id: "foryou", title: "For you", icon: "sparkles")) }
        out += [Place(id: "watchlist", title: "Watchlist", icon: "bookmark"), Place(id: "smart", title: "Smart lists", icon: "line.3.horizontal.decrease.circle"), Place(id: "fixed", title: "Playlists", icon: "list.bullet"), Place(id: "collection", title: "Collections", icon: "square.stack")]
        if me?.owner == true && me?.backtrackarr == true { out += [Place(id: "bt/history", title: "History", icon: "clock.arrow.circlepath"), Place(id: "bt/calendar", title: "Calendar", icon: "calendar"), Place(id: "bt/year", title: "Year in BackTrackarr", icon: "chart.bar")] }
        if me?.owner == true { out += [Place(id: "arr", title: "Connections", icon: "link"), Place(id: "apps", title: "Queue and calendar", icon: "tray.and.arrow.down"), Place(id: "checkup", title: "Checkup", icon: "checkmark.seal")] }
        if me?.backtrackarr == true && me?.reports != false { out.append(Place(id: "reports", title: "Reports", icon: "chart.bar.doc.horizontal")) }
        if !onCopy { out += [Place(id: "together", title: "Watch together", icon: "person.2"), Place(id: "remote", title: "Remote", icon: "av.remote")] }
        if me?.owner == true { out += [Place(id: "activity", title: "Activity", icon: "waveform.path.ecg"), Place(id: "libraries", title: "Libraries", icon: "books.vertical"), Place(id: "hooks", title: "Webhooks", icon: "arrow.left.arrow.right")] }
        if !onCopy { out.append(Place(id: "year", title: "Your year", icon: "chart.bar.xaxis")) }
        out.append(Place(id: "downloads", title: "Downloads", icon: "arrow.down.circle"))
        out.append(Place(id: "settings", title: "Settings", icon: "gearshape"))
        let side = self.side
        let lists = ["smart": "line.3.horizontal.decrease.circle", "list": "list.bullet", "stack": "square.stack"]
        for p in side.pins ?? [] { if let n = Int(p.id.split(separator: ":").last ?? "") { out.append(Place(id: p.id, title: p.title, icon: lists[p.icon ?? ""] ?? "list.bullet", list: n)) } }
        // In the menu's order: its groups one after the other (MenuGroups), each in the order this person chose.
        let by = Dictionary(out.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
        return sideMenu(of: out).all.compactMap { by[$0.id] }.map { var p = $0; if let n = side.names?[p.id], !n.isEmpty { p.title = n }; return p }
    }
    var side: SideOrder { get { prefs["side"]?.read(SideOrder.self) ?? SideOrder() } set { keep("side", .of(newValue)) } }
    var places: [Place] { let all = allPlaces, off = Set(sideMenu(of: all).hidden); return all.filter { !off.contains($0.id) } }
    /// The menu as it is laid out for this person: top, groups, bottom and what is hidden (MenuGroups).
    func menuEntries(_ all: [Place]) -> [MenuGroups.Entry] { all.map { MenuGroups.Entry(id: $0.id, pin: $0.list != nil, kind: $0.kind, media: $0.library?.kind ?? "") } }
    func sideMenu(of all: [Place]) -> MenuGroups.Layout { MenuGroups.layout(menuEntries(all), order: side.order ?? [], hidden: side.hidden ?? [], owner: me?.owner == true, shut: menuShut, into: side.into ?? [:], groups: side.groups ?? []) }
    var sideMenu: MenuGroups.Layout { sideMenu(of: allPlaces) }
    /// Which groups are folded is kept on this Mac, for each person apart.
    // Which groups are folded is one of the person's settings, so it is the same in every app. With no server
    // it is kept and sent later, like any setting; the server keeps the newest.
    var menuShut: [String] { MenuGroups.shutOf(prefs["menuShut"]?.read(MenuGroups.Folds.self)?.shut) }
    func fold(_ group: String) { keep("menuShut", .of(MenuGroups.Folds(at: (Date.now.timeIntervalSince1970 * 1000).rounded(), shut: MenuGroups.folded(menuShut, group)))) }
    /// Once after the update: the folds this Mac kept for itself go to the server (at 1: only if it has none yet), then the note is dropped.
    func carryFolds() {
        let key = "menuShut:" + (me?.name ?? "")
        guard let kept = UserDefaults.standard.stringArray(forKey: key) else { return }
        if let l = MenuGroups.carry(kept, serverHas: prefs["menuShut"] != nil) { keep("menuShut", .of(MenuGroups.Folds(at: 1, shut: l))) }
        UserDefaults.standard.removeObject(forKey: key)
    }
    /// Home's rows: the order this person gave them and the ones they hid (HomeOrder.swift).
    var homeOrder: [String] { prefs["home"]?["order"]?.read([String].self) ?? [] }
    var homeHidden: [String] { prefs["home"]?["hidden"]?.read([String].self) ?? [] }
    /// Saves a new order, or what is hidden, at once on this Mac and then on the server. Each row's own choices stay.
    func keepHome(order: [String]? = nil, hidden: [String]? = nil) {
        var h = prefs["home"] ?? .object([:])
        for (k, v) in HomeOrder.saved(order: order, hidden: hidden) { h[k] = .of(v) }
        keep("home", h)
    }
    func rowOpt(_ title: String) -> RowOpt { prefs["home"]?["rows"]?[title]?.read(RowOpt.self) ?? RowOpt() }

    struct Theme: Codable, Identifiable {
        struct Hex: Codable { // "#17121f"
            let value: UInt
            init(_ v: UInt) { value = v }
            init(from d: Decoder) throws { value = UInt(try d.singleValueContainer().decode(String.self).dropFirst(), radix: 16) ?? 0 }
            func encode(to e: Encoder) throws { var c = e.singleValueContainer(); try c.encode(String(format: "#%06x", value)) }
        }
        let id, name, group: String
        let bg, panel, line, text, dim, accent: Hex
        var side: Hex?, font: String? // an own theme may have these
    }
    static let plum = Theme(id: "plum", name: "Plum", group: "Dark", bg: .init(0x17121f), panel: .init(0x231c2e), line: .init(0x3a3048), text: .init(0xf4eef8), dim: .init(0xb0a4be), accent: .init(0xa9c7ff))
    private func loadThemes() async {
        guard let u = url("/themes.json"), let (d, _) = try? await URLSession.shared.data(from: u), let l = try? JSONDecoder().decode([Theme].self, from: d), !l.isEmpty else { return }
        themes = l
    }
    /// The whole app takes its colours from this, so a change shows at once.
    var theme: Theme { draft ?? (usingLight ? find(prefs["themeLight"]?.text) ?? find("paper") : find(prefs["theme"]?.text)) ?? Self.plum }
    /// The own theme being changed, shown before it's saved.
    var draft: Theme?
    var deviceLight = OwnThemes.deviceIsLight
    /// Settings belong to the account; another device may have changed them.
    func refreshPrefs() async {
        if await choose() { if me?.signedIn != true { await load() }; changes += 1 }
        guard me?.signedIn == true, !unsaved, let m: Me = try? await get("me"), m.signedIn else { return }
        if m.locked == true { return Lock.shared.refused() }
        guard !unsaved else { return }
        if m.prefs != me?.prefs { me?.prefs = m.prefs }
        carryFolds() // the server has just answered with this person's settings
    }
    var accent: Color {
        if draft == nil, !usingLight, let a = prefs["accent"]?.text, a.count == 7, let v = UInt(a.dropFirst(), radix: 16) { return Color(hex: v) }
        return Color(hex: theme.accent.value)
    }
    var posterSize: CGFloat { if case .number(let n)? = prefs["posters"], n >= 90 { min(n, 300) } else { 150 } }
}

extension Color { init(hex: UInt) { self.init(red: Double(hex >> 16 & 255) / 255, green: Double(hex >> 8 & 255) / 255, blue: Double(hex & 255) / 255) } }

func clock(_ s: Double) -> String {
    let t = Int(max(0, s.isFinite ? s : 0))
    return t >= 3600 ? String(format: "%d:%02d:%02d", t / 3600, t / 60 % 60, t % 60) : String(format: "%d:%02d", t / 60, t % 60)
}
func length(_ ms: Double?) -> String? { guard let ms, ms > 0 else { return nil }; let m = Int((ms / 60000).rounded()); return m >= 60 ? "\(m / 60) h \(m % 60) min" : "\(m) min" }
func count(_ n: Int, _ one: String) -> String { "\(n.formatted()) \(one)\(n == 1 ? "" : "s")" }
func newSession() -> String { UUID().uuidString.lowercased() }
