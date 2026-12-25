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
    /// Every row the server sends for Home, so this one can be moved among them.
    var titles: [String] = []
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
    private func move(_ by: Int) {
        if let o = HomeOrder.moved(titles, order: model.homeOrder, past: model.homeHidden, title: row.title, by: by) { model.keepHome(order: o) }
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
            Button("Move this row up", systemImage: "arrow.up") { move(-1) }.disabled(!HomeOrder.canMove(titles, order: model.homeOrder, past: model.homeHidden, title: row.title, by: -1))
            Button("Move this row down", systemImage: "arrow.down") { move(1) }.disabled(!HomeOrder.canMove(titles, order: model.homeOrder, past: model.homeHidden, title: row.title, by: 1))
            Divider()
            Button("Put this row back as it was") { apply { $0 = RowOpt() } }
            Button("Hide this row") {
                model.keepHome(hidden: HomeOrder.hiding(model.homeHidden, title: row.title, hide: true))
                model.notice = "“\(row.title)” is hidden. Bring it back in Settings, under Home rows."
            }
        } label: { Label("Change", systemImage: "slider.horizontal.3") }
        .menuStyle(.borderlessButton).fixedSize().help("Poster size, filters and sorting for this row, and where it sits on Home")
        .task { if genreCache == nil, let g: [String] = try? await model.get("home/genres") { genreCache = g }; genres = genreCache ?? [] }
    }
}

