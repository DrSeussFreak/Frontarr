import Foundation

// The "What's new" card: shown once after an update, never on a fresh install,
// and again whenever asked for in Settings. The card itself is WhatsNewCard.swift.
//
// For every release: set `version` to the app's version in apps/mac/build.sh
// (the build stops when they differ, so no release ships with an old card) and
// rewrite `items` in plain words, most useful first. New sentences also go in
// web/lang, like every other sentence on screen.

enum WhatsNew {
    static let version = "0.2.30"
    static let items = [
        "Less on each page. Play stays in front with the two or three things you use most beside it; the rest is under More, in the same order on the web, the Mac and Android.",
        "On a film or show: Mark as watched and Add to a list are now beside Play; the rest is under More.",
        "On a playlist: Play all, Shuffle and Edit stay out; Start over, Show on Home, Pin to menu, Rename and Delete are under More.",
        "A few names are now the same in every app, such as “Instant mix”, “Clear filters” and “Save as a smart playlist”.",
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
