import AppIntents
import AVFoundation
import SwiftUI

// Siri, Shortcuts and Spotlight. Each thing Frontarr can be asked to do is an
// "intent" below; Shortcuts lists them by itself. They act as the person
// signed in here, and only when Frontarr isn't locked and nobody has still to
// choose who is watching: a shortcut is no way around either.

/// What was asked for from outside the window, until the window does it.
@MainActor @Observable final class Door {
    static let shared = Door()
    enum What { case play(PlayRequest), title(Card), page(String), search(String) }
    private(set) var what: What?
    /// Words for the search page, taken by it once.
    var words: String?
    @ObservationIgnored private var at = Date.distantPast
    @ObservationIgnored weak var video: AVPlayer?

    private(set) var count = 0
    func ask(_ w: What) { at = .now; count += 1; what = w }
    /// Something asked for long ago (the app stayed locked) is dropped, not done as a surprise.
    func take() -> What? { defer { what = nil }; return Date.now.timeIntervalSince(at) < 120 ? what : nil }

    /// The signed-in, unlocked app, or a plain reason why not.
    func ready() async throws -> Model {
        let m = Model.shared
        // Started in the background by a shortcut, there may be no window to load things.
        if m.me == nil && m.problem == nil { Task { await LocalServer.shared.start(for: m) } }
        for _ in 0..<80 {
            if Lock.shared.shut || m.me?.locked == true { throw Closed.locked }
            if m.device.pick && !m.opened && m.me != nil { throw Closed.who }
            if let me = m.me { if me.signedIn { return m }; throw Closed.signedOut }
            if m.problem != nil { throw Closed.away }
            try await Task.sleep(for: .milliseconds(250))
        }
        throw Closed.away
    }
    enum Closed: Error, CustomLocalizedStringResourceConvertible {
        case locked, who, signedOut, away, nothing
        var localizedStringResource: LocalizedStringResource {
            switch self {
            case .locked: "Frontarr is locked. Unlock it first."
            case .who: "Open Frontarr and choose who is watching first."
            case .signedOut: "Sign in to Frontarr first."
            case .away: "Frontarr’s server isn’t answering."
            case .nothing: "There’s nothing to play."
            }
        }
    }
    /// Plays any kind of title: a film or episode, what comes next in a series, an album or song.
    func play(_ key: String, over: Bool = false) async throws {
        let m = try await ready()
        let d: Detail = try await m.get("title/" + key)
        let c = d.card
        switch c.type {
        case "movie", "episode": ask(.play(.init(key: c.key, at: over ? 0 : (c.offset ?? 0) / 1000)))
        case "track": m.sound.play([c])
        case "artist", "album":
            guard let t = d.tracks, !t.isEmpty else { throw Closed.nothing }
            m.sound.play(t)
        default:
            guard let n = d.next ?? d.episodes?.first(where: { $0.watched != true }) ?? d.episodes?.first else { ask(.title(c)); return }
            ask(.play(.init(key: n.key, at: over ? 0 : (n.offset ?? 0) / 1000)))
        }
    }
}
extension Model { static let shared = Model() }

// ---- a title, as Shortcuts sees it ----

struct TitleEntity: AppEntity {
    static let typeDisplayRepresentation: TypeDisplayRepresentation = "Title"
    static let defaultQuery = TitleQuery()
    let id: String
    @Property(title: "Name") var name: String
    @Property(title: "Year") var year: Int?
    @Property(title: "Kind") var kind: String
    @Property(title: "Watched") var watched: Bool
    let detail: String
    init(_ c: Card) { id = c.key; detail = c.detail; name = c.heading; year = c.year; kind = c.type; watched = c.watched == true }
    var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(name)", subtitle: "\(detail)") }
}
struct TitleQuery: EntityStringQuery {
    @MainActor func entities(for ids: [String]) async throws -> [TitleEntity] {
        let m = try await Door.shared.ready()
        var out: [TitleEntity] = []
        for id in ids where id.allSatisfy({ $0.isLetter || $0.isNumber || "-_".contains($0) }) { if let d: Detail = try? await m.get("title/" + id) { out.append(TitleEntity(d.card)) } }
        return out
    }
    @MainActor func entities(matching s: String) async throws -> [TitleEntity] {
        let c: Cards = try await Door.shared.ready().get("search", ["q": s])
        return c.cards.prefix(25).map(TitleEntity.init)
    }
    /// Offered before anything is typed: what you were watching, and what is on Home.
    @MainActor func suggestedEntities() async throws -> [TitleEntity] {
        let h: Home = try await Door.shared.ready().get("home")
        var seen = Set<String>()
        return h.rows.flatMap { $0.cards.prefix(12) }.filter { seen.insert($0.key).inserted }.prefix(60).map(TitleEntity.init)
    }
}

enum PageChoice: String, AppEnum {
    case home, live, dvr, watchlist, smart, fixed, collection, downloads, settings
    static let typeDisplayRepresentation: TypeDisplayRepresentation = "Page"
    static let caseDisplayRepresentations: [PageChoice: DisplayRepresentation] = [.home: "Home", .live: "Live TV", .dvr: "Recordings", .watchlist: "Watchlist", .smart: "Smart playlists", .fixed: "Playlists", .collection: "Collections", .downloads: "Downloads", .settings: "Settings"]
}

// ---- what can be asked for ----

