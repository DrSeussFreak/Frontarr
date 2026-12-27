import Foundation

// Titles ticked in a whole list, to add to a list or edit together. Only the rules are here,
// with no screen and no server, so apps/mac/check-choosing.sh can try them by themselves.
// The screens are Select.swift; Android's is Choosing.kt and the website's `chooser` in web/app.js.

/// A title that is ticked: all that is needed to add it to a list or edit it.
struct Chosen: Codable, Hashable { var key, type: String }

struct Choosing {
    /// As many as go into one request.
    static let most = 5000
    /// As many as are edited together.
    static let together = 500
    /// As many as the server puts into a list at a time. More go in turns.
    static let atOnce = 500

    /// In the order they were ticked.
    private(set) var all: [Chosen] = []
    private var keys: Set<String> = []
    /// Where the last tick was, and in which version of the list: places mean nothing in another one.
    private var last: (place: Int, list: Int)?

    var count: Int { all.count }
    func has(_ key: String) -> Bool { keys.contains(key) }

    /// Ticks a title, or takes its tick away. With `range` (Shift is held) it answers the places from the
    /// last one to this one, which all become the same as this one.
    mutating func tap(_ c: Chosen, at place: Int, list: Int, range: Bool = false) -> Range<Int>? {
        let was = last
        set([c], !has(c.key))
        last = (place, list)
        guard range, let was, was.list == list, was.place != place else { return nil }
        return min(was.place, place)..<max(was.place, place) + 1
    }
    mutating func set(_ cs: [Chosen], _ on: Bool) {
        if on { for c in cs where keys.insert(c.key).inserted { all.append(c) } }
        else { let gone = Set(cs.map(\.key)); keys.subtract(gone); all.removeAll { gone.contains($0.key) } }
    }
    mutating func clear() { self = Choosing() }

    /// No more places than go into one request; `cut` when some were left out.
    static func fit(_ r: Range<Int>) -> (places: Range<Int>, cut: Bool) { r.count > most ? (r.lowerBound..<r.lowerBound + most, true) : (r, false) }

    static func turns(_ keys: [String]) -> [[String]] { stride(from: 0, to: keys.count, by: atOnce).map { Array(keys[$0..<min($0 + atOnce, keys.count)]) } }

    enum Editable: Equatable {
        /// Those on the owner's own server, and how many others are left out.
        case yes([Chosen], left: Int)
        /// None of them, or not all of one kind.
        case mixed
        case tooMany
    }
    /// Titles on somebody else's server have a key that isn't a number.
    var editable: Editable {
        let own = all.filter { !$0.key.isEmpty && $0.key.utf8.allSatisfy { (48...57).contains($0) } }
        if Set(own.map(\.type)).count != 1 { return .mixed }
        return own.count > Self.together ? .tooMany : .yes(own, left: all.count - own.count)
    }
}

/// "Drama, Crime" as two names; nothing between two commas is no name.
func namesIn(_ text: String) -> [String] { text.split(separator: ",").map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty } }

/// Only what was filled in, as it is sent to the server.
struct TogetherEdit: Encodable, Equatable {
    var keys: [String]
    var values: [String: String] = [:]
    var add: [String: [String]] = [:]
    var remove: [String: [String]] = [:]
    init(keys: [String], values: [String: String], add: [String: String], remove: [String: String]) {
        self.keys = keys
        self.values = values.mapValues { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.value.isEmpty }
        self.add = add.mapValues(namesIn).filter { !$0.value.isEmpty }
        self.remove = remove.mapValues(namesIn).filter { !$0.value.isEmpty }
    }
    var isEmpty: Bool { values.isEmpty && add.isEmpty && remove.isEmpty }
}

/// What happened to titles added to a list. The server skips and counts those already in it;
/// with no server (`added` is nil) that is only known later.
func addedSaid(_ added: Int?, already: Int, of total: Int, to list: String) -> String {
    guard let added else { return String(localized: "Added to \(list).") }
    if total == 1 { return added > 0 ? String(localized: "Added to \(list).") : String(localized: "It’s already in \(list).") }
    if added == 0 { return String(localized: "All \(already) were already in \(list).") }
    if already == 0 { return String(localized: "Added \(added) to \(list).") }
    return already == 1 ? String(localized: "Added \(added) to \(list), 1 was already there.") : String(localized: "Added \(added) to \(list), \(already) were already there.")
}
