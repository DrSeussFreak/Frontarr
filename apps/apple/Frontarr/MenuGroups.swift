import Foundation

/// The menu's groups, in one place: which entry sits in which group, the order a group shows them in, and
/// what a saved order, a hidden entry or a folded group does to that. Nothing here touches the screen or the
/// server (apps/mac/check-menu.sh tries it). The web and Android hold the same table (web/menu.js,
/// MenuGroups.kt): change all three together.
enum MenuGroups {
    static let groups: [(id: String, title: String)] = [("movies", "Movies"), ("tv", "TV"), ("live", "Live TV"), ("books", "Books"), ("music", "Music"), ("photos", "Photos"), ("other", "Other libraries"), ("lists", "Playlists"), ("discover", "Discover"), ("yours", "Yours"), ("manage", "Manage")]
    /// Every entry any Frontarr app has, in the order its group shows it. The libraries themselves come first in
    /// Library, pinned lists last in Lists. BackTrackarr's three pages have one id on the web and another in the apps.
    static let inGroup: [String: [String]] = [
        "live": ["live", "dvr"],
        "lists": ["watchlist", "fixed", "smart", "collection"],
        "discover": ["foryou", "explore", "requests", "add"],
        "yours": ["notices", "bthistory", "bt/history", "btcalendar", "bt/calendar", "year", "btyear", "bt/year", "reports", "downloads", "together", "remote"],
        "manage": ["activity", "arr", "apps", "checkup", "libraries", "copy", "hooks"]]
    /// Only the owner ever sees these, whatever a saved order says.
    static let ownerOnly = Set(inGroup["manage"]! + ["add"])
    /// Folded until somebody opens it.
    static let startShut = ["manage"]
    private static let named: [String: String] = { var d = [String: String](); for (g, l) in inGroup { for id in l { d[id] = g } }; return d }()
    private static let rankOf: [String: Int] = { var d = [String: Int](); for (_, l) in inGroup { for (i, id) in l.enumerated() { d[id] = 10 + i } }; return d }()

    /// An entry as the menu's rules see it: pin is a list somebody pinned, kind a group or divider made by hand.
    struct Entry { var id: String; var pin = false; var kind = ""; var media = "" }
    /// A library goes by its kind (media): films, shows, music, audiobooks, photos. Audiobookshelf's are books.
    private static let mediaGroup = ["movie": "movies", "show": "tv", "artist": "music", "audiobook": "books", "photo": "photos"]
    /// single: one entry only, shown as that entry with no heading over it, and never folded.
    struct Group: Identifiable { let id, title: String; let items: [String]; let shut: Bool; var single: Bool { items.count == 1 } }
    /// all: every entry this person may have, hidden ones too, in menu order, each with its group.
    struct Layout { let all: [(id: String, group: String)]; let top: [String]; let groups: [Group]; let bottom: [String]; let hidden: [String] }

    /// "top", a group's id, "bottom", or "" for the groups and dividers people once made themselves, which are gone.
    static func groupOf(_ e: Entry) -> String {
        if !e.kind.isEmpty || e.id.hasPrefix("g:") || e.id.hasPrefix("d:") { return "" }
        if e.id == "home" || e.id == "search" { return "top" }
        if e.id == "settings" { return "bottom" }
        if let g = named[e.id] { return g }
        if e.pin { return "lists" }
        if e.id.hasPrefix("abs") { return "books" }
        if e.id.hasPrefix("lib") { return mediaGroup[e.media] ?? "other" }
        return "yours"
    }
    private static func rank(_ id: String) -> Int { rankOf[id] ?? (id == "home" ? 0 : id == "search" ? 1 : id.hasPrefix("lib") ? 2 : id.hasPrefix("abs") ? 3 : 99) }
    private static func place(_ g: String) -> Int { g == "top" ? -1 : g == "bottom" ? 99 : groups.firstIndex { $0.id == g } ?? 50 }

    /// Sorts the entries into the menu. order and hidden are what the person saved; shut is the groups folded on this Mac.
    static func layout(_ entries: [Entry], order: [String], hidden: [String], owner: Bool, shut: [String] = []) -> Layout {
        var at = [String: Int](); for (i, id) in order.enumerated() where at[id] == nil { at[id] = i }
        var seen = Set<String>(), all: [(id: String, group: String, n: Int)] = []
        for (n, e) in entries.enumerated() {
            let g = groupOf(e)
            if g.isEmpty || (!owner && ownerOnly.contains(e.id)) || !seen.insert(e.id).inserted { continue }
            all.append((e.id, g, n))
        }
        all.sort { a, b in (place(a.group), at[a.id] ?? 1_000_000, rank(a.id), a.n) < (place(b.group), at[b.id] ?? 1_000_000, rank(b.id), b.n) }
        let off = Set(hidden)
        func isOff(_ x: (id: String, group: String, n: Int)) -> Bool { x.group != "bottom" && off.contains(x.id) }
        func of(_ g: String) -> [String] { all.filter { $0.group == g && !isOff($0) }.map(\.id) }
        return Layout(all: all.map { ($0.id, $0.group) }, top: of("top"), groups: groups.map { g in let l = of(g.id); return Group(id: g.id, title: g.title, items: l, shut: l.count > 1 && shut.contains(g.id)) }.filter { !$0.items.isEmpty }, bottom: of("bottom"), hidden: all.filter(isOff).map(\.id))
    }

    /// The order to save after an entry is put before or after another one of its own group; nil when they aren't in the same group.
    static func moved(_ entries: [Entry], order: [String], owner: Bool, id: String, target: String, after: Bool) -> [String]? {
        let all = layout(entries, order: order, hidden: [], owner: owner).all
        guard id != target, let a = all.first(where: { $0.id == id }), let t = all.first(where: { $0.id == target }), a.group == t.group else { return nil }
        var ids = all.map(\.id).filter { $0 != id }
        ids.insert(id, at: (ids.firstIndex(of: target) ?? ids.count - 1) + (after ? 1 : 0))
        return ids
    }
    /// The order to save after one group's shown entries were dragged into a new order: they keep the places they had between them.
    static func reordered(_ entries: [Entry], order: [String], owner: Bool, group: [String]) -> [String] {
        let all = layout(entries, order: order, hidden: [], owner: owner).all.map(\.id), mine = Set(group)
        var next = group.makeIterator()
        return all.map { mine.contains($0) ? (next.next() ?? $0) : $0 }
    }

    /// Which groups are folded is one of the person's settings ("menuShut"), the same in every app. The server keeps the newest.
    struct Folds: Codable { var at: Double; var shut: [String] }
    /// The folded groups from what was saved (nil: never changed).
    static func shutOf(_ saved: [String]?) -> [String] { saved ?? startShut }
    /// Before that, each Mac kept its own note. What to send up once, or nil: nothing kept, or the server has folds already.
    static func carry(_ kept: [String]?, serverHas: Bool) -> [String]? { serverHas ? nil : kept }
    static func folded(_ now: [String], _ group: String) -> [String] { now.contains(group) ? now.filter { $0 != group } : now + [group] }
}
