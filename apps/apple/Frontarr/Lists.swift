import SwiftUI

struct Edit: Encodable {
    struct Spot: Encodable { var key: String; var nth: Int }
    var op: String
    var name: String?
    var keys: [String]?
    var item, next: Spot?
    var after: Bool?
    var on: Bool?
    var at: String?
    var once: Bool? // titles already in the list are skipped, and counted
}
struct NewList: Encodable { var name, kind: String; var keys: [String]; var plex: Bool; var `where` = "" }
struct SaveSmart: Encodable { var id: Int; var name, kind: String; var plex: Bool; var rules: Smart }

struct ListsView: View {
    @Environment(Model.self) private var model
    let kind: String
    @Environment(\.play) private var play
    @State private var find = ""
    @State private var section = ""
    @State private var making = false
    @State private var smart: Smart?
    /// Everything in one section, list after list.
    func start(_ group: String, shuffled: Bool) {
        Task { await model.attempt { let c: [Card] = try await model.get("lists/play", ["kind": kind, "group": group]); play.all(shuffled ? c.shuffled() : c, model) } }
    }
    var body: some View {
        Loading(id: kind, remember: "lists") { try await model.get("lists") as [ListInfo] } show: { all in
            let l = all.filter { $0.kind == kind && (find.isEmpty || $0.name.localizedCaseInsensitiveContains(find)) }
            if kind == "watchlist", !all.filter({ $0.kind == kind }).isEmpty { Watchlists(all: all.filter { $0.kind == kind }) }
            else if l.isEmpty { ContentUnavailableView(find.isEmpty ? "Nothing here yet" : "No list with that name", systemImage: "list.bullet", description: find.isEmpty ? Text("Lists from Plex arrive after your libraries are copied. You can also make one with New.") : nil) }
            let names = all.filter { $0.kind == kind }.reduce(into: [String]()) { n, x in if let g = x.group, !n.contains(g) { n.append(g) } }
            List {
                if names.count > 1 {
                    Picker("Section", selection: $section) { Text("All").tag(""); ForEach(names, id: \.self) { Text($0).tag($0) } }.pickerStyle(.segmented).labelsHidden()
                }
                ForEach(names.filter { section.isEmpty || !names.contains(section) || $0 == section }, id: \.self) { g in
                    let part = l.filter { $0.group == g }
                    if !part.isEmpty {
                        Section {
                            ForEach(part) { x in NavigationLink(value: x) { HStack(spacing: 14) { Picture(path: x.cards?.first?.picture, ratio: 1).frame(width: 46); VStack(alignment: .leading) { Text(x.name); Text(count(x.count ?? 0, "title") + x.whereNote).font(.caption).foregroundStyle(.secondary) } } } }
                        } header: {
                            HStack {
                                Text("\(g) (\(part.count))").font(.headline)
                                Spacer()
                                if g != "Empty" && g != "Photos" {
                                    Button("Play all") { start(g, shuffled: false) }.mainButton().accessibilityLabel("Play all \(g)")
                                    Button("Shuffle") { start(g, shuffled: true) }.buttonStyle(.bordered).accessibilityLabel("Shuffle \(g)")
                                }
                            }.controlSize(.small).textCase(nil).padding(.vertical, 4)
                        }
                    }
                }
            }
        }
        .searchable(text: $find, prompt: "Find a list")
        .toolbar {
            if kind != "watchlist" {
                ToolbarItem { Menu("New", systemImage: "plus") {
                    if kind != "collection" { Button("Playlist") { making = true } } else { Button("Collection") { making = true } }
                    Button(kind == "collection" ? "Smart collection" : "Smart playlist") { smart = Smart(rules: [Rule(field: "watched", op: "is", value: "no")]) }
                } }
            }
        }
        .sheet(isPresented: $making) { NewListView(kind: kind == "collection" ? "collection" : "fixed") }
        .sheet(item: $smart) { SmartEditor(s: $0, kind: kind == "collection" ? "collection" : "smart") }
    }
}
extension Smart: Identifiable { var id: Int { hashValue } }

struct PlexChoice: View {
    @Binding var plex: Bool
    var changing = false
    var body: some View { Picker("Where to keep it", selection: $plex) { Text(changing ? "Change it on Plex too" : "On Plex, for every Plex app").tag(true); Text(changing ? "Change it only in Frontarr" : "Only in Frontarr").tag(false) } }
}

/// Plex's watchlist, and BackTrackarr's when it is connected.
struct Watchlists: View {
    let all: [ListInfo]
    @State private var pick: Int?
    var body: some View {
        let ws = all.sorted { ($0.inBT ? 1 : 0) < ($1.inBT ? 1 : 0) }
        let now = ws.first { $0.id == pick } ?? ws[0]
        VStack(spacing: 0) {
            if ws.count > 1 {
                Picker("Watchlist", selection: Binding(get: { now.id }, set: { pick = $0 })) { ForEach(ws) { Text($0.inBT ? "BackTrackarr" : "Plex").tag($0.id) } }
                    .pickerStyle(.segmented).labelsHidden().frame(maxWidth: 320).padding(.top, 8)
            }
            ListView(id: now.id, name: now.name).id(now.id)
        }
    }
}

