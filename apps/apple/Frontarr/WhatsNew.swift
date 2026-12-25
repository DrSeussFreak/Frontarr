import Foundation

// The "What's new" card: shown once after an update, never on a fresh install,
// and again whenever asked for in Settings. The card itself is WhatsNewCard.swift.
//
// For every release: set `version` to the app's version in apps/mac/build.sh
// (the build stops when they differ, so no release ships with an old card) and
// rewrite `items` in plain words, most useful first. New sentences also go in
// web/lang, like every other sentence on screen.

enum WhatsNew {
    static let version = "0.2.23"
    static let items = [
        "The menu is now grouped by kind: Movies, TV, Live TV, Books, Music and Photos each have their own group, and audiobooks from Plex and Audiobookshelf sit together under Books.",
        "Watchlist, Playlists, Smart lists, Collections and the lists you pinned are together in one group, Playlists.",
        "After those come Discover, Yours and Manage, with Settings always last.",
        "A group with only one thing in it shows just that thing, with no heading over it. Click any other heading to fold its group or open it; this Mac remembers which are folded, for each person.",
        "Your order, hidden entries, names and pinned lists are kept. Edit menu moves an entry inside its group.",
    ]

    enum After { case show, quiet, fresh }
    /// What to do when the app opens. `seen` is the release whose card was closed on this Mac;
    /// `usedBefore` is false on a first install, which is told nothing.
    static func after(seen: String?, usedBefore: Bool, version: String = WhatsNew.version) -> After {
        if seen == version { return .quiet }
        if seen == nil, !usedBefore { return .fresh }
        return .show
    }
}