/// The menu while it's being arranged. An entry goes anywhere: drag it inside its group, carry it up and down and
/// on into the next group with the arrows, or send it to any group from its ⋯ menu. A group's own arrows move the
/// whole group. Home and Search stay at the top and Settings at the bottom.
/// The way out is never in the scrolling list: a Done bar is pinned over it, Escape and Return leave, and the
/// sidebar's own foot (App.swift) shows a second Done while this is open.
struct SideEditor: View {
    @Environment(Model.self) private var model
    @AppStorage("sideNarrow") private var sideNarrow = false
    let done: () -> Void
    var body: some View {
        let side = model.side, all = model.allPlaces, lay = model.sideMenu(of: all), hidden = side.hidden ?? []
        let by = Dictionary(all.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
        let shown = lay.groups.map(\.id)
        let parts = ([("", "At the top", lay.top)] + lay.groups.map { ($0.id, $0.title, $0.items) }).filter { !$0.2.isEmpty }
        List {
            ForEach(parts, id: \.0) { gid, title, ids in
                let at = shown.firstIndex(of: gid)
                // Past the edge of its group an entry goes on into the next one.
                let before = at.flatMap { $0 > 0 ? lay.groups[$0 - 1].items.last : nil }, next = at.flatMap { $0 < shown.count - 1 ? lay.groups[$0 + 1].items.first : nil }
                Section {
                    ForEach(ids.compactMap { by[$0] }) { p in
                        let i = ids.firstIndex(of: p.id) ?? 0
                        let up: (String, Bool)? = i > 0 ? (ids[i - 1], false) : before.map { ($0, true) }
                        let down: (String, Bool)? = i < ids.count - 1 ? (ids[i + 1], true) : next.map { ($0, false) }
                        HStack(spacing: 6) {
                            Image(systemName: "line.3.horizontal").foregroundStyle(.secondary).accessibilityHidden(true)
                            if !p.icon.isEmpty { Image(systemName: p.icon).frame(width: 18).accessibilityHidden(true) }
                            TextField("Name", text: Binding(get: { p.title }, set: { v in rename(p, v) })).textFieldStyle(.plain).accessibilityLabel("Name for \(p.title)")
                            Button { if let up { move(all, p.id, up.0, up.1) } } label: { Image(systemName: "chevron.up") }.buttonStyle(.borderless).disabled(up == nil).help("Move up").accessibilityLabel("Move \(p.title) up")
                            Button { if let down { move(all, p.id, down.0, down.1) } } label: { Image(systemName: "chevron.down") }.buttonStyle(.borderless).disabled(down == nil).help("Move down").accessibilityLabel("Move \(p.title) down")
                            Menu {
                                Button(p.list == nil ? "Hide" : "Remove") { remove(p) }
                                if !gid.isEmpty {
                                    Divider()
                                    ForEach(lay.every.filter { $0.id != gid }) { g in Button("Move to \(g.title)") { send(all, p.id, g.id) } }
                                }
                            } label: { Image(systemName: "ellipsis") }.menuStyle(.borderlessButton).menuIndicator(.hidden).fixedSize().help("Hide it, or move it to another group").accessibilityLabel("More for \(p.title): hide it or move it to another group")
                        }
                    }.onMove { from, to in
                        var next = ids
                        next.move(fromOffsets: from, toOffset: to)
                        var s = model.side; s.order = MenuGroups.reordered(model.menuEntries(all), order: s.order ?? [], into: s.into ?? [:], groups: s.groups ?? [], owner: model.me?.owner == true, group: next); model.side = s
                    }
                } header: {
                    HStack(spacing: 6) {
                        Text(LocalizedStringKey(title))
                        Spacer()
                        if let at {
                            Button { moveGroup(gid, shown[at - 1], false) } label: { Image(systemName: "chevron.up") }.buttonStyle(.borderless).disabled(at == 0).help("Move the whole group up").accessibilityLabel("Move the group \(title) up")
                            Button { moveGroup(gid, shown[at + 1], true) } label: { Image(systemName: "chevron.down") }.buttonStyle(.borderless).disabled(at >= shown.count - 1).help("Move the whole group down").accessibilityLabel("Move the group \(title) down")
                        }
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
            Section {
                Text("Use the arrows to move an entry anywhere, also into the next group, or drag it inside its group. ⋯ sends it to another group or hides it. The arrows beside a group’s name move the whole group. Settings always stays at the bottom.").font(.caption).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                Toggle("Icons only", isOn: $sideNarrow)
                Button("Reset") { model.side = SideOrder(); sideNarrow = false }.help("Back to the way it came: your order, groups, hidden entries, pins and names go")
            }
        }
        // Pinned over the list: it is there however far the list is scrolled and however short the window is.
        .safeAreaInset(edge: .top, spacing: 0) {
            HStack {
                Text("Editing the menu").font(.headline).lineLimit(1)
                Spacer()
                Button("Done", action: done).keyboardShortcut(.defaultAction).buttonStyle(.borderedProminent).help("Stop editing the menu (Return or Escape)")
            }.padding(10).background(.bar)
        }
        .onExitCommand(perform: done)
    }
    private func keep(_ v: MenuGroups.Saved?) { guard let v else { return }; var s = model.side; s.order = v.order; s.into = v.into.isEmpty ? nil : v.into; model.side = s }
    private func move(_ all: [Model.Place], _ id: String, _ target: String, _ after: Bool) {
        keep(MenuGroups.placed(model.menuEntries(all), order: model.side.order ?? [], into: model.side.into ?? [:], groups: model.side.groups ?? [], owner: model.me?.owner == true, id: id, target: target, after: after))
    }
    private func send(_ all: [Model.Place], _ id: String, _ group: String) {
        keep(MenuGroups.sent(model.menuEntries(all), order: model.side.order ?? [], into: model.side.into ?? [:], groups: model.side.groups ?? [], owner: model.me?.owner == true, id: id, group: group))
    }
    private func moveGroup(_ g: String, _ target: String, _ after: Bool) {
        guard let o = MenuGroups.groupMoved(model.side.groups ?? [], group: g, target: target, after: after) else { return }
        var s = model.side; s.groups = o; model.side = s
    }
    private func rename(_ p: Model.Place, _ v: String) { var s = model.side; var n = s.names ?? [:]; n[p.id] = v; s.names = n; model.side = s }
    private func remove(_ p: Model.Place) {
        var s = model.side
        if p.list != nil { s.pins = (s.pins ?? []).filter { $0.id != p.id } } else { s.hidden = (s.hidden ?? []) + [p.id] }
        model.side = s
    }
}
