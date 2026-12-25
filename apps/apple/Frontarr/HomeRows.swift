import SwiftUI

// Home rows with their own poster size, filters and sorting, chosen with
// Change beside the row; and the menu, arranged in place with Edit menu.
// Both are kept per person on the server, so every Frontarr app agrees.

let rowSizes: [(String, String, CGFloat)] = [("s", "Small", 0.7), ("m", "Medium", 1), ("l", "Large", 1.4), ("xl", "Very large", 1.9)]
let rowSorts: [(String, String)] = [("", "As it comes"), ("added", "Newest added"), ("title", "Title"), ("year", "Year"), ("released", "Release date"), ("audienceRating", "Rating"), ("lastWatched", "Last watched"), ("runtime", "Length")]
@MainActor var genreCache: [String]?

struct HomeShelf: View {
    @Environment(Model.self) private var model
    let row: Row
    @State private var cards: [Card] = []
    @State private var total = 0
    @State private var loading = false
    @State private var genres: [String] = genreCache ?? []
    private var continuing: Bool { row.title == "Continue watching" || row.title == "Continue listening" }
    private var opt: RowOpt { model.rowOpt(row.title) }
    private var says: String {
        let o = opt
        return [o.unwatched == true ? "unwatched" : nil, o.genre, o.decade.map { $0 + "s" }, o.library.flatMap { id in model.me?.sections?.first { $0.id == id }?.title },
                o.sort.flatMap { s in rowSorts.first { $0.0 == s }?.1.lowercased() }].compactMap { $0 }.joined(separator: " · ")
    }
    var body: some View {
        let size = model.posterSize * (rowSizes.first { $0.0 == (opt.size ?? "m") }?.2 ?? 1)
        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Text(row.title).font(.title3.bold()).accessibilityAddTraits(.isHeader)
                Text(says).foregroundStyle(.secondary).lineLimit(1)
                Spacer()
                change
            }.padding(.horizontal)
            ScrollView(.horizontal) {
                LazyHStack(alignment: .top, spacing: 14) {
                    ForEach(Array(cards.enumerated()), id: \.offset) { i, c in
                        Poster(card: c, inContinue: continuing, upNext: row.title == "Up next").frame(width: size).onAppear { if i >= cards.count - 8 { more() } }
                    }
                    // The rest of the row, not loaded yet, so the scroll bar is right.
                    if total > cards.count { Color.clear.frame(width: CGFloat(total - cards.count) * (size + 14), height: 1).onAppear { more() } }
                }.padding(.horizontal)
            }.scrollIndicators(.automatic)
        }
        .onAppear { cards = row.cards; total = row.total ?? row.cards.count }
        .onChange(of: row.cards) { cards = row.cards; total = row.total ?? row.cards.count }
    }
    private func more() {
        guard !loading, cards.count < total else { return }
        loading = true
        Task {
            for w in [1.0, 3, 8, 20, 40, 60] {
                let at = cards.count
                if let d: Cards = try? await model.get("home/row", ["title": row.title, "offset": String(at)]) {
                    if at == cards.count { cards += d.cards; total = d.cards.isEmpty ? cards.count : d.total ?? total }
                    break
                }
                try? await Task.sleep(for: .seconds(w))
            }
            loading = false
        }
    }
    private func apply(_ change: (inout RowOpt) -> Void) {
        var o = opt
        change(&o)
        struct Ask: Encodable { var title: String; var size, sort, genre, decade, library: String?; var desc, unwatched: Bool? }
        struct Answer: Decodable { var prefs: JSON; var row: Row? }
        let ask = Ask(title: row.title, size: o.size, sort: o.sort, genre: o.genre, decade: o.decade, library: o.library, desc: o.desc, unwatched: o.unwatched)
        Task { await model.attempt { let r: Answer = try await model.post("home/row", ask); model.me?.prefs = r.prefs; cards = r.row?.cards ?? []; total = r.row?.total ?? 0 } }
    }
    private func pick(_ v: String?) -> String? { v?.isEmpty == false ? v : nil }
    private var change: some View {
        Menu {
            Picker("Poster size", selection: Binding(get: { opt.size ?? "m" }, set: { v in apply { $0.size = v == "m" ? nil : v } })) { ForEach(rowSizes, id: \.0) { Text($0.1).tag($0.0) } }
            Toggle("Not watched yet", isOn: Binding(get: { opt.unwatched == true }, set: { v in apply { $0.unwatched = v ? true : nil } }))
            Picker("Genre", selection: Binding(get: { opt.genre ?? "" }, set: { v in apply { $0.genre = pick(v) } })) { Text("Any genre").tag(""); ForEach(genres, id: \.self) { Text($0).tag($0) } }
            Picker("Decade", selection: Binding(get: { opt.decade ?? "" }, set: { v in apply { $0.decade = pick(v) } })) { Text("Any decade").tag(""); ForEach(Array(stride(from: 2020, through: 1900, by: -10)), id: \.self) { Text("\($0)s").tag(String($0)) } }
            Picker("Library", selection: Binding(get: { opt.library ?? "" }, set: { v in apply { $0.library = pick(v) } })) { Text("Any library").tag(""); ForEach((model.me?.sections ?? []).filter { $0.type != "photo" }) { Text($0.title).tag($0.id) } }
            Picker("Sorted by", selection: Binding(get: { opt.sort ?? "" }, set: { v in apply { $0.sort = pick(v) } })) { ForEach(rowSorts, id: \.0) { Text($0.1).tag($0.0) } }
            Toggle("Reverse the order", isOn: Binding(get: { opt.desc == true }, set: { v in apply { $0.desc = v ? true : nil } }))
            Divider()
            Button("Put this row back as it was") { apply { $0 = RowOpt() } }
            Button("Hide this row") {
                var h = model.prefs["home"] ?? .object([:])
                h["hidden"] = .of((h["hidden"]?.read([String].self) ?? []) + [row.title])
                model.keep("home", h)
                model.notice = "“\(row.title)” is hidden. Bring it back in Settings, under Home rows."
            }
        } label: { Label("Change", systemImage: "slider.horizontal.3") }
        .menuStyle(.borderlessButton).fixedSize().help("Poster size, filters and sorting for this row")
        .task { if genreCache == nil, let g: [String] = try? await model.get("home/genres") { genreCache = g }; genres = genreCache ?? [] }
    }
}

