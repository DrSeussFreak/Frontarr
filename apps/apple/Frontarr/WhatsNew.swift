import Foundation

// The "What's new" card: shown once after an update, never on a fresh install,
// and again whenever asked for in Settings. The card itself is WhatsNewCard.swift.
//
// For every release: set `version` to the app's version in apps/mac/build.sh
// (the build stops when they differ, so no release ships with an old card) and
// rewrite `items` in plain words, most useful first. New sentences also go in
// web/lang, like every other sentence on screen.

enum WhatsNew {
    static let version = "0.2.29"
    static let items = [
        "Edit menu has a Done button that is always in sight, and Escape leaves it. Before, on the Mac it could be out of reach.",
        "Move a menu entry anywhere, also into another group: the arrows carry it on into the next group, and its menu sends it to any group.",
        "Move whole groups with the arrows beside their names, so TV can come before Movies.",
        "Your arrangement follows you to every Frontarr app. Reset puts it back the way it came.",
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