struct ListView: View {
    @Environment(Model.self) private var model
    @Environment(\.play) private var play
    @Environment(\.dismiss) private var dismiss
    let id: Int
    let name: String
    @State private var page: ListPage?
    @State private var whole = Whole<Card>()
    @State private var shape: CGFloat = 2 / 3
    @State private var arranging = false
    @State private var adding = false
    @State private var editing: ListInfo?
    @State private var renaming = false
    @State private var newName = ""
    @State private var deleting = false
    @State private var busy = false
    @State private var lastOut: Card?
    @State private var stopMirror = false
    @State private var inSight: Set<Int> = []
    @State private var newest = 0
    @State private var looking: Task<Void, Never>?
    @State private var pick = Picking()
    var body: some View {
        Loading(id: id) { if whole.start == nil { whole.start = start }; try await whole.load(); return page } show: { first in
            if let first {
            let p = page ?? first, l = p.list, rulesList = l.rules != nil, plain = !l.isSmart && (l.kind != "watchlist" || l.inBT)
            Group {
                if arranging { rows(p, ordered: !l.inBT, smart: rulesList) }
                else { WholeScroll(whole: whole, look: .tiles(model.posterSize, ratio: shape)) { i, c in PickPoster(card: c, place: i, whole: whole, pick: pick) } top: { VStack(alignment: .leading, spacing: 8) {
                    if let n = l.note, !n.isEmpty { Text(n).font(.footnote).foregroundStyle(.secondary) }
                    Text(count(p.total, "title") + l.whereNote + (l.inBT ? ". Rename or delete it in BackTrackarr." : "")).foregroundStyle(.secondary)
                    if let c = p.counts, (c["watched"] ?? 0) + (c["out"] ?? 0) > 0 { Text(["\(c["shown"] ?? 0) shown", (c["watched"] ?? 0) > 0 ? "\(c["watched"]!) watched and hidden" : "", (c["out"] ?? 0) > 0 ? "\(c["out"]!) left out" : ""].filter { !$0.isEmpty }.joined(separator: " · ")).foregroundStyle(.secondary) }
                    if p.end == true { HStack { Text("You’ve reached the end of this list."); Button("Start over") { run(Edit(op: "startover")) }.mainButton() } }
                    if let c = lastOut { HStack { Text("Left out “\(c.title)”."); Button("Undo") { lastOut = nil; run(Edit(op: "back", item: .init(key: c.key, nth: 0))) } } }
                    if let m = p.mirror {
                        if m.gone == true { HStack { Text("The copy of this playlist on Plex was deleted in Plex."); Button("Make it again") { run(Edit(op: "remake")) }; Button("Stop keeping it on Plex") { run(Edit(op: "mirror", on: false)) } } }
                        else if m.on != true { HStack { Text("Only in Frontarr.").foregroundStyle(.secondary); Button("Keep it on Plex too") { run(Edit(op: "mirror", on: true)) } } }
                        else { HStack { Text(m.made == true ? "Kept on Plex by Frontarr as “\(l.name) (Frontarr)”" + (m.at.map { ", updated " + Date(timeIntervalSince1970: $0).formatted(date: .abbreviated, time: .shortened) } ?? "") + ". Other Plex apps play it in this order." : "Going on Plex in a moment.").foregroundStyle(.secondary); Button("Stop keeping it on Plex") { stopMirror = true } } }
                        if let n = m.note, !n.isEmpty { Text(n).font(.footnote).foregroundStyle(.secondary) }
                    }
                    if let c = p.at ?? p.cards.first(where: { $0.key == p.place }) { Text("You were at “\(c.type == "episode" ? c.heading + " · " + c.detail : c.title)”.").foregroundStyle(.secondary) }
                }.frame(maxWidth: .infinity, alignment: .leading).padding(.horizontal)
                } bottom: {
                    if let out = p.out, !out.isEmpty {
                        VStack(alignment: .leading) {
                            Text("Left out").font(.title3.bold())
                            ForEach(out) { c in HStack { Text(c.spoken); Spacer(); Button("Bring back") { run(Edit(op: "back", item: .init(key: c.key, nth: 0))) } } }
                        }.padding(.horizontal).padding(.bottom)
                    }
                }.selecting(pick, whole) }
            }
            .toolbar {
                ToolbarItemGroup {
                    if let n = p.next, ["movie", "episode"].contains(n.type) { Button((n.offset ?? 0 > 0 ? "Resume " : p.place?.isEmpty == false ? "Carry on: " : "Play ") + (n.type == "episode" ? n.heading + " · " + n.detail : n.heading), systemImage: "play.fill") { play.card(n, from: id) }.help("Carries on from where you are in this list") }
                    Button("Play all", systemImage: "list.bullet") { playAll(false) }
                    Button("Shuffle", systemImage: "shuffle") { playAll(true) }
                    if rulesList { Toggle("Only unwatched", systemImage: "eye.slash", isOn: Binding(get: { l.rules?.unwatched == true }, set: { run(Edit(op: "unwatched", on: $0)) })).help("Watched titles leave the list and come back to the same place when marked unwatched") }
                    if plain || rulesList && p.total > 0 { Button(arranging ? "Done" : rulesList ? "Arrange or leave out" : "Edit", systemImage: arranging ? "checkmark" : "pencil") { pick.stop(); arranging.toggle() } }
                    if !arranging { SelectButton(pick: pick).disabled(whole.total == 0 && !pick.on) }
                    // The rest is under More, in the same order as the web and Android.
                    let home = p.home == true
                    let pinID = "pin:list:\(id)", pinned = (model.side.pins ?? []).contains { $0.id == pinID }
                    Menu("More", systemImage: "ellipsis.circle") {
                        if p.end != true && (p.place?.isEmpty == false || p.again == true) { Button("Start over", systemImage: "backward.end") { run(Edit(op: "startover")) }.help("Play from the beginning of this list") }
                        if l.rules != nil { Button("Edit rules", systemImage: "line.3.horizontal.decrease.circle") { editing = l } }
                        Button(home ? "Take off Home" : "Show on Home", systemImage: home ? "house.fill" : "house") { Task { if await model.showOnHome(id, l.name, !home) { page?.home = !home } } }
                        Button(pinned ? "Unpin from menu" : "Pin to menu", systemImage: pinned ? "pin.slash" : "pin") {
                            var s = model.side
                            s.pins = pinned ? (s.pins ?? []).filter { $0.id != pinID } : (s.pins ?? []) + [SidePin(id: pinID, href: "#/list/\(id)", title: l.name, icon: l.kind == "collection" ? "stack" : l.rules != nil ? "smart" : "list")]
                            model.side = s
                            model.notice = pinned ? "“\(l.name)” is off the menu." : "“\(l.name)” is in the menu, under Playlists."
                        }
                        if l.kind != "watchlist" && !l.inBT {
                            Divider()
                            Button("Rename") { newName = l.name; renaming = true }
                            Button(l.source == "own" ? "Delete" : "Delete from Plex", role: .destructive) { deleting = true }
                        }
                    }
                }
            }
            .alert("Rename", isPresented: $renaming) { TextField("Name", text: $newName); Button("Save") { run(Edit(op: "rename", name: newName)) }; Button("Cancel", role: .cancel) {} }
            .confirmationDialog("Delete “\(l.name)”?", isPresented: $deleting, titleVisibility: .visible) { Button("Delete", role: .destructive) { Task { if await model.attempt({ try await model.tell("list/\(id)/edit", Edit(op: "delete")) }) { model.changes += 1; dismiss() } } } } message: { Text((l.source == "own" ? "" : "It disappears from every Plex app. ") + "This can’t be undone. The titles stay in your library.") }
            .confirmationDialog("Stop keeping “\(l.name)” on Plex?", isPresented: $stopMirror, titleVisibility: .visible) { Button("Stop", role: .destructive) { run(Edit(op: "mirror", on: false)) } } message: { Text("The copy on Plex is deleted; the playlist stays here.") }
            .sheet(item: $editing) { SmartEditor(s: $0.rules ?? Smart(), kind: $0.kind, list: $0) }
            .sheet(isPresented: $adding) { Sheet(title: "Add titles") { Finder { c in run(Edit(op: "add", keys: [c.key])); model.notice = "Added \(c.title)." } } }
            }
        }.navigationTitle(page?.list.name ?? name)
    }
    private func start() async throws -> Whole<Card>.Start {
        let p: ListPage = try await model.get("list/\(id)", ["whole": "1"])
        page = p; shape = p.cards.shape
        return Whole<Card>.begin(model, view: p.view, total: p.view == nil ? p.cards.count : p.total, p.cards, "list/\(id)", [:], 100)
    }
    /// The page holds only what is on screen, so what plays is asked for: whole series and seasons as their episodes.
    private func playAll(_ shuffled: Bool) {
        Task { await model.attempt { let p: ListPage = try await model.get("list/\(id)"), l = p.queue ?? p.cards; play.all(shuffled ? l.shuffled() : l, model) } }
    }
    /// How the server knows the title at a place: a list can hold one more than once.
    private func spot(_ i: Int) async throws -> Edit.Spot {
        guard let c = await whole.sure(i) else { throw Failure("That title didn’t load. Try again in a moment.") }
        return .init(key: c.key, nth: c.nth ?? whole.all.map { $0[..<i].filter { $0.key == c.key }.count } ?? 0)
    }
    private func shift(_ from: Int, _ next: Int, after: Bool) {
        guard whole.total > max(from, next), min(from, next) >= 0 else { return }
        run { let e = Edit(op: "move", item: try await spot(from), next: try await spot(next), after: after); whole.move(from, to: after ? (from < next ? next : next + 1) : (from < next ? next - 1 : next)); return e }
    }
    func rows(_ p: ListPage, ordered: Bool, smart: Bool = false) -> some View {
        List {
            if smart {
                Text("Drag titles to move them. A whole series moves as one. Moving makes this your own order.").foregroundStyle(.secondary)
                Picker("New titles go", selection: Binding(get: { p.list.rules?.newAt ?? "" }, set: { run(Edit(op: "newAt", at: $0)) })) { Text("At the end").tag(""); Text("At the start").tag("start"); Text("Next to their series").tag("series") }
            } else { Button("Add titles", systemImage: "plus") { adding = true } }
            ForEach(0..<whole.total, id: \.self) { i in
                Group {
                    if let c = whole[i] {
                        HStack { Text(c.type == "episode" ? "\(c.heading) · \(c.detail)" : c.title).lineLimit(1).help(c.title); Spacer()
                            if smart { Button("Leave out") { lastOut = c; run { Edit(op: "out", item: try await spot(i)) } }.buttonStyle(.borderless).accessibilityLabel("Leave \(c.title) out of this playlist") }
                            else { Button("Remove \(c.title)", systemImage: "minus.circle") { run { Edit(op: "remove", item: try await spot(i)) } }.labelStyle(.iconOnly).buttonStyle(.borderless) } }
                            .accessibilityAction(named: "Move up") { shift(i, i - 1, after: false) }
                            .accessibilityAction(named: "Move down") { shift(i, i + 1, after: true) }
                    } else { Text("Loading…").foregroundStyle(.secondary).frame(maxWidth: .infinity, alignment: .leading) }
                }
                .frame(height: 24)
                .onAppear { inSight.insert(i); newest = i; look() }.onDisappear { inSight.remove(i); look() }
            }
            .onMove { from, to in
                guard let i = from.first, to != i, to != i + 1 else { return }
                if to >= whole.total { shift(i, whole.total - 1, after: true) } else { shift(i, to, after: false) }
            }.moveDisabled(!ordered)
        }.disabled(busy)
    }
    /// While arranging, the rows on screen say what is needed.
    private func look() {
        guard looking == nil else { return }
        looking = Task { try? await Task.sleep(for: .milliseconds(60)); looking = nil
            // A row the table hasn't let go of yet, far from the others, doesn't count.
            let near = inSight.filter { abs($0 - newest) < 150 }
            if let a = near.min(), let b = near.max() { whole.want(a..<b + 1) }
        }
    }
    private func run(_ e: Edit) { run { e } }
    private func run(_ make: @escaping () async throws -> Edit) {
        busy = true
        Task {
            var op = ""
            await model.attempt { let e = try await make(); op = e.op; try await model.tell("list/\(id)/edit", e) }
            // The server's own order again, also when it said no.
            try? await whole.load()
            busy = false
            if op == "rename" { model.changes += 1 }
        }
    }
}