struct PlayTitleIntent: AppIntent {
    static let title: LocalizedStringResource = "Play a title"
    static let description = IntentDescription("Plays a film, a series from where you are in it, an album or a song.")
    static let openAppWhenRun = true
    @Parameter(title: "Title") var what: TitleEntity
    @Parameter(title: "Start over", default: false) var over: Bool
    static var parameterSummary: some ParameterSummary { Summary("Play \(\.$what)") { \.$over } }
    @MainActor func perform() async throws -> some IntentResult { try await Door.shared.play(what.id, over: over); return .result() }
}

struct CarryOnIntent: AppIntent {
    static let title: LocalizedStringResource = "Continue watching"
    static let description = IntentDescription("Carries on with the first title in your Continue watching row.")
    static let openAppWhenRun = true
    @MainActor func perform() async throws -> some IntentResult {
        let h: Home = try await Door.shared.ready().get("home")
        guard let c = h.rows.first(where: { $0.title == "Continue watching" })?.cards.first else { throw Door.Closed.nothing }
        try await Door.shared.play(c.key)
        return .result()
    }
}

struct OpenTitleIntent: AppIntent {
    static let title: LocalizedStringResource = "Open a title"
    static let description = IntentDescription("Shows a title’s page.")
    static let openAppWhenRun = true
    @Parameter(title: "Title") var what: TitleEntity
    static var parameterSummary: some ParameterSummary { Summary("Open \(\.$what)") }
    @MainActor func perform() async throws -> some IntentResult {
        let d: Detail = try await Door.shared.ready().get("title/" + what.id)
        Door.shared.ask(.title(d.card)); return .result()
    }
}

struct SearchIntent: AppIntent {
    static let title: LocalizedStringResource = "Search Frontarr"
    static let description = IntentDescription("Opens the search page with your words filled in.")
    static let openAppWhenRun = true
    @Parameter(title: "Words") var words: String
    static var parameterSummary: some ParameterSummary { Summary("Search for \(\.$words)") }
    @MainActor func perform() async throws -> some IntentResult { _ = try await Door.shared.ready(); Door.shared.ask(.search(words)); return .result() }
}

struct OpenPageIntent: AppIntent {
    static let title: LocalizedStringResource = "Open a page"
    static let description = IntentDescription("Opens Home, Live TV, Recordings and others.")
    static let openAppWhenRun = true
    @Parameter(title: "Page") var page: PageChoice
    static var parameterSummary: some ParameterSummary { Summary("Open \(\.$page)") }
    @MainActor func perform() async throws -> some IntentResult { _ = try await Door.shared.ready(); Door.shared.ask(.page(page.rawValue)); return .result() }
}

/// Plain words read by the server, with no AI and no cost: "90s comedies under 2 hours".
struct FindTitlesIntent: AppIntent {
    static let title: LocalizedStringResource = "Find with plain words"
    static let description = IntentDescription("Finds titles from words like “unwatched 90s comedies under 2 hours”, and hands them to the next step. No AI is used.")
    @Parameter(title: "Words") var words: String
    static var parameterSummary: some ParameterSummary { Summary("Find \(\.$words)") }
    private struct Answer: Decodable { var results: [Card] }
    @MainActor func perform() async throws -> some IntentResult & ReturnsValue<[TitleEntity]> {
        let a: Answer = try await Door.shared.ready().get("ask", ["q": words])
        return .result(value: a.results.map(TitleEntity.init))
    }
}

struct PauseIntent: AppIntent {
    static let title: LocalizedStringResource = "Pause or play"
    static let description = IntentDescription("Pauses what Frontarr is playing, or carries on with it.")
    @MainActor func perform() async throws -> some IntentResult {
        if let v = Door.shared.video { if v.timeControlStatus == .paused { if Lock.shared.shut { throw Door.Closed.locked }; v.play() } else { v.pause() } }
        else if Model.shared.sound.info != nil { if !Model.shared.sound.playing && Lock.shared.shut { throw Door.Closed.locked }; Model.shared.sound.toggle() }
        else { throw Door.Closed.nothing }
        return .result()
    }
}

struct FrontarrShortcuts: AppShortcutsProvider {
    static var appShortcuts: [AppShortcut] {
        AppShortcut(intent: CarryOnIntent(), phrases: ["Continue watching in \(.applicationName)", "Carry on in \(.applicationName)"], shortTitle: "Continue watching", systemImageName: "play.circle")
        AppShortcut(intent: PlayTitleIntent(), phrases: ["Play \(\.$what) in \(.applicationName)", "Play something in \(.applicationName)"], shortTitle: "Play a title", systemImageName: "play.fill")
        AppShortcut(intent: SearchIntent(), phrases: ["Search \(.applicationName)"], shortTitle: "Search", systemImageName: "magnifyingglass")
        AppShortcut(intent: FindTitlesIntent(), phrases: ["Find something in \(.applicationName)"], shortTitle: "Find with plain words", systemImageName: "text.magnifyingglass")
        AppShortcut(intent: OpenPageIntent(), phrases: ["Open \(\.$page) in \(.applicationName)"], shortTitle: "Open a page", systemImageName: "rectangle.stack")
        AppShortcut(intent: PauseIntent(), phrases: ["Pause \(.applicationName)"], shortTitle: "Pause or play", systemImageName: "playpause")
    }
}
