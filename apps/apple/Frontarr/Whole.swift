import SwiftUI

// Whole lists. No list ends in "Show more": its full length is there at once, so the
// scroll bar and the letter jumps are right. Titles load just ahead of the scrolling,
// three parts at a time; a part scrolled past is given up, one that fails is asked for
// again, and parts far away are forgotten. Only the tiles near the screen exist.
// The server side is whole.go, the website's is web/whole.js.

/// What a page answers with whole=1. An older server, or this Mac's own copy, leaves "view"
/// out; then later parts are asked of the same page with an offset.
struct WholePart<Item: Decodable>: Decodable { var view: String?; var total: Int?; var cards: [Item]; var marks: [ListMark]?; var years: [String]? }

/// Only the keys and kinds of many titles.
private struct KeysPart: Decodable { var cards: [Chosen] }

@MainActor @Observable final class Whole<Item> {
    typealias Part = (total: Int, items: [Item])
    /// The first titles, and where the rest comes from (nil: these are all).
    struct Start { var total: Int; var items: [Item]; var more: ((Int) async throws -> Part)?; var view: String? }

    private(set) var total = 0
    private(set) var ready = false
    private(set) var problem: String?
    /// The title at the start of the first line in view.
    private(set) var first = 0
    /// The last title of that line, which is what a letter strip points at.
    private(set) var line = 0
    private(set) var jumps = 0
    private var parts: [Int: [Item]] = [:]

    /// Asks the page again, from the beginning.
    @ObservationIgnored var start: (() async throws -> Start)?
    @ObservationIgnored let size: Int
    @ObservationIgnored private var more: ((Int) async throws -> Part)?
    @ObservationIgnored private var tasks: [Int: Task<Void, Never>] = [:]
    @ObservationIgnored private var running = 0
    @ObservationIgnored private(set) var version = 0   // the list shown now
    @ObservationIgnored private var view: String?  // the server's name for it, when it keeps one
    @ObservationIgnored private var asked = 0     // the last time the page was asked
    @ObservationIgnored private var near = 0..<0
    @ObservationIgnored private var again: Task<Void, Never>?
    @ObservationIgnored fileprivate var target: Int?
    /// Also needed, wherever the page is scrolled to: the photo open in the viewer.
    @ObservationIgnored var also: Int? { didSet { if also != oldValue { want(near) } } }

    static var most: Int { 3 }
    static var kept: Int { 8 }
    init(size: Int = 100) { self.size = size }

    subscript(i: Int) -> Item? { guard let p = parts[i / size], i % size < p.count else { return nil }; return p[i % size] }
    var isEmpty: Bool { ready && total == 0 }
    /// Everything, when it is all here.
    var all: [Item]? { more == nil ? parts.keys.sorted().flatMap { parts[$0]! } : nil }
    /// For the measurements: parts held and asked for now.
    var held: (parts: Int, asking: Int) { (parts.count, running) }

    /// A list that is all here already.
    func set(_ items: [Item]) { take(Start(total: items.count, items: items), chop(items)) }

    private func chop(_ items: [Item]) -> [Int: [Item]] {
        var out: [Int: [Item]] = [:]
        for at in stride(from: 0, to: items.count, by: size) { out[at / size] = Array(items[at..<min(at + size, items.count)]) }
        return out
    }
    private func take(_ s: Start, _ got: [Int: [Item]]) {
        version += 1
        for t in tasks.values { t.cancel() }
        tasks = [:]
        more = s.items.count >= s.total ? nil : s.more
        view = s.view
        parts = got; total = s.total; ready = true; problem = nil
        if first >= total { first = 0; line = 0 }
        want(near)
    }