struct Finder: View {
    @Environment(Model.self) private var model
    let pick: (Card) -> Void
    @State private var text = ""
    @State private var whole = Whole<Card>()
    var body: some View {
        VStack(spacing: 0) {
            TextField("Search your library", text: $text).autocorrectionDisabled().textFieldStyle(.roundedBorder).padding()
            WholeScroll(whole: whole, look: .rows(44)) { _, c in
                Button { pick(c) } label: { HStack { VStack(alignment: .leading) { Text(c.title).lineLimit(1); Text([c.type.capitalized, c.show ?? "", c.year.flatMap { $0 > 0 ? String($0) : nil } ?? ""].filter { !$0.isEmpty }.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary).lineLimit(1) }; Spacer(); Image(systemName: "plus.circle") }.frame(maxHeight: .infinity).contentShape(.rect) }.buttonStyle(.plain).accessibilityLabel("Add \(c.spoken)")
            } top: { WholeProblem(text: whole.problem) }
        }
        .task(id: text) {
            let q = text.trimmingCharacters(in: .whitespaces)
            guard !q.isEmpty else { whole.start = nil; whole.set([]); return }
            try? await Task.sleep(for: .milliseconds(250))
            guard !Task.isCancelled else { return }
            whole.ask(model, "search", ["q": q])
            await whole.keepLoading(model)
            if !Task.isCancelled { whole.jump(to: 0) }
        }
    }
}

struct NewListView: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    let kind: String
    @State private var name = ""
    @State private var plex = true
    @State private var inBT = false
    @State private var picked: [Card] = []
    @State private var adding = false
    @State private var busy = false
    var body: some View {
        Sheet(title: kind == "collection" ? "New collection" : "New playlist", close: "Cancel") {
            Form {
                TextField("Name", text: $name)
                if !inBT { PlexChoice(plex: $plex) }
                if kind == "collection" && model.me?.owner == true && model.me?.backtrackarr == true {
                    Toggle("Keep it in BackTrackarr (movies and shows)", isOn: $inBT)
                }
                Section(kind == "collection" ? "A collection on Plex holds one kind of title from one library." : "A show or album adds all its episodes or tracks.") {
                    ForEach(Array(picked.enumerated()), id: \.offset) { Text($0.element.spoken) }.onMove { picked.move(fromOffsets: $0, toOffset: $1) }.onDelete { picked.remove(atOffsets: $0) }
                    Button("Add titles", systemImage: "plus") { adding = true }
                }
            }.formStyle(.grouped)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Save") { save() }.disabled(busy || name.trimmingCharacters(in: .whitespaces).isEmpty) } }
            .sheet(isPresented: $adding) { Sheet(title: "Add titles") { Finder { picked.append($0); adding = false } } }
        }
    }
    func save() {
        busy = true
        Task { if await model.attempt({ try await model.tell("lists/new", NewList(name: name, kind: kind, keys: picked.map(\.key), plex: plex && !inBT, where: inBT ? "backtrackarr" : "")) }) { model.changes += 1; dismiss() }; busy = false }
    }
}