/// The menu while it's being arranged: an entry moves inside its own group (drag it, a line
/// shows where it lands), is renamed in place, or is hidden.
struct SideEditor: View {
    @Environment(Model.self) private var model
    @AppStorage("sideNarrow") private var sideNarrow = false
    let done: () -> Void
    var body: some View {
        let side = model.side, all = model.allPlaces, lay = model.sideMenu(of: all), hidden = side.hidden ?? []
        let by = Dictionary(all.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
        let parts = ([("At the top", lay.top)] + lay.groups.map { ($0.title, $0.items) }).filter { !$0.1.isEmpty }
        List {
            ForEach(parts, id: \.0) { title, ids in
                Section(LocalizedStringKey(title)) {
                    ForEach(ids.compactMap { by[$0] }) { p in
                        HStack(spacing: 8) {
                            Image(systemName: "line.3.horizontal").foregroundStyle(.secondary).accessibilityHidden(true)
                            if !p.icon.isEmpty { Image(systemName: p.icon).frame(width: 18).accessibilityHidden(true) }
                            TextField("Name", text: Binding(get: { p.title }, set: { v in rename(p, v) })).textFieldStyle(.plain).accessibilityLabel("Name for \(p.title)")
                            Button(p.list == nil ? "Hide" : "Remove") { remove(p) }.buttonStyle(.borderless).accessibilityLabel((p.list == nil ? "Hide " : "Remove ") + p.title)
                        }
                        // For a keyboard or a screen reader, which can't drag.
                        .accessibilityAction(named: "Move up") { if let i = ids.firstIndex(of: p.id), i > 0 { move(all, p.id, ids[i - 1], false) } }
                        .accessibilityAction(named: "Move down") { if let i = ids.firstIndex(of: p.id), i < ids.count - 1 { move(all, p.id, ids[i + 1], true) } }
                    }.onMove { from, to in
                        var next = ids
                        next.move(fromOffsets: from, toOffset: to)
                        var s = model.side; s.order = MenuGroups.reordered(model.menuEntries(all), order: s.order ?? [], owner: model.me?.owner == true, group: next); model.side = s
                    }
                }
            }
            if !lay.hidden.isEmpty {
                Section("Hidden") {
                    ForEach(lay.hidden.compactMap { by[$0] }) { p in
                        HStack { Label(p.title, systemImage: p.icon); Spacer(); Button("Show") { var s = model.side; s.hidden = hidden.filter { $0 != p.id }; model.side = s }.buttonStyle(.borderless).accessibilityLabel("Show " + p.title) }
                    }
                }
            }
        }
        .safeAreaInset(edge: .bottom) {
            VStack(alignment: .leading, spacing: 8) {
                Text("Drag an entry to move it inside its group. Settings always stays at the bottom.").font(.caption).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                HStack {
                    Toggle("Icons only", isOn: $sideNarrow)
                    Button("Reset") { model.side = SideOrder(); sideNarrow = false }.help("Back to the way it came: your order, hidden entries, pins and names go")
                }
                Button("Done", action: done).keyboardShortcut(.defaultAction)
            }.padding(10)
        }
    }
    private func move(_ all: [Model.Place], _ id: String, _ target: String, _ after: Bool) {
        guard let o = MenuGroups.moved(model.menuEntries(all), order: model.side.order ?? [], owner: model.me?.owner == true, id: id, target: target, after: after) else { return }
        var s = model.side; s.order = o; model.side = s
    }
    private func rename(_ p: Model.Place, _ v: String) { var s = model.side; var n = s.names ?? [:]; n[p.id] = v; s.names = n; model.side = s }
    private func remove(_ p: Model.Place) {
        var s = model.side
        if p.list != nil { s.pins = (s.pins ?? []).filter { $0.id != p.id } } else { s.hidden = (s.hidden ?? []) + [p.id] }
        model.side = s
    }
}
