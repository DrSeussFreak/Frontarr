import SwiftUI

/// Suggestions BackTrackarr made for whoever is signed in, as the web app's For you page shows them.
struct ForYouView: View {
    @Environment(Model.self) private var model
    struct Rec: Codable, Identifiable {
        var id: Int
        var title: String
        var year: Int?
        var key, thumb, reason, overview, rt, added_to: String?
        var tmdb_rating: Double?
        var providers: [String]?
        var facts: String { [tmdb_rating.flatMap { $0 > 0 ? String(format: "★ %.1f", $0) : nil }, rt, providers?.joined(separator: ", ")].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ") }
        var name: String { title + ((year ?? 0) > 0 ? " (\(year!))" : "") }
    }
    struct Recs: Codable { var user: String?; var can_add: Bool?; var items: [Rec] }
    struct Added: Codable { var message: String? }
    struct Nothing: Codable {}
    @State private var kind = "movie"
    @State private var added: Set<Int> = []
    var body: some View {
        Loading(id: kind) { try await model.get("backtrackarr/recs", ["kind": kind]) as Recs } show: { d in
            let have = d.items.filter { !($0.key ?? "").isEmpty }, other = d.items.filter { ($0.key ?? "").isEmpty }
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    Text("Suggestions from BackTrackarr" + (d.user.map { " for \(model.person($0))" } ?? "") + ".").foregroundStyle(.secondary).padding(.horizontal)
                    Picker("Show", selection: $kind) { Text("Movies").tag("movie"); Text("Shows").tag("show") }.pickerStyle(.segmented).labelsHidden().frame(maxWidth: 260).padding(.horizontal)
                    if d.items.isEmpty { ContentUnavailableView("No suggestions yet", systemImage: "sparkles", description: Text("BackTrackarr has no suggestions here yet.")) }
                    if !have.isEmpty { Shelf(title: "Already in Plex", cards: have.map { Card(key: $0.key!, type: kind, title: $0.title, year: $0.year, thumb: $0.thumb) }) }
                    if !other.isEmpty {
                        Text("Not in Plex yet").font(.title3.bold()).padding(.horizontal).accessibilityAddTraits(.isHeader)
                        ForEach(other) { x in
                            VStack(alignment: .leading, spacing: 5) {
                                Text(x.name).font(.headline)
                                if !x.facts.isEmpty { Text(x.facts).font(.callout).foregroundStyle(.secondary) }
                                if let r = x.reason, !r.isEmpty { Text(r).foregroundStyle(.secondary) }
                                if let o = x.overview, !o.isEmpty { Text(o).lineLimit(4) }
                                if let a = x.added_to, !a.isEmpty { Text("Asked for in \(a)").foregroundStyle(.secondary) }
                                else if added.contains(x.id) { Text("Added").foregroundStyle(.secondary) }
                                else if d.can_add == true {
                                    Button(kind == "movie" ? "Add to Radarr" : "Add to Sonarr") {
                                        Task { await model.attempt { let r: Added = try await model.post("backtrackarr/recs/\(x.id)/add", Nothing()); model.notice = r.message ?? "Added."; added.insert(x.id) } }
                                    }
                                }
                            }.frame(maxWidth: 720, alignment: .leading).padding(.horizontal)
                            Divider().padding(.horizontal)
                        }
                    }
                }.padding(.vertical)
            }
        }
    }
}