/// Puts one title, or all the ticked ones, into a list, each only if it isn't there yet.
struct AddToList: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    let titles: [Chosen]
    private let heading: String
    init(card: Card) { titles = [Chosen(key: card.key, type: card.type)]; heading = "Add “\(card.title)” to a list" }
    init(titles: [Chosen]) { self.titles = titles; heading = titles.count == 1 ? String(localized: "Add 1 title to a list") : String(localized: "Add \(titles.count) titles to a list") }
    @State private var name = ""
    @State private var kind = "fixed"
    @State private var plex = true
    @State private var find = ""
    @State private var problem = ""
    @State private var busy = false
    private struct Answer: Decodable { var id, added, already: Int? }
    private var turns: [[String]] { Choosing.turns(titles.map(\.key)) }
    /// Each part of the titles, only those that aren't in the list yet. Trying again after a failure adds none twice.
    private func put(_ parts: some Sequence<[String]>, into id: Int) async throws -> (added: Int?, already: Int) {
        var added: Int? = 0, already = 0
        for keys in parts {
            let a: Answer = try await model.post("list/\(id)/edit", Edit(op: "add", keys: keys, once: true))
            if let n = a.added { added = added.map { $0 + n } } else { added = nil } // with no server the count isn't known
            already += a.already ?? 0
        }
        return (added, already)
    }
    private func make() async throws -> String? {
        let name = name.trimmingCharacters(in: .whitespaces), parts = turns
        let a: Answer = try await model.post("lists/new", NewList(name: name, kind: kind, keys: parts.first ?? [], plex: plex))
        var done = parts.first?.count ?? 0, why = ""
        if let id = a.id { for p in parts.dropFirst() { do { _ = try await put([p], into: id); done += p.count } catch { why = " " + error.localizedDescription; break } } }
        return titles.count == 1 ? nil : String(localized: "\(name) was made with \(done) titles.") + why
    }
    var body: some View {
        Sheet(title: heading, close: "Cancel") {
            Loading { (try await model.get("lists") as [ListInfo]).filter { !$0.isSmart && ($0.kind != "watchlist" || $0.inBT) } } show: { all in
                Form {
                    if !problem.isEmpty { Text(LocalizedStringKey(problem)).foregroundStyle(.red) }
                    Section("New list") {
                        TextField("Name", text: $name)
                        Picker("Kind", selection: $kind) { Text("Playlist").tag("fixed"); Text("Collection").tag("collection") }
                        PlexChoice(plex: $plex)
                        Button("Make it and add") { go(make) }.disabled(name.trimmingCharacters(in: .whitespaces).isEmpty)
                    }
                    Section("Your lists") {
                        TextField("Find a list", text: $find)
                        ForEach(all.filter { find.isEmpty || $0.name.localizedCaseInsensitiveContains(find) }.sorted { ($0.kind == "collection" ? 1 : 0, $0.name) < ($1.kind == "collection" ? 1 : 0, $1.name) }) { l in
                            Button { go {
                                let a = try await put(turns, into: l.id)
                                // One title that went in needs no words.
                                return titles.count == 1 && a.added != 0 ? nil : addedSaid(a.added, already: a.already, of: titles.count, to: l.name)
                            } } label: { LabeledContent(l.name, value: (l.kind == "collection" ? "Collection" : l.kind == "watchlist" ? "Watchlist" : "Playlist") + (l.source == "own" ? "" : l.inBT ? " · BackTrackarr" : " · Plex")).contentShape(.rect) }.buttonStyle(.plain)
                        }
                    }
                }.formStyle(.grouped).disabled(busy)
            }
        }
    }
    private func go(_ f: @escaping () async throws -> String?) {
        busy = true; problem = ""
        Task {
            do { let said = try await f(); if let said { model.notice = said }; model.changes += 1; dismiss() } catch { problem = error.localizedDescription }
            busy = false
        }
    }
}

struct SortPickers: View {
    @Environment(Model.self) private var model
    @Binding var s: Smart
    var body: some View {
        let sorts = (model.menu?.sorts ?? []).filter { $0.count == 2 }
        Picker("Sort by", selection: $s.sort) { ForEach(sorts, id: \.self) { Text($0[1]).tag($0[0]) } }.pickerStyle(.menu)
        Picker("Order", selection: $s.desc) { Text("Lowest first").tag(false); Text("Highest first").tag(true) }.pickerStyle(.menu)
        Picker("Then by", selection: Binding(get: { s.then ?? "" }, set: { s.then = $0.isEmpty ? nil : $0 })) { Text("Nothing").tag(""); ForEach(sorts, id: \.self) { Text($0[1]).tag($0[0]) } }.pickerStyle(.menu)
        if s.then != nil { Picker("Second order", selection: Binding(get: { s.thenDesc ?? false }, set: { s.thenDesc = $0 })) { Text("Lowest first").tag(false); Text("Highest first").tag(true) }.pickerStyle(.menu) }
    }
}

struct RulesEditor: View {
    @Binding var rules: [Rule]
    var depth = 0
    var hide: Set<UUID> = []
    /// In a films-and-TV list, a top rule can be for one kind only.
    var mixed = false
    var body: some View {
        ForEach($rules) { $r in
            if hide.contains(r.id) { EmptyView() } else if r.rules != nil {
                VStack(alignment: .leading) {
                    HStack { Picker("Match", selection: Binding(get: { r.match ?? "all" }, set: { r.match = $0 })) { Text("All of these").tag("all"); Text("Any of these").tag("any") }.labelsHidden(); Spacer(); gone(r) }
                    AnyView(RulesEditor(rules: Binding(get: { r.rules ?? [] }, set: { r.rules = $0 }), depth: depth + 1)).padding(.leading, 14)
                }
            } else { HStack(alignment: .top) { RuleRow(r: $r)
                if mixed && depth == 0 { Picker("For", selection: Binding(get: { r.kind ?? "" }, set: { r.kind = $0.isEmpty ? nil : $0 })) { Text("For every kind").tag(""); Text("For films only").tag("movie"); Text("For series only").tag("show"); Text("For seasons only").tag("season"); Text("For episodes only").tag("episode") }.labelsHidden().fixedSize().help("With All rules, other kinds aren't held to this rule. With Any rule, only this kind gets in by it.") }
                gone(r) } }
        }
        ViewThatFits(in: .horizontal) { HStack { add }; VStack(alignment: .leading) { add } }.buttonStyle(.borderless)
    }
    @ViewBuilder var add: some View {
            Button("Add a rule", systemImage: "plus") { rules.append(Rule(field: "genre", op: "is", value: "")) }
            if depth < 3 { Button("Add a group", systemImage: "plus.square.on.square") { rules.append(Rule(match: "any", rules: [Rule(field: "genre", op: "is", value: ""), Rule(field: "genre", op: "is", value: "")])) } }
    }
    func gone(_ r: Rule) -> some View { Button("Remove rule", systemImage: "minus.circle") { rules.removeAll { $0.id == r.id } }.labelStyle(.iconOnly).buttonStyle(.borderless) }
}

struct RuleRow: View {
    @Environment(Model.self) private var model
    @Binding var r: Rule
    @State private var values: [String] = []
    var kind: String { model.menu?.fields[r.field ?? ""] ?? "text" }
    var listed: Bool { ["tag", "choice", "collection"].contains(kind) }
    var body: some View {
        VStack(alignment: .leading) {
            HStack {
                Menu(((r.scope ?? "") == "show" ? "Show’s " : (r.scope ?? "") == "episode" ? "An episode’s " : "") + (model.menu?.names[r.field ?? ""] ?? "Choose")) {
                    ForEach(model.menu?.groups ?? [], id: \.name) { g in Menu(g.name) { ForEach(g.fields, id: \.self) { f in Button(model.menu?.names[f] ?? f) { r.field = f; let k = model.menu?.fields[f] ?? "text"; r.op = model.menu?.ops[k]?.first; r.value = k == "yesno" ? "yes" : "" } } } }
                }.fixedSize()
                if kind != "yesno" { Picker("How", selection: Binding(get: { r.op ?? "" }, set: { r.op = $0; if kind == "date" { r.value = "" } })) { ForEach(model.menu?.ops[kind] ?? [], id: \.self) { Text($0).tag($0) } }.labelsHidden().fixedSize() }
            }
            if kind == "yesno" { Picker("Value", selection: value) { Text("Yes").tag("yes"); Text("No").tag("no") }.pickerStyle(.segmented).labelsHidden().frame(maxWidth: 160) }
            else {
                HStack {
                    TextField("Value", text: value, prompt: Text(kind == "date" ? ((r.op ?? "").hasSuffix("in the last") ? "30 days" : "2026-01-31") : kind == "number" ? "Number" : "Value")).autocorrectionDisabled().textFieldStyle(.roundedBorder).frame(maxWidth: 320)
                    let near = values.filter { (r.value ?? "").isEmpty || $0.localizedCaseInsensitiveContains(r.value ?? "") || values.contains(r.value ?? "") }
                    if listed, !near.isEmpty { Menu("Choose", systemImage: "chevron.up.chevron.down") { ForEach(near.prefix(200), id: \.self) { v in Button(v) { r.value = v } } }.labelStyle(.iconOnly).fixedSize() }
                }
            }
        }
        .task(id: r.field) { values = listed ? (try? await model.get("smart/values", ["field": r.field ?? ""])) ?? [] : [] }
    }
    var value: Binding<String> { Binding(get: { r.value ?? "" }, set: { r.value = $0 }) }
}

