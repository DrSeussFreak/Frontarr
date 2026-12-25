import Foundation

/// The order of Home's rows, in one place: what a saved order does to the rows the server sends, and what is
/// saved when a row is moved, hidden or shown. Nothing here touches the screen or the server
/// (apps/mac/check-home.sh tries it). A row is known by its title.
///
/// The server sends the rows as it builds them. A person's order (`home.order` in their settings) names the
/// rows they arranged; a row it doesn't name, such as one that is new, comes after those, in the server's order.
/// A row the order names that isn't sent just now (nothing in it today) keeps its place for when it's back.
enum HomeOrder {
    /// The saved order with every row the server sends added, each once.
    private static func whole(_ titles: [String], _ order: [String]) -> [String] {
        var seen = Set<String>()
        return (order + titles).filter { seen.insert($0).inserted }
    }
    /// Every row the server sends, in the person's order. This is what the editor lists.
    static func arranged(_ titles: [String], order: [String]) -> [String] {
        let here = Set(titles)
        return whole(titles, order).filter { here.contains($0) }
    }
    /// The rows Home shows: the same, without the hidden ones.
    static func shown(_ titles: [String], order: [String], hidden: [String]) -> [String] {
        arranged(titles, order: order).filter { !hidden.contains($0) }
    }
    /// The order to save once the rows on screen stand as `now`: rows that aren't sent just now stay where they were.
    private static func saving(_ titles: [String], _ order: [String], _ now: [String]) -> [String] {
        let here = Set(titles)
        var next = now.makeIterator()
        return whole(titles, order).compactMap { here.contains($0) ? next.next() : $0 }
    }
    /// Whether a row can go one place up (-1) or down (1). Hidden rows (`past`) are stepped over.
    static func canMove(_ titles: [String], order: [String], past hidden: [String] = [], title: String, by: Int) -> Bool {
        moved(titles, order: order, past: hidden, title: title, by: by) != nil
    }
    /// The order to save after a row goes one place up (-1) or down (1) among the rows on screen; nil at the edge.
    /// On Home itself the hidden rows aren't on screen, so they are stepped over (`past`).
    static func moved(_ titles: [String], order: [String], past hidden: [String] = [], title: String, by: Int) -> [String]? {
        var all = arranged(titles, order: order)
        let seen = all.filter { !hidden.contains($0) }
        guard let i = seen.firstIndex(of: title), seen.indices.contains(i + by), by != 0 else { return nil }
        let beside = seen[i + by]
        all.removeAll { $0 == title }
        guard let at = all.firstIndex(of: beside) else { return nil }
        all.insert(title, at: by < 0 ? at : at + 1)
        return saving(titles, order, all)
    }
    /// The order to save after rows were dragged in the editor: `from` are their places in `arranged`, `to` the
    /// place they were dropped before (the count for the end), as a list's drag reports it.
    static func dragged(_ titles: [String], order: [String], from: IndexSet, to: Int) -> [String] {
        let all = arranged(titles, order: order)
        let carried = from.filter { all.indices.contains($0) }.map { all[$0] }
        var out: [String] = []
        for (i, t) in all.enumerated() {
            if i == to { out += carried }
            if !from.contains(i) { out.append(t) }
        }
        if to >= all.count { out += carried }
        return saving(titles, order, out)
    }
    /// The hidden rows after one is hidden or shown.
    static func hiding(_ hidden: [String], title: String, hide: Bool) -> [String] {
        hidden.filter { $0 != title } + (hide ? [title] : [])
    }
    /// What goes into `home` in the person's settings: only what is given, so a row's own choices
    /// (`rows`) and anything else kept there stay as they are.
    static func saved(order: [String]? = nil, hidden: [String]? = nil) -> [String: [String]] {
        var out: [String: [String]] = [:]
        if let order { out["order"] = order }
        if let hidden { out["hidden"] = hidden }
        return out
    }
}
