import Foundation

/// The keyboard shortcuts, the same as on the website and Android. Someone's own
/// keys (changed on the website, Customize, Keyboard shortcuts) are kept with
/// their other settings, so they work here too.
enum KeyTable {
    enum Name: String, CaseIterable { case search, help, play, back, forward, mute, next, previous, fullscreen }
    enum What: Equatable { case press(Name), go(String), wait }
    static let standard: [Name: String] = [.search: "/", .help: "?", .play: "k", .back: "j", .forward: "l", .mute: "m", .next: "n", .previous: "p", .fullscreen: "f"]
    /// After G: where to go. The website has G N for Notices too; the Mac has no such page.
    static let places: [(key: String, place: String, name: String)] = [("h", "home", "Home"), ("l", "live", "Live TV"), ("d", "dvr", "Recordings"), ("w", "watchlist", "Watchlist"), ("s", "settings", "Settings")]

    /// One character, and not G (which starts "go to").
    static func good(_ v: String) -> Bool { v.count == 1 && v.lowercased() != "g" }
    static func keys(_ own: [String: String]) -> [Name: String] {
        var t = standard
        for n in Name.allCases { let v = (own[n.rawValue] ?? "").trimmingCharacters(in: .whitespaces).lowercased(); if good(v) { t[n] = v } }
        return t
    }
    /// What a typed character means, or nil when it is nobody's.
    static func decide(_ typed: String, own: [String: String], playing: Bool, afterG: Bool) -> What? {
        let k = typed.lowercased()
        if afterG, !playing, let p = places.first(where: { $0.key == k }) { return .go(p.place) }
        let t = keys(own)
        if let n = Name.allCases.first(where: { t[$0] == k }) {
            switch n {
            case .help: return .press(n)
            case .search: return playing ? nil : .press(n)
            default: return playing ? .press(n) : nil
            }
        }
        return k == "g" && !playing ? .wait : nil
    }
}
