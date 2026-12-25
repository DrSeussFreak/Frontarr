import Foundation

// The "What's new" card: shown once after an update, never on a fresh install,
// and again whenever asked for in Settings. The card itself is WhatsNewCard.swift.
//
// For every release: set `version` to the app's version in apps/mac/build.sh
// (the build stops when they differ, so no release ships with an old card) and
// rewrite `items` in plain words, most useful first. New sentences also go in
// web/lang, like every other sentence on screen.

enum WhatsNew {
    static let version = "0.2.28"
    static let items = [
        "New in the menu and in Settings, under Connections: Refresh Frontarr. It reads Plex again so every screen shows how things are now, and the owner’s also asks BackTrackarr to do the same. Nothing is scanned.",
        "“Refresh libraries” is now called “Scan Plex libraries”: that is the one that has Plex look through its folders for new files.",
        "Update the Frontarr server too: Refresh Frontarr needs the new one.",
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