/// The filters beside a library: the usual ones are one
/// click each, and anything else is a rule below them.
struct FilterPanel: View {
    @Environment(Model.self) private var model
    @Binding var s: Smart
    let library: Library
    @State private var picked: Set<UUID> = []
    @State private var values: [String: [String]] = [:]
    @State private var saving: Smart?
    var usual: [String] {
        if library.type == "artist" { return ["genre", "decade"] }
        return ["watched", "inProgress", "genre", "decade", "contentRating"] + (library.type == "movie" ? ["resolution", "audioLanguage", "watchlist"] : ["network", "seasons"])
    }
    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            ForEach(usual, id: \.self) { f in
                let name = model.menu?.names[f] ?? f
                HStack { Text(name); Spacer(); Picker(name, selection: choice(f)) { Text("Any").tag(""); ForEach(options(f), id: \.self) { Text(shown(f, $0)).tag($0) } }.labelsHidden().pickerStyle(.menu).frame(maxWidth: 170, alignment: .trailing) }
            }
            Divider()
            Text("More filters").font(.headline).accessibilityAddTraits(.isHeader)
            if s.rules.count > 1 { Picker("Show titles matching", selection: $s.match) { Text("All filters").tag("all"); Text("Any filter").tag("any") }.pickerStyle(.menu) }
            RulesEditor(rules: $s.rules, hide: picked)
            Divider()
            HStack {
                Button("Clear filters") { picked = []; s.rules = [] }.disabled(s.rules.isEmpty)
                Button("Save as a smart playlist") { var n = s; n.match = "all"; n.rules = [Rule(field: "library", op: "is", value: library.title)] + (s.rules.isEmpty ? [] : [Rule(match: s.match, rules: s.rules.filter(\.ready))]); saving = n }
            }.buttonStyle(.bordered).controlSize(.small)
        }
        .padding()
        .onAppear { for f in usual { if let r = s.rules.first(where: { $0.field == f && $0.op == "is" && ($0.scope ?? "").isEmpty && !($0.value ?? "").isEmpty }) { picked.insert(r.id) } } }
        .task {
            for f in usual where f != "decade" && model.menu?.fields[f] != "yesno" { values[f] = try? await model.get("smart/values", ["field": f, "section": library.id]) }
        }
        .sheet(item: $saving) { SmartEditor(s: $0, kind: "smart") }
    }
    func options(_ f: String) -> [String] {
        let all = model.menu?.fields[f] == "yesno" ? ["yes", "no"] : f == "decade" ? stride(from: 2020, through: 1900, by: -10).map(String.init) : values[f] ?? []
        let now = choice(f).wrappedValue
        return now.isEmpty || all.contains(now) ? all : [now] + all
    }
    func shown(_ f: String, _ v: String) -> String { model.menu?.fields[f] == "yesno" ? v.capitalized : f == "decade" ? v + "s" : f == "resolution" && Int(v) != nil ? v + "p" : f == "seasons" ? count(Int(v) ?? 0, "season") : v }
    func choice(_ f: String) -> Binding<String> {
        Binding(get: { s.rules.first { picked.contains($0.id) && $0.field == f }?.value ?? "" }, set: { v in
            var l = s.rules
            l.removeAll { picked.contains($0.id) && $0.field == f }
            if !v.isEmpty { let r = Rule(field: f, op: "is", value: v); picked.insert(r.id); l.append(r) }
            s.rules = l
        })
    }
}

struct SmartEditor: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    @State var s: Smart
    @State var kind: String
    var list: ListInfo?
    @State private var name = ""
    @State private var plex = true
    @State private var found: Cards?
    @State private var problem: String?
    @State private var busy = false
    var body: some View {
        Sheet(title: list == nil ? (kind == "collection" ? "New smart collection" : "New smart playlist") : "Edit \(list!.name)", close: "Cancel") {
            Form {
                if list == nil, let st = model.menu?.starters, !st.isEmpty {
                    Section("Start from") {
                        ScrollView(.horizontal) { HStack { ForEach(st, id: \.name) { x in Button(x.name) { s = x.rules; name = x.name } } } }
                    }
                }
                Section {
                    TextField("Name", text: $name)
                    if list == nil { Picker("Kind", selection: $kind) { Text("Smart playlist").tag("smart"); Text("Smart collection").tag("collection") } }
                    PlexChoice(plex: $plex, changing: list.map { $0.source != "own" } ?? false)
                } footer: { Text("A list is saved on Plex only if Plex finds exactly the same titles with your rules.") }
                Section("Rules") {
                    Picker("Show me", selection: Binding(get: { s.type == "mixed" ? ((s.kinds ?? []).count == 4 ? "all" : "mixed") : s.type }, set: { v in
                        if v == "mixed" || v == "all" { s.type = "mixed"; s.kinds = v == "all" ? ["movie", "show", "season", "episode"] : ["movie", "show"] } else { s.type = v; s.kinds = nil }
                    })) { Text("Films").tag("movie"); Text("TV series").tag("show"); Text("Episodes").tag("episode"); Text("Films and TV").tag("mixed"); Text("Films, series, seasons and episodes").tag("all"); Text("Films and series (older lists)").tag(""); Text("Artists").tag("artist"); Text("Albums").tag("album"); Text("Songs").tag("track") }
                    Toggle("Only unwatched: a title leaves when watched and comes back to the same place", isOn: Binding(get: { s.unwatched == true }, set: { s.unwatched = $0 ? true : nil }))
                    Picker("Matching", selection: $s.match) { Text("All rules").tag("all"); Text("Any rule").tag("any") }
                    RulesEditor(rules: $s.rules, mixed: s.type == "mixed")
                }
                Section("Order") { SortPickers(s: $s)
                    if s.sort == "own" { Picker("New titles go", selection: Binding(get: { s.newAt ?? "" }, set: { s.newAt = $0.isEmpty ? nil : $0 })) { Text("At the end").tag(""); Text("At the start").tag("start"); Text("Next to their series").tag("series") } }
                    TextField("Most titles (0 for no limit)", value: $s.limit, format: .number) }
                Section(problem ?? found.map { count($0.total ?? 0, "title") + " right now" } ?? "Fill in every rule to see what matches.") { ForEach((found?.cards ?? []).prefix(8)) { Text($0.spoken) } }
            }.formStyle(.grouped)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Save") { save() }.disabled(busy || name.trimmingCharacters(in: .whitespaces).isEmpty || !s.rules.allSatisfy(\.ready)) } }
            .onAppear { if let l = list { name = l.name; plex = false } }
            .task(id: s) {
                found = nil; problem = nil
                guard s.rules.allSatisfy(\.ready) else { return }
                try? await Task.sleep(for: .milliseconds(350))
                guard !Task.isCancelled else { return }
                do { found = try await model.post("smart/preview", s) } catch let f as Failure { problem = f.errorDescription } catch {}
            }
        }
    }
    func save() {
        busy = true
        Task { if await model.attempt({ try await model.tell("lists", SaveSmart(id: list?.id ?? 0, name: name, kind: kind, plex: plex, rules: s)) }) { model.changes += 1; dismiss() }; busy = false }
    }
}

