import Foundation

/// What each Audiobookshelf library is called in the sidebar and on its page, given the Plex libraries' names.
/// Its own name while that is free. When a Plex library has the name already: just "Audiobookshelf" if it is
/// the only one that clashes, and "Audiobookshelf: <name>" when several do. Nothing in brackets.
/// Tried by itself in apps/mac/check-names.sh.
func shelfTitles(plex: [String], names: [String]) -> [String] {
    let taken = Set(plex.map { $0.lowercased() }), low = names.map { $0.lowercased() }
    let alone = low.filter { taken.contains($0) }.count == 1 && !taken.contains("audiobookshelf") && !low.contains("audiobookshelf")
    return names.enumerated().map { i, n in !taken.contains(low[i]) ? n : alone ? "Audiobookshelf" : "Audiobookshelf: " + n }
}
