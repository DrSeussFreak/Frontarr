import SwiftUI

// Things worth fixing in the owner's libraries, worked out by the server from
// Frontarr's copy: the same page as on the web.

struct CheckupResult: Decodable {
    struct Copy: Decodable, Hashable { var key, library, note: String }
    struct Row: Decodable, Hashable { var key, title, library, note: String; var year: Int?; var copies: [Copy]? }
    struct Lib: Decodable, Hashable { var id, title, type: String }
    var total: Int
    var rows: [Row]
    var unknown: Int?
    var libraries: [Lib]
}

struct CheckupView: View {
    @Environment(Model.self) private var model
    @State private var kind = "duplicates"
    @State private var library = ""
    static let kinds = [("duplicates", "Duplicates"), ("missing", "Missing episodes"), ("quality", "Low quality"), ("subtitles", "No subtitles")]
    static let about = [
        "duplicates": "Films you have more than once, in one library or several, and titles with more than one file.",
        "missing": "Gaps between the episodes you have. Specials aren’t counted, and episodes after the last one you have can’t be seen here.",
        "quality": "Films and episodes smaller than 720p, the worst first.",
        "subtitles": "Films and shows with no subtitles at all, not even in another language.",
    ]
    static let what = ["duplicates": ("title kept twice", "titles kept twice"), "missing": ("show with gaps", "shows with gaps"), "quality": ("low-quality title", "low-quality titles"), "subtitles": ("title without subtitles", "titles without subtitles")]
    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Picker("What to check", selection: $kind) { ForEach(Self.kinds, id: \.0) { Text($0.1).tag($0.0) } }.pickerStyle(.segmented).labelsHidden()
            Text(Self.about[kind] ?? "").foregroundStyle(.secondary)
            Loading(id: kind + "/" + library) { try await model.get("checkup", ["kind": kind, "section": library]) as CheckupResult } show: { d in
                VStack(alignment: .leading, spacing: 10) {
                    Picker("Library", selection: $library) {
                        Text("All libraries").tag("")
                        ForEach(d.libraries.filter { kind != "missing" || $0.type == "show" }, id: \.id) { Text($0.title).tag($0.id) }
                    }.fixedSize()
                    if kind == "subtitles", let u = d.unknown, u > 0 { Text("\(u.formatted()) \(u == 1 ? "title isn’t" : "titles aren’t") checked yet. Frontarr learns about subtitles once the Plex copy has read each title in full.").font(.callout).foregroundStyle(.secondary) }
                    Text(count(d)).font(.headline)
                    List {
                        ForEach(groups(d.rows), id: \.0) { lib, rows in
                            Section(lib) {
                                ForEach(rows, id: \.self) { r in
                                    VStack(alignment: .leading, spacing: 3) {
                                        NavigationLink(value: Card(key: r.key, type: kind == "missing" ? "show" : "movie", title: r.title)) { Text(r.title + (r.year.map { $0 > 0 ? " (\($0))" : "" } ?? "")).fontWeight(.medium) }
                                        Text(r.note).font(.subheadline).foregroundStyle(.secondary)
                                        ForEach(r.copies ?? [], id: \.self) { c in
                                            NavigationLink(value: Card(key: c.key, type: "movie", title: r.title)) { Text("\(c.library) · \(c.note)").font(.subheadline) }.padding(.leading, 14)
                                        }
                                    }.padding(.vertical, 2)
                                }
                            }
                        }
                    }
                }
            }.id(kind) // another check starts empty, never with the last one's titles
        }.frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading).padding()
    }
    func count(_ d: CheckupResult) -> String {
        guard d.total > 0, let w = Self.what[kind] else { return "Nothing found. All good here." }
        return "\(d.total.formatted()) \(d.total == 1 ? w.0 : w.1)" + (d.total > d.rows.count ? ", the first \(d.rows.count.formatted()) shown" : "")
    }
    func groups(_ rows: [CheckupResult.Row]) -> [(String, [CheckupResult.Row])] {
        var order: [String] = [], by: [String: [CheckupResult.Row]] = [:]
        for r in rows { if by[r.library] == nil { order.append(r.library) }; by[r.library, default: []].append(r) }
        return order.map { ($0, by[$0]!) }
    }
}