    /// Asks the page. What shows stays until the new list is here, with the part on screen in it, so nothing blinks.
    func load() async throws {
        guard let start else { return }
        asked += 1
        let mine = asked
        let s = try await start()
        guard mine == asked, !Task.isCancelled else { return }
        var got = chop(s.items)
        if let more = s.more, !near.isEmpty, near.lowerBound < s.total {
            for p in near.lowerBound / size ... min(near.upperBound, s.total - 1) / size where got[p] == nil {
                if let x = try? await more(p * size) { got[p] = x.items }
            }
            guard mine == asked, !Task.isCancelled else { return }
        }
        take(s, got)
    }
    /// The same, tried again until it works.
    func keepLoading(_ model: Model) async {
        for w in [1.0, 3, 8, 20, 40] + Array(repeating: 60, count: 1000) {
            do { try await load(); return } catch {
                if Task.isCancelled { return }
                if (error as? Failure)?.signedOut == true { await model.load(); return }
                problem = error.localizedDescription
            }
            try? await Task.sleep(for: .seconds(w))
            if Task.isCancelled { return }
        }
    }
    /// The server no longer has this list as it was: the page is asked again, once.
    private func renew() {
        guard again == nil else { return }
        again = Task { for w in [0.0, 1, 3, 8, 20, 60] { try? await Task.sleep(for: .seconds(w)); if (try? await load()) != nil { break } }; again = nil }
    }

    /// These are on screen. The rest is worked out from that: what to ask for, give up and forget.
    func want(_ r: Range<Int>) {
        near = r
        guard more != nil, total > 0 else { return }
        var pages: [Int] = []
        func add(_ a: Int, _ b: Int) { let a = max(0, a), b = min(total - 1, b); if a <= b { for p in a / size ... b / size where !pages.contains(p) { pages.append(p) } } }
        if !r.isEmpty { add(r.lowerBound, r.upperBound - 1); add(r.upperBound, r.upperBound + r.count); add(r.lowerBound - r.count, r.lowerBound) }
        if let also { add(also - 1, also + 1) }
        for (p, t) in tasks where !pages.contains(p) { t.cancel(); tasks[p] = nil }
        for p in pages where parts[p] == nil && tasks[p] == nil { let v = version; tasks[p] = Task { await fetch(p, v) } }
        let mid = r.lowerBound / size, far = parts.keys.filter { abs($0 - mid) > Self.kept && !pages.contains($0) }
        if !far.isEmpty { for p in far { parts[p] = nil } }
    }
    private func fetch(_ p: Int, _ v: Int) async {
        // Flown past: not even asked for.
        try? await Task.sleep(for: .milliseconds(30))
        let waits = [0.4, 1.2, 3, 8, 20, 40]
        var tries = 0
        while !Task.isCancelled, v == version, let more {
            if running >= Self.most { try? await Task.sleep(for: .milliseconds(15)); continue }
            running += 1
            let got: Result<Part, Error>
            do { got = .success(try await more(p * size)) } catch { got = .failure(error) }
            running -= 1
            guard !Task.isCancelled, v == version else { return }
            switch got {
            case .success(let x):
                parts[p] = x.items; tasks[p] = nil
                if x.total != total { total = x.total }
                return
            case .failure(let e):
                if (e as? Failure)?.code == 410 { tasks[p] = nil; return renew() }
            }
            try? await Task.sleep(for: .seconds(waits[min(tries, waits.count - 1)]))
            tries += 1
        }
    }
    /// One title, fetched if it isn't here.
    func sure(_ i: Int) async -> Item? {
        if let x = self[i] { return x }
        guard let more else { return nil }
        return try? await more(i / size * size).items.dropFirst(i % size).first
    }

    /// The titles from one place to another, loaded or not. The server gives them all at once, only their keys and kinds.
    func some(_ r: Range<Int>, _ model: Model) async throws -> [Chosen] where Item == Card {
        func brief(_ l: some Sequence<Card>) -> [Chosen] { l.map { Chosen(key: $0.key, type: $0.type) } }
        let r = r.clamped(to: 0..<total)
        if let all { return brief(all[r.clamped(to: 0..<all.count)]) }
        if let view {
            do { return (try await model.get("whole/" + view + "/keys", ["from": String(r.lowerBound), "to": String(r.upperBound)]) as KeysPart).cards }
            catch let f as Failure where f.code == 410 { renew(); throw f }
        }
        // An older server, or this Mac's own copy: part by part.
        var out: [Chosen] = []
        while out.count < r.count, let more {
            let x = try await more(r.lowerBound + out.count).items
            if x.isEmpty { break }
            out += brief(x.prefix(r.count - out.count))
        }
        return out
    }

