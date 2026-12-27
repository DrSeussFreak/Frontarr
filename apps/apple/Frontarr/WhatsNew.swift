import Foundation

// The "What's new" card: shown once after an update, never on a fresh install,
// and again whenever asked for in Settings. The card itself is WhatsNewCard.swift.
//
// For every release: set `version` to the app's version in apps/mac/build.sh
// (the build stops when they differ, so no release ships with an old card) and
// rewrite `items` in plain words, most useful first. New sentences also go in
// web/lang, like every other sentence on screen.

enum WhatsNew {
    static let version = "0.2.36"
    static let items = [
        "Select several titles at once: press Select in a library, in Search or in a list, tick the posters, then add them all to a list. Titles already in the list are skipped.",
        "The owner can also edit the ticked titles together: year, content rating, studio, release date, and tags to add or take away.",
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
