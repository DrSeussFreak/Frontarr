import Foundation

// The "What's new" card: shown once after an update, never on a fresh install,
// and again whenever asked for in Settings. The card itself is WhatsNewCard.swift.
//
// For every release: set `version` to the app's version in apps/mac/build.sh
// (the build stops when they differ, so no release ships with an old card) and
// rewrite `items` in plain words, most useful first. New sentences also go in
// web/lang, like every other sentence on screen.

enum WhatsNew {
    static let version = "0.2.27"
    static let items = [
        "Fold a group of the menu in one Frontarr app and it is folded in all of them: on this Mac, on the web and on your phone. Each person has their own.",
        "With no connection the change is remembered and sent later. What this Mac had folded before was carried over.",
        "Home has a new row, New TV: the shows that just got an episode, one card for each show, saying which episode is the newest. Move it or hide it with Change, like any row.",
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
