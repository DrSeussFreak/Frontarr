import Foundation

// Whose a download is. A download belongs to the person who made it: the
// account's name and the server, the same as the Mac's own copy uses (Kept.swift).
// Everything that lists, plays, marks or reports downloads covers the signed-in
// person's own only; another person's files stay where they are, untouched, for
// when that person is back. Kept apart from Downloads.swift so that
// apps/mac/check-downloads.sh can try it by itself.

/// The person, as downloads remember them.
func downloadsWho(name: String?, server: String?) -> String { (name ?? "") + "\n" + (server ?? "") }

/// Which person's downloads show now. Signed out: nobody's. Locked (the server then leaves
/// its own name out): still theirs, when it is the same person.
func downloadsPerson(now: String, signedIn: Bool, locked: Bool, name: String?, server: String?) -> String {
    if !signedIn { return "" }
    let n = name ?? ""
    if locked { return now.split(separator: "\n", omittingEmptySubsequences: false).first.map(String.init) == n ? now : "" }
    if n.isEmpty { return now }
    return downloadsWho(name: name, server: server)
}

/// Whether a download with this owner is this person's. Nobody signed in has none.
func downloadsMine(_ owner: String?, _ person: String) -> Bool { !person.isEmpty && owner == person }

/// Downloads from before they had an owner go to this person, once: after it none is left without.
func downloadsClaimed(_ owners: [String?], _ person: String) -> [String?] { person.isEmpty ? owners : owners.map { ($0 ?? "").isEmpty ? person : $0 } }

/// Who this is whatever they are called: the server's number for them, and the server. Empty from a server too old to say.
func downloadsId(id: Int?, server: String?) -> String { (id ?? 0) > 0 && !(server ?? "").isEmpty ? "\(id!)\n\(server!)" : "" }

/// A person renamed in Plex keeps their downloads. Each download carries its maker's number
/// beside the name: theirs under an older name follow the new one, theirs without a number
/// get it, and one under this name that is someone else's by number waits for them.
/// Gives each download's owner and number as they should be now.
func downloadsFollowed(_ all: [(owner: String?, id: String?)], _ person: String, _ id: String) -> [(owner: String?, id: String?)] {
    if person.isEmpty || id.isEmpty { return all }
    return all.map { d in
        if d.id == id { return (person, id) }
        if d.owner != person { return d }
        if (d.id ?? "").isEmpty { return (person, id) }
        return ("\n" + d.id!, d.id)
    }
}

/// A folder name for a person's files that tells nothing about them.
func downloadsTag(_ person: String) -> String {
    var h: UInt64 = 0xcbf29ce484222325
    for b in person.utf8 { h = (h ^ UInt64(b)) &* 0x100000001b3 }
    let s = String(h, radix: 16)
    return String(repeating: "0", count: 16 - s.count) + s
}
