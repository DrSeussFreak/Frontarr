import Foundation

// The "What's new" card: shown once after an update, never on a fresh install,
// and again whenever asked for in Settings. The card itself is WhatsNewCard.swift.
//
// For every release: set `version` to the app's version in apps/mac/build.sh
// (the build stops when they differ, so no release ships with an old card) and
// rewrite `items` in plain words, most useful first. New sentences also go in
// web/lang, like every other sentence on screen.

enum WhatsNew {
    static let version = "0.2.25"
    static let items = [
        "Every list is now whole: the scroll bar covers all of it from the start, with no “Show more”. That goes for libraries, music, search, playlists, collections, photos and books.",
        "Jump to any letter or drag anywhere in a list, however long. Titles and posters load just ahead of you.",
        "A poster or part of a list that doesn’t load is asked for again by itself, so no empty boxes are left.",
        "Playlists and smart lists can be arranged anywhere in the list, not only near the top.",
        "Update the Frontarr server too: long lists need the new server to show their full length.",
        "Settings is now one page in nine sections, the same in every Frontarr app: Account and sign-in, Appearance, Playback, Downloads and offline copy, Menu, Notifications, Lock and PIN, Connections and About.",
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