    /// Scrolls there. Works anywhere in the list, loaded or not.
    func jump(to i: Int) { target = min(max(0, i), max(0, total - 1)); jumps += 1 }
    /// Shows a move at once, while the server is told. Only when everything between is here.
    func move(_ from: Int, to: Int) {
        let r = min(from, to)...max(from, to)
        guard r.upperBound < total, r.allSatisfy({ self[$0] != nil }), let x = self[from] else { return }
        var new = parts
        func put(_ i: Int, _ v: Item) { new[i / size]![i % size] = v }
        if from < to { for i in from..<to { put(i, self[i + 1]!) } } else { for i in to..<from { put(i + 1, self[i]!) } }
        put(to, x)
        parts = new
    }
    fileprivate func seen(_ a: Int, _ b: Int) { if first != a { first = a }; if line != b { line = b } }
}

extension Whole where Item: Decodable {
    /// A page of the server that knows whole=1. `also` is given the whole first answer.
    func ask(_ model: Model, _ path: String, _ q: [String: String], also: @escaping (WholePart<Item>) -> Void = { _ in }) {
        start = { [size] in
            let a: WholePart<Item> = try await model.get(path, q.merging(["whole": "1"]) { $1 })
            also(a)
            return Self.begin(model, view: a.view, total: a.total, a.cards, path, q, size)
        }
    }
    static func begin(_ model: Model, view: String?, total: Int?, _ items: [Item], _ path: String, _ q: [String: String], _ size: Int) -> Start {
        Start(total: total ?? items.count, items: items, more: { at in
            let x: WholePart<Item>
            if let view { x = try await model.get("whole/" + view, ["offset": String(at), "limit": String(size)]) } else { x = try await model.get(path, q.merging(["offset": String(at)]) { $1 }) }
            return (x.total ?? total ?? items.count, x.cards)
        }, view: view)
    }
}

/// How a list is laid out. Every tile has the same height, so where each one goes is known without making it.
enum WholeLook: Equatable {
    /// Pictures at least this wide, their shape, and the room for the words under them.
    case tiles(CGFloat, ratio: CGFloat = 2 / 3, text: CGFloat = 38)
    /// Boxes at least this wide.
    case boxes(CGFloat, height: CGFloat)
    case rows(CGFloat)
    struct Fit: Equatable { var columns: Int, width, height, gap, line: CGFloat }
    func fit(_ w: CGFloat) -> Fit {
        func across(_ least: CGFloat, _ gap: CGFloat) -> (Int, CGFloat) { let n = max(1, Int((w + gap) / (least + gap))); return (n, max(1, (w - CGFloat(n - 1) * gap) / CGFloat(n))) }
        switch self {
        case .tiles(let least, let ratio, let text): let gap: CGFloat = text > 0 ? 14 : 10, (n, t) = across(least, gap), h = (t / ratio + text).rounded(.up); return Fit(columns: n, width: t, height: h, gap: gap, line: h + (text > 0 ? 18 : 10))
        case .boxes(let least, let h): let (n, t) = across(least, 10); return Fit(columns: n, width: t, height: h, gap: 10, line: h + 10)
        case .rows(let h): return Fit(columns: 1, width: w, height: h, gap: 0, line: h)
        }
    }
}

/// A whole list inside any scroll view: as tall as all of it, with only the tiles near the screen made.
struct WholeGrid<Item: Identifiable, Tile: View>: View {
    let whole: Whole<Item>
    let look: WholeLook
    @ViewBuilder let tile: (Int, Item) -> Tile
    private struct Place: Equatable { var width: CGFloat = 0; var from = 0, to = 0, first = 0 }
    @State private var place = Place()
    var body: some View {
        let f = look.fit(place.width), total = whole.total, lines = (total + f.columns - 1) / f.columns
        let from = min(max(0, place.from), lines) * f.columns, to = min(total, max(0, place.to) * f.columns)
        ZStack(alignment: .topLeading) {
            Color.clear
            if place.width > 0, from < to {
                ForEach(from..<to, id: \.self) { i in
                    Group { if let x = whole[i] { tile(i, x).id(x.id) } else { Waiting(look: look, width: f.width) } }
                        .frame(width: f.width, height: f.height, alignment: .top)
                        .offset(x: CGFloat(i % f.columns) * (f.width + f.gap), y: CGFloat(i / f.columns) * f.line)
                }
            }
        }
        .frame(maxWidth: .infinity).frame(height: max(0, CGFloat(lines) * f.line))
        .onGeometryChange(for: Place.self) { [look] g in
            let f = look.fit(g.size.width), see = g.bounds(of: .scrollView) ?? CGRect(origin: .zero, size: g.size)
            // One line above and two below, so their posters are asked for just before they are needed.
            let a = Int((see.minY / f.line).rounded(.down)), b = Int((see.maxY / f.line).rounded(.up))
            return Place(width: g.size.width, from: a - 1, to: b + 2, first: max(0, Int((see.minY / f.line).rounded())))
        } action: { old, new in
            let f = look.fit(new.width), was = whole.first
            place = new
            if old.width > 0, look.fit(old.width).columns != f.columns, was > 0 { whole.jump(to: was) } else { say(new, f) }
        }
        .onChange(of: total) { say(place, look.fit(place.width)) }
    }
    private func say(_ p: Place, _ f: WholeLook.Fit) {
        guard p.width > 0 else { return }
        let n = whole.total, a = min(p.first * f.columns, max(0, n - 1))
        whole.seen(a, min(a + f.columns - 1, max(0, n - 1)))
        let from = min(n, max(0, p.from + 1) * f.columns)
        whole.want(from..<max(from, min(n, max(0, p.to - 2) * f.columns)))
    }
}

