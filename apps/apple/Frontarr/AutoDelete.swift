import Foundation

// Auto-delete's own reasoning, apart from the screen (BackTrackarr.swift) so it can be
// checked by itself (apps/mac/check-autodelete.sh). The rule is BackTrackarr's: what
// the box shows is what BackTrackarr holds, read when the page opens and after each save.

/// One Sonarr or Radarr copy's rule, as BackTrackarr gives it.
struct AutoDeleteRule: Codable, Identifiable {
    var instance: String; var arr_id: Int; var enabled: Bool; var users: [String]?; var wait_minutes: Int; var tagged: Bool?
    /// Only on a show, and only from a BackTrackarr new enough to know it;
    /// left out when saving, BackTrackarr keeps what it has.
    var whole_series: Bool?
    var keep_last: Int?
    var id: String { instance + "/\(arr_id)" }
}

/// Whether what is on screen differs from what BackTrackarr holds: then it isn't saved yet, whatever the switch shows.
func autoDeleteUnsaved(held: AutoDeleteRule, shown: AutoDeleteRule) -> Bool {
    shown.enabled != held.enabled || Set(shown.users ?? []) != Set(held.users ?? []) || shown.wait_minutes != held.wait_minutes ||
        shown.whole_series != nil && (shown.whole_series == true) != (held.whole_series == true) || shown.keep_last != nil && shown.keep_last != held.keep_last
}

/// What to say after a save: read from what BackTrackarr holds now (`held`, read back after saving), not from what was sent.
/// Anything it didn't take is said in plain words. No `held`: it took the save, but couldn't be read back.
func autoDeleteSaid(title: String, sent: AutoDeleteRule, held: AutoDeleteRule?, person: (String) -> String = { $0 }) -> String {
    guard let held else { return "Saved for \(title), but BackTrackarr couldn’t be read back just now, so what it holds isn’t shown here. Open the page again to look." }
    let on = held.enabled, whole = held.whole_series == true
    let said = whole ? (on ? "Auto-delete on for \(title), and the whole show goes when it is finished" : "The whole show goes once \(title) is finished") : on ? "Auto-delete on for \(title)" : "Auto-delete off for \(title)"
    var notes: [String] = []
    if sent.enabled != on { notes.append(on ? "BackTrackarr still has it on." : "BackTrackarr did not turn it on.") }
    if let w = sent.whole_series, w != whole { notes.append(whole ? "BackTrackarr still removes the whole show when it is finished." : "BackTrackarr did not take “the whole show”.") }
    let has = held.users ?? []
    let dropped = (sent.users ?? []).filter { !has.contains($0) }
    if !dropped.isEmpty { notes.append("BackTrackarr doesn’t know " + dropped.map(person).joined(separator: ", ") + ", so " + (dropped.count == 1 ? "that person was" : "they were") + " left out.") }
    if sent.wait_minutes != held.wait_minutes { notes.append("BackTrackarr holds another wait than the one sent.") }
    if let k = sent.keep_last, k != held.keep_last { notes.append("BackTrackarr keeps \(held.keep_last ?? 0) newest episodes, not the number sent.") }
    return notes.isEmpty ? said : said + ". " + notes.joined(separator: " ")
}