struct SettingsView: View {
    @Environment(Model.self) private var model
    /// The sidebar's page shows everything; the Settings window shows one part in each tab.
    enum Part: CaseIterable { case all, account, look, playback, downloads, menu, notices, lock, connections, about }
    /// The nine sections, in the same order and words as on the web and Android.
    static let parts: [(Part, String, String)] = [(.account, "Account and sign-in", "person.crop.circle"), (.look, "Appearance", "paintbrush"), (.playback, "Playback", "play.circle"), (.downloads, "Downloads and offline copy", "arrow.down.circle"), (.menu, "Menu", "sidebar.left"), (.notices, "Notifications", "bell"), (.lock, "Lock and PIN", "lock"), (.connections, "Connections", "network"), (.about, "About", "info.circle")]
    /// A section's heading on the page that shows them all; a tab of the Settings window already carries the name.
    @ViewBuilder private func group(_ title: String) -> some View {
        if part == .all { Section { EmptyView() } header: { Text(LocalizedStringKey(title)).font(.title2.bold()).foregroundStyle(.primary).textCase(nil).accessibilityAddTraits(.isHeader) } }
    }
    var part = Part.all
    private func has(_ p: Part) -> Bool { part == .all || part == p }
    private struct ServerEntry: Codable, Identifiable { var id, name: String; var main, owned, added: Bool }
    private struct SetServer: Encodable { var id: String; var add: Bool }
    @State private var servers: [ServerEntry]?
    @State private var titles: [String] = []
    @State private var accounts = false
    @State private var locking = false
    /// Every row the server sends for Home, in this person's order (HomeOrder.swift).
    private var rows: [String] { HomeOrder.arranged(titles, order: model.homeOrder) }
    var body: some View {
        List {
          if has(.account) {
            group("Account and sign-in")
            Section("Account") {
                LabeledContent("Signed in as", value: model.me?.name.map(model.person) ?? "")
                LabeledContent("Plex server", value: model.me?.server ?? "")
                Button("Accounts…") { accounts = true }
                Button("Sign out", role: .destructive) { Task { await model.signOut() } }
            }
            .sheet(isPresented: $accounts) { WhoIsWatching() }
            FrontarrServers()
            Section("Plex servers") {
                if let servers { ForEach(servers) { s in LabeledContent(s.name) { if s.main { Text("Main") } else { Button(s.added ? "Remove" : "Add") { Task { await model.attempt { try await model.tell("servers", SetServer(id: s.id, add: !s.added)); self.servers = try await model.get("servers"); model.notice = s.added ? "\(s.name) was removed." : "\(s.name) was added. Its libraries appear as they’re copied." } } } } } } } else { Text("Asking Plex…").foregroundStyle(.secondary) }
            }
            KeepACopy()
          }
          if has(.look) {
            group("Appearance")
            Section("Look") {
                ThemePicker()
                OwnThemeRows()
                LabeledContent("Poster size") { Slider(value: Binding(get: { model.posterSize }, set: { model.keep("posters", .number($0.rounded())) }), in: 90...300, step: 10).frame(maxWidth: 260).accessibilityLabel("Poster size") }
                LanguagePicker()
            }
          }
          if has(.playback) {
            group("Playback")
            Section("Playing") {
                Toggle("Play the next one by itself", isOn: Binding(get: { model.prefs["autoplay"]?.flag != false }, set: { model.keep("autoplay", .bool($0)) }))
                Picker("Video quality", selection: text("quality", "")) { Text("Original").tag(""); Text("1080p").tag("1080"); Text("720p").tag("720"); Text("480p").tag("480") }
                StillWatchingPicker()
                SleepPicker()
            }
            if model.me?.owner == true { BedtimeSettings() }
          }
          if has(.downloads) {
            group("Downloads and offline copy")
            Section("Downloads") {
                Picker("Download quality", selection: Binding(get: { Downloads.shared.quality }, set: { Downloads.shared.quality = $0 })) { ForEach(Downloads.qualities, id: \.0) { Text($0.1).tag($0.0) } }
                Button("Open Downloads") { Door.shared.ask(.page("downloads")) }
            }
            PictureSettings()
          }
          if has(.menu) {
            group("Menu")
            Section("Menu") {
                Text("The menu is in groups. Move an entry anywhere, also into another group, move whole groups, hide or rename entries with Edit menu, at the bottom of the menu. It’s the same on all your devices.").foregroundStyle(.secondary)
                // What was hidden from the menu can still be opened from here, and shown again.
                let all = model.allPlaces, off = model.sideMenu(of: all).hidden.compactMap { id in all.first { $0.id == id } }
                if !off.isEmpty { Text("Hidden from the menu:").foregroundStyle(.secondary) }
                ForEach(off) { p in
                    HStack { Label(p.title, systemImage: p.icon); Spacer()
                        Button("Open") { Door.shared.ask(.page(p.id)) }.accessibilityLabel("Open " + p.title)
                        Button("Show") { var s = model.side; s.hidden = (s.hidden ?? []).filter { $0 != p.id }; model.side = s }.accessibilityLabel("Show \(p.title) in the menu") }
                }
            }
            if titles.isEmpty { Section("Home rows") { Text("Home has no rows to arrange yet.").foregroundStyle(.secondary) } }
            if !titles.isEmpty {
                Section {
                    ForEach(rows, id: \.self) { t in
                        HStack(spacing: 6) {
                            Image(systemName: "line.3.horizontal").foregroundStyle(.secondary).accessibilityHidden(true)
                            Text(t)
                            Spacer()
                            Button { move(t, -1) } label: { Image(systemName: "chevron.up") }.buttonStyle(.borderless).disabled(!HomeOrder.canMove(titles, order: model.homeOrder, title: t, by: -1)).help("Move up").accessibilityLabel("Move \(t) up")
                            Button { move(t, 1) } label: { Image(systemName: "chevron.down") }.buttonStyle(.borderless).disabled(!HomeOrder.canMove(titles, order: model.homeOrder, title: t, by: 1)).help("Move down").accessibilityLabel("Move \(t) down")
                            Toggle("Show \(t)", isOn: Binding(get: { !model.homeHidden.contains(t) }, set: { on in model.keepHome(hidden: HomeOrder.hiding(model.homeHidden, title: t, hide: !on)) })).labelsHidden()
                        }
                    }.onMove { a, b in model.keepHome(order: HomeOrder.dragged(titles, order: model.homeOrder, from: a, to: b)) }
                } header: { Text("Home rows") } footer: { Text("Use the arrows to move a row on Home, or drag it. The switch shows or hides it. A row on Home also has Move this row up and Move this row down under Change. Open any playlist or collection to add it here.") }
            }
          }
          if has(.notices) {
            group("Notifications")
            Section { Text("Frontarr tells you on this Mac about a new episode of a show you watch and a film from your watchlist that has arrived. Turn these off or on in System Settings, under Notifications.").foregroundStyle(.secondary) }
            DiscordStatus()
            if model.me?.owner == true { WebhookSettings() }
          }
          if has(.lock) {
            group("Lock and PIN")
            Section {
                Text("A PIN or password before anyone can use Frontarr as you.").foregroundStyle(.secondary)
                LabeledContent("Lock") { Button(Lock.shared.info?.on == true ? "On…" : "Off…") { locking = true } }
            }
            .sheet(isPresented: $locking) { LockSettings() }
          }
          if has(.connections) {
            group("Connections")
            Section { Text("Reads Plex again, so every screen shows how things are now. Nothing is scanned.").foregroundStyle(.secondary); FreshButton() }
            if model.me?.owner == true { Section { Text("Sonarr, Radarr, BackTrackarr and the other apps Frontarr talks to.").foregroundStyle(.secondary); Button("Open Connections") { Door.shared.ask(.page("arr")) } } }
            FrontarrAddresses()
            if model.onThisMac { Section { LabeledContent("Address for other devices", value: Self.lan.map { "\($0):8788" } ?? "Not on a network").textSelection(.enabled) } }
            if model.me?.owner == true { PlexAddresses() }
            if !model.onThisMac && model.me?.owner == true { Section { BringSetup() } }
            if model.me?.owner == true { TimeZoneSettings(); ServerBackup() }
          }
          if has(.about) {
            group("About")
            Section {
                LabeledContent("Frontarr for Mac", value: WhatsNew.version)
                LabeledContent("Frontarr at", value: model.onThisMac ? "This Mac" : model.address).textSelection(.enabled)
                WhatsNewRow()
                OpenAtLogin()
            }
          }
        }
        .task { servers = try? await model.get("servers") }
        // Asked again whenever Home changes, so a row that has just appeared is listed too.
        .task(id: "\(Live.shared.home) \(model.changes)") { if let h: Home = try? await model.get("home") { titles = h.rows.map(\.title) } }
    }
    func move(_ t: String, _ by: Int) {
        if let o = HomeOrder.moved(titles, order: model.homeOrder, title: t, by: by) { model.keepHome(order: o) }
    }
    func text(_ k: String, _ d: String) -> Binding<String> { Binding(get: { model.prefs[k]?.text ?? d }, set: { model.keep(k, .string($0)); if k == "theme" { model.keep("accent", .string("")) } }) }
    static var lan: String? {
        var first: UnsafeMutablePointer<ifaddrs>?
        guard getifaddrs(&first) == 0 else { return nil }
        defer { freeifaddrs(first) }
        for p in sequence(first: first!, next: { $0.pointee.ifa_next }) where p.pointee.ifa_addr?.pointee.sa_family == UInt8(AF_INET) && String(cString: p.pointee.ifa_name).hasPrefix("en") {
            var h = [CChar](repeating: 0, count: Int(NI_MAXHOST))
            if getnameinfo(p.pointee.ifa_addr, socklen_t(p.pointee.ifa_addr.pointee.sa_len), &h, socklen_t(h.count), nil, 0, NI_NUMERICHOST) == 0 { return String(cString: h) }
        }
        return nil
    }
}

