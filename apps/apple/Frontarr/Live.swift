import SwiftUI

// The server says when something changed on Plex, or on another of this
// person's devices, over one line it keeps open (GET /api/events, see live.go
// on the server). Only "this changed" and ids come over it; what is shown is
// asked for the usual way, with the usual sign-in. The line is held only while
// Frontarr is the app in front and someone is signed in, and is made again by
// itself with longer and longer waits. Whatever the pages already do by
// themselves (opening, coming back, Reload) stays as it was.

/// One line of the server's events.
struct LiveNotice: Decodable, Equatable {
    var what: String
    var keys: [String]?
    var section: String?
    /// Reads one line of the stream; nil for anything that isn't a notice.
    static func read(_ line: String) -> LiveNotice? {
        guard line.hasPrefix("data:") else { return nil }
        return try? JSONDecoder().decode(LiveNotice.self, from: Data(line.dropFirst(5).utf8))
    }
}

/// What is to be asked for again, gathered from the notices of a moment.
struct LiveDue: Equatable {
    var home = false, everything = false, everyTitle = false
    var titles: Set<String> = [], libraries: Set<String> = []
    var isEmpty: Bool { self == LiveDue() }
    /// first: the line's opening hello when the app has only just loaded its pages.
    mutating func add(_ n: LiveNotice, first: Bool = false) {
        switch n.what {
        case "hello": if !first { everything = true } // a gap: something may have been missed
        case "all": everything = true
        case "state":
            home = true
            if let k = n.keys, !k.isEmpty { titles.formUnion(k) } else { everyTitle = true }
        case "title": if let k = n.keys, !k.isEmpty { titles.formUnion(k) } else { everyTitle = true }
        case "library":
            home = true // "Recently added" and the like
            if let s = n.section, !s.isEmpty { libraries.insert(s) } else { everything = true }
        default: break // a newer server's word: nothing to do with it here
        }
    }
}

/// The wait before the next try: 1, 2, 4 … seconds, a minute at most.
func liveWait(_ failures: Int) -> Double { min(60, pow(2, Double(max(0, min(failures, 10)) - 1)).rounded(.up)) }

@MainActor @Observable final class Live {
    static let shared = Live()
    // Pages put these in what they load by, so each asks again only when it is concerned.
    private(set) var home = 0
    private var titles: [String: Int] = [:]
    private var everyTitle = 0
    private var libraries: [String: Int] = [:]
    private var everyLibrary = 0
    func title(_ key: String) -> Int { (titles[key] ?? 0) + everyTitle }
    func library(_ id: String) -> Int { (libraries[id] ?? 0) + everyLibrary }
    /// For Checkup and for testing: whether the line is open now.
    private(set) var listening = false

    /// Frontarr is the app in front.
    @ObservationIgnored var front = false { didSet { if front != oldValue { sync() } } }
    @ObservationIgnored private weak var model: Model?
    @ObservationIgnored private var line: Task<Void, Never>?
    @ObservationIgnored private var drawing: Task<Void, Never>?
    @ObservationIgnored private var due = LiveDue()
    @ObservationIgnored private var greeted = false
    @ObservationIgnored private var turn = 0
    @ObservationIgnored private var lastDraw = Date.distantPast
    /// The server writes a line every 25 seconds; a minute of silence is a dead connection.
    @ObservationIgnored private let session: URLSession = {
        let c = URLSessionConfiguration.default
        c.timeoutIntervalForRequest = 60
        c.waitsForConnectivity = false
        return URLSession(configuration: c)
    }()

    func attach(_ m: Model) {
        model = m
        front = NSApp?.isActive == true
        let n = NotificationCenter.default
        n.addObserver(forName: NSApplication.didBecomeActiveNotification, object: nil, queue: .main) { _ in MainActor.assumeIsolated { Live.shared.front = true } }
        n.addObserver(forName: NSApplication.didResignActiveNotification, object: nil, queue: .main) { _ in MainActor.assumeIsolated { Live.shared.front = false } }
    }

    private var wanted: Bool {
        guard let m = model, front, !Lock.shared.shut else { return false }
        return m.problem == nil && !m.onCopy && m.me?.signedIn == true && m.me?.locked != true
    }

    /// Opens the line or closes it, after anything that decides which: the app
    /// came to the front or left it, someone signed in or out, the lock shut.
    func sync() {
        if wanted {
            if line == nil { turn += 1; let mine = turn; line = Task { await run(); if mine == turn { line = nil; listening = false } } }
        } else {
            turn += 1; line?.cancel(); line = nil; listening = false
            drawing?.cancel(); drawing = nil
            // What was missed while away is asked for when the line opens again.
        }
    }

    private func run() async {
        var failures = 0
        while !Task.isCancelled, wanted {
            let ok = await once()
            if Task.isCancelled || !wanted { return }
            listening = false
            failures = ok ? 1 : failures + 1
            try? await Task.sleep(for: .seconds(liveWait(failures)))
        }
    }

    /// Listens until the line ends. True when it had opened.
    private func once() async -> Bool {
        guard let m = model, let u = m.url("/api/events") else { return false }
        var r = URLRequest(url: u) // the sign-in goes along as the cookie it is everywhere else, never in the address
        r.setValue("text/event-stream", forHTTPHeaderField: "Accept")
        guard let (bytes, resp) = try? await session.bytes(for: r), let http = resp as? HTTPURLResponse else { return false }
        guard http.statusCode == 200 else {
            if http.statusCode == 401, !Task.isCancelled { await m.load() } // signed out elsewhere: the app says so
            return false
        }
        listening = true
        do {
            for try await l in bytes.lines { if let n = LiveNotice.read(l) { heard(n) } }
        } catch {}
        return true
    }

    private func heard(_ n: LiveNotice) {
        if n.what == "prefs" { Task { await model?.refreshPrefs() }; return } // a setting changed in another of this person's apps: the menu's folds, say
        due.add(n, first: n.what == "hello" && !greeted)
        if n.what == "hello" { greeted = true }
        guard !due.isEmpty, drawing == nil else { return }
        // Several notices come together (an episode, its season, its show): one asking for all of them,
        // and not over and over while something plays elsewhere.
        drawing = Task {
            try? await Task.sleep(for: .seconds(max(1, 4 - Date.now.timeIntervalSince(lastDraw))))
            drawing = nil
            if !Task.isCancelled { draw() }
        }
    }

    private func draw() {
        let d = due
        due = LiveDue()
        guard wanted, !d.isEmpty else { return }
        lastDraw = .now
        model?.catchUp() // the Mac's own copy takes in what changed, too
        model?.quietUntil = .now.addingTimeInterval(3) // the app asking by itself isn't someone being here
        if titles.count + libraries.count > 400 { titles = [:]; libraries = [:] }
        if d.everything { home += 1; everyTitle += 1; everyLibrary += 1; return }
        if d.home { home += 1 }
        if d.everyTitle { everyTitle += 1 }
        for k in d.titles { titles[k, default: 0] += 1 }
        for s in d.libraries { libraries[s, default: 0] += 1 }
    }
}