/// A title that isn't here yet.
private struct Waiting: View {
    let look: WholeLook, width: CGFloat
    var body: some View {
        let grey = Color.secondary.opacity(0.15)
        switch look {
        case .tiles(_, let ratio, let text): VStack(alignment: .leading, spacing: 6) { grey.frame(height: width / ratio).clipShape(.rect(cornerRadius: 8)); if text > 0 { grey.frame(width: width * 0.7, height: 10).clipShape(.rect(cornerRadius: 4)) } }.accessibilityHidden(true)
        case .boxes: grey.clipShape(.rect(cornerRadius: 8)).accessibilityHidden(true)
        case .rows: grey.frame(width: width * 0.4, height: 12).clipShape(.rect(cornerRadius: 4)).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading).accessibilityHidden(true)
        }
    }
}

/// A page that is one whole list, with something above and below it. This one can jump.
struct WholeScroll<Item: Identifiable, Tile: View, Top: View, Bottom: View>: View {
    let whole: Whole<Item>
    let look: WholeLook
    @ViewBuilder let tile: (Int, Item) -> Tile
    @ViewBuilder let top: Top
    @ViewBuilder let bottom: Bottom
    @State private var at = ScrollPosition(edge: .top)
    @State private var width: CGFloat = 0
    @State private var above: CGFloat = 0
    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                VStack(alignment: .leading, spacing: 0) { top }.frame(maxWidth: .infinity, alignment: .leading).onGeometryChange(for: CGFloat.self) { $0.size.height } action: { above = $0 }
                WholeGrid(whole: whole, look: look, tile: tile).onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }.padding(.horizontal).padding(.vertical, 8)
                bottom
            }
        }
        .scrollPosition($at)
        .onChange(of: whole.jumps) {
            guard let i = whole.target else { return }
            let f = look.fit(width)
            if i == 0 { at.scrollTo(edge: .top) } else { at.scrollTo(y: above + 8 + CGFloat(i / f.columns) * f.line) }
        }
    }
}
extension WholeScroll where Bottom == EmptyView {
    init(whole: Whole<Item>, look: WholeLook, @ViewBuilder tile: @escaping (Int, Item) -> Tile, @ViewBuilder top: () -> Top) { self.init(whole: whole, look: look, tile: tile, top: top, bottom: { EmptyView() }) }
}

/// A list that came whole with its page (an artist's albums, a season's episodes), made as it is scrolled.
struct WholeAll<Item: Identifiable & Equatable, Tile: View>: View {
    let items: [Item]
    let look: WholeLook
    @ViewBuilder let tile: (Int, Item) -> Tile
    @State private var whole = Whole<Item>()
    var body: some View { WholeGrid(whole: whole, look: look, tile: tile).onChange(of: items, initial: true) { whole.set(items) } }
}

extension [Card] {
    /// Music is square; anything else, or both together, has room for a poster.
    var shape: CGFloat { !isEmpty && allSatisfy(\.isSound) ? 1 : 2 / 3 }
}

/// Said above a list that didn't load; it is asked for again by itself.
struct WholeProblem: View {
    let text: String?
    var body: some View { if let text { Label { Text(text) } icon: { Image(systemName: "exclamationmark.triangle") }.foregroundStyle(.secondary).padding(.horizontal) } }
}