/// Each theme drawn in its own colours; picking one changes the app at once.
struct ThemePicker: View {
    @Environment(Model.self) private var model
    @AppStorage("themesOpen") private var open = false
    var body: some View {
        DisclosureGroup(isExpanded: $open) {
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 130), spacing: 10)], spacing: 10) {
                ForEach(["Yours", "Dark", "True black", "Light"].filter { $0 != "Yours" || !model.ownThemes.isEmpty }, id: \.self) { g in
                  Section { ForEach(g == "Yours" ? model.ownThemes : model.themes.filter { $0.group == g }) { t in
                    let on = model.theme.id == t.id
                    Button {
                        model.use(t)
                    } label: {
                        HStack(spacing: 8) {
                            Circle().fill(Color(hex: t.accent.value)).frame(width: 14, height: 14)
                            Text(t.name).lineLimit(1).foregroundStyle(Color(hex: t.text.value))
                            Spacer(minLength: 0)
                            if on { Image(systemName: "checkmark").foregroundStyle(Color(hex: t.accent.value)) }
                        }
                        .padding(10).background(Color(hex: t.bg.value), in: .rect(cornerRadius: 9))
                        .overlay { RoundedRectangle(cornerRadius: 9).strokeBorder(Color(hex: on ? t.accent.value : t.line.value), lineWidth: on ? 2 : 1) }
                    }.buttonStyle(.plain).accessibilityAddTraits(on ? .isSelected : [])
                  } } header: { Text(g).font(.subheadline).foregroundStyle(.secondary).frame(maxWidth: .infinity, alignment: .leading).padding(.top, 4) }
                }
            }
        } label: {
            HStack(spacing: 8) { Text("Theme"); Spacer(); Circle().fill(Color(hex: model.theme.accent.value)).frame(width: 12, height: 12); Text(model.theme.name) }
                .contentShape(.rect).onTapGesture { open.toggle() }
        }
    }
}

/// Any JSON, carried through unchanged.
indirect enum AnyJSON: Codable {
    case s(String), n(Double), b(Bool), a([AnyJSON]), o([String: AnyJSON]), null
    init(from d: Decoder) throws {
        let c = try d.singleValueContainer()
        if c.decodeNil() { self = .null } else if let v = try? c.decode(Bool.self) { self = .b(v) } else if let v = try? c.decode(Double.self) { self = .n(v) } else if let v = try? c.decode(String.self) { self = .s(v) } else if let v = try? c.decode([AnyJSON].self) { self = .a(v) } else { self = .o(try c.decode([String: AnyJSON].self)) }
    }
    func encode(to e: Encoder) throws {
        var c = e.singleValueContainer()
        switch self { case .s(let v): try c.encode(v); case .n(let v): try c.encode(v); case .b(let v): try c.encode(v); case .a(let v): try c.encode(v); case .o(let v): try c.encode(v); case .null: try c.encodeNil() }
    }
}

/// Brings the theme, Home, download apps, webhooks and Plex addresses from the
/// server inside this Mac app to the one in use now. Held in memory only.
struct BringSetup: View {
    @Environment(Model.self) private var model
    @State private var copy: AnyJSON?
    @State private var changes: [String] = []
    @State private var note = ""
    @State private var asking = false
    struct Move: Encodable { let copy: AnyJSON; let apply: Bool }
    struct Answer: Decodable { let changes: [String]; let done: Bool }
    var body: some View {
        HStack {
            Button("Bring my setup from this Mac…") { Task { await look() } }
            Button("Put back") { Task { await undo() } }.disabled(!note.hasPrefix("Brought"))
            Text(note).foregroundStyle(.secondary)
        }
        .confirmationDialog("Bring this to \(model.address)?", isPresented: $asking) {
            Button("Bring it") { Task { await send(true) } }
        } message: { Text(changes.joined(separator: "\n") + "\n\nWhat's there now is replaced; Put back undoes it.") }
    }
    private func look() async {
        let p = Process(), out = Pipe()
        p.executableURL = Bundle.main.bundleURL.appendingPathComponent("Contents/MacOS/frontarr-server")
        p.arguments = ["export"]; p.standardOutput = out; p.standardError = Pipe()
        do { try p.run() } catch { note = "Couldn't read this Mac's setup."; return }
        let data = out.fileHandleForReading.readDataToEndOfFile(); p.waitUntilExit()
        guard p.terminationStatus == 0, let c = try? JSONDecoder().decode(AnyJSON.self, from: data) else { note = "Nothing to bring: no one has signed in to this Mac's own server."; return }
        copy = c; await send(false)
    }
    private func send(_ apply: Bool) async {
        guard let copy else { return }
        do {
            let a: Answer = try await model.post("move", Move(copy: copy, apply: apply))
            if a.changes.isEmpty { note = "Nothing to bring."; return }
            if apply { note = "Brought over."; await model.load(); model.changes += 1 } else { changes = a.changes; asking = true }
        } catch { note = error.localizedDescription }
    }
    private func undo() async {
        do { let _: [String: Bool] = try await model.post("move/undo", [String: String]()); note = "Put back."; await model.load(); model.changes += 1 } catch { note = error.localizedDescription }
    }
}

