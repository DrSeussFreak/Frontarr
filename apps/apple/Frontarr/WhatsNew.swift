import Foundation

// The "What's new" card: shown once after an update, never on a fresh install,
// and again whenever asked for in Settings. The card itself is WhatsNewCard.swift.
//
// For every release: set `version` to the app's version in apps/mac/build.sh
// (the build stops when they differ, so no release ships with an old card) and
// rewrite `items` in plain words, most useful first. New sentences also go in
// web/lang, like every other sentence on screen.

enum WhatsNew {
    static let version = "0.2.22"
    static let items = [
        "The menu is now in groups: Library, Lists, Discover, Yours and Manage. Click a group’s heading to fold it or open it; this Mac remembers which are folded, for each person.",
        "Settings is always the last thing in the menu.",
        "Edit menu moves an entry inside its group, hides it or renames it. What you hide can still be opened from Settings, under Menu.",
        "The groups and dividers you could make yourself are gone: the fixed groups replace them. Your order, hidden entries, names and pinned lists are kept.",
        "“Smart playlists” is now “Smart lists”, and BackTrackarr’s “Year in review” is now “Year in BackTrackarr”, so it isn’t mistaken for “Your year”.",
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
