import Foundation

// The "What's new" card: shown once after an update, never on a fresh install,
// and again whenever asked for in Settings. The card itself is WhatsNewCard.swift.
//
// For every release: set `version` to the app's version in apps/mac/build.sh
// (the build stops when they differ, so no release ships with an old card) and
// rewrite `items` in plain words, most useful first. New sentences also go in
// web/lang, like every other sentence on screen.

enum WhatsNew {
    static let version = "0.2.24"
    static let items = [
        "Settings is now one page in nine sections, the same in every Frontarr app: Account and sign-in, Appearance, Playback, Downloads and offline copy, Menu, Notifications, Lock and PIN, Connections and About.",
        "Download quality moved from the Downloads page into Settings. The Downloads page shows what is chosen and has a button to change it.",
        "The Settings window (Command-comma) has the same nine sections as its tabs.",
        "The lock is in Settings under Lock and PIN, and the version, What’s new and Open at login are under About.",
        "Nothing you had set was changed.",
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