/// Everyone in the Plex Home, as in Plex: pick a person, with their PIN if they have one.
/// A person's picture, or their first letter.
struct Face: View {
    @Environment(Model.self) private var model
    var name: String
    var thumb: String?
    var size: CGFloat = 80
    var body: some View {
        AsyncImage(url: URL(string: thumb ?? "")) { $0.resizable().scaledToFill() } placeholder: {
            Text(String(model.person(name).prefix(1)).uppercased()).font(.system(size: size * 0.45, weight: .bold)).frame(maxWidth: .infinity, maxHeight: .infinity).background(.tint.opacity(0.6))
        }.frame(width: size, height: size).clipShape(Circle()).accessibilityHidden(true)
    }
}

/// Everyone to choose from: the accounts used on this device, then the rest of
/// the Plex Home. One click switches; only a Plex Home PIN has to be typed.
struct WhoGrid: View {
    @Environment(Model.self) private var model
    /// Also the people of the Plex Home who haven't used this device.
    var home = true
    /// Leaves out whoever is signed in.
    var others = false
    /// Called with true when someone else is watching now.
    var done: (Bool) -> Void
    private struct Person: Decodable { let id: Int; let uuid, title: String; let thumb: String?; let protected: Bool? }
    private struct People: Decodable { let people: [Person]; let me: Int }
    struct Who: Identifiable { var id: Int; var name: String; var thumb: String?; var on, pin: Bool; var uuid: String?; var lock = false }
    private struct ByID: Encodable { let id: Int; let pin: String }
    private struct ByUUID: Encodable { let uuid, pin: String }
    private struct Answer: Decodable { let pin: Bool?; let done: Bool? }
    @State private var list: [Who]?
    @State private var asking: Who?
    @State private var pin = ""
    @State private var note = ""
    var body: some View {
        VStack(spacing: 14) {
            if let p = asking {
                Text("PIN for \(model.person(p.name))")
                SecureField("PIN", text: $pin).frame(width: 140).onSubmit { Task { await go(p) } }
                HStack { Button("Back") { asking = nil; pin = "" }; Button("Switch") { Task { await go(p) } }.keyboardShortcut(.defaultAction) }
            } else if let list {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 100), spacing: 16)], spacing: 16) {
                    ForEach(list) { p in
                        Button { Task { await go(p) } } label: {
                            VStack(spacing: 6) {
                                Face(name: p.name, thumb: p.thumb).overlay(Circle().stroke(p.on ? Color.accentColor : .clear, lineWidth: 3))
                                Text(model.person(p.name)).lineLimit(1)
                                if p.lock && !p.on { Text("Locked").font(.caption).foregroundStyle(.secondary) }
                                else if p.pin && !p.on { Text("PIN").font(.caption).foregroundStyle(.secondary) }
                            }.frame(width: 100).contentShape(Rectangle())
                        }.buttonStyle(.plain).accessibilityLabel(model.person(p.name) + (p.on ? ", signed in" : p.pin ? ", asks for a PIN" : ""))
                    }
                }.frame(maxWidth: CGFloat(min(max(list.count, 1), 5)) * 124)
            } else { ProgressView() }
            if !note.isEmpty { Text(note).foregroundStyle(.red) }
        }.task { await load() }
    }
    private func load() async {
        await model.loadDevice()
        var l = model.device.accounts.map { Who(id: $0.id, name: $0.name, thumb: $0.thumb, on: $0.on == true, pin: $0.pin == true, uuid: nil, lock: $0.lock == true) }.filter { !others || !$0.on }
        if home, model.me?.signedIn == true, let p: People = try? await model.get("people") {
            let none = l.isEmpty // a server from before accounts
            l += p.people.filter { x in !l.contains { $0.id == x.id } }.map { Who(id: $0.id, name: $0.title, thumb: $0.thumb, on: none && $0.id == p.me, pin: $0.protected == true, uuid: $0.uuid) }
        }
        list = l
    }
    private func go(_ p: Who) async {
        if p.on { model.opened = true; return done(false) }
        do {
            // What the person leaving listened to and watched is theirs: sent before the other one takes over.
            if !p.pin || !pin.isEmpty { model.sound.stop(); await Downloads.shared.send() }
            let a: Answer
            if let u = p.uuid { a = try await model.post("people/switch", ByUUID(uuid: u, pin: pin)) } else { a = try await model.post("accounts/switch", ByID(id: p.id, pin: pin)) }
            if a.pin == true { asking = p; note = ""; return }
            model.sound.stop()
            Downloads.shared.leaving()
            model.opened = true
            await model.load()
            model.changes += 1
            done(true)
        } catch { note = error.localizedDescription; pin = "" }
    }
}

/// When the app opens with more than one account on this device.
struct WhoPage: View {
    @Environment(Model.self) private var model
    var body: some View {
        VStack(spacing: 22) {
            Text("Who’s watching?").font(.largeTitle.bold())
            WhoGrid { _ in }
            Button("Add account") { model.adding = true }
        }.padding(30).frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

/// The account button's window: switch, add an account, stay signed in, sign out.
struct WhoIsWatching: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    private struct Keep: Encodable { let on: Bool }
    @State private var locking = false
    var body: some View {
        let name = model.me?.name.map(model.person) ?? ""
        VStack(spacing: 18) {
            Text("Accounts").font(.title2.bold())
            WhoGrid { _ in dismiss() }
            if model.device.accounts.contains(where: { $0.on == true }) {
                VStack(alignment: .leading, spacing: 4) {
                    Toggle("Keep me signed in as me", isOn: Binding(get: { model.device.keep }, set: { on in Task { await model.attempt { try await model.tell("accounts/keep", Keep(on: on)) }; await model.loadDevice() } }))
                    Text("Frontarr opens straight as \(name) on this Mac, without asking who’s watching, until you sign out. Off, the sign-in ends after 90 days.").font(.caption).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                }.frame(maxWidth: 440, alignment: .leading)
            }
            HStack {
                Button("Add account") { dismiss(); model.adding = true }
                Button("Lock…") { locking = true }
                Button("Sign out \(name)", role: .destructive) { dismiss(); Task { await model.signOut() } }
                Button("Close") { dismiss() }.keyboardShortcut(.cancelAction)
            }
        }
        .sheet(isPresented: $locking) { LockSettings() }
        .padding(28).frame(minWidth: 420, idealWidth: 600, maxWidth: 720)
    }
}
