import SwiftUI

/// Loads something, shows it, and offers another try when it fails.
struct Loading<T, V: View>: View {
    @Environment(Model.self) private var model
    var id: AnyHashable = 0
    /// With a name, the last answer shows at once and is refreshed quietly.
    var remember: String?
    let load: () async throws -> T
    @ViewBuilder let show: (T) -> V
    @State private var value: T?
    @State private var problem: String?
    @State private var tries = 0
    private var name: String? { remember.map { "\($0)|\(id)|\(model.me?.name ?? "")" } }
    var body: some View {
        Group {
            if let value = value ?? name.flatMap({ LastSeen.pages[$0] as? T }) { show(value) }
            else if let problem { ContentUnavailableView { Label("That didn’t load", systemImage: "exclamationmark.triangle") } description: { Text(problem) } actions: { Button("Try again") { tries += 1 } } }
            else { ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity) }
        }
        .task(id: [id, model.changes, tries] as [AnyHashable]) {
            do { let v = try await load(); value = v; problem = nil; if let name { LastSeen.pages[name] = v } }
            catch let f as Failure { if f.signedOut { await model.load() } else if value == nil { problem = f.errorDescription } }
            catch is CancellationError {} catch { if value == nil { problem = error.localizedDescription } }
        }
    }
}

/// Pages as last seen while the app runs, shown at once when opened again.
@MainActor enum LastSeen { static var pages: [String: Any] = [:] }

/// The accent is pale in the dark themes, so its text is dark there.
private struct MainButton: ViewModifier {
    @Environment(\.colorScheme) private var scheme
    @Environment(\.controlActiveState) private var active   // a window in the background loses the accent
    private var text: Color { active == .inactive ? .primary : scheme == .dark ? .black : .white }
    func body(content: Content) -> some View { content.buttonStyle(.borderedProminent).foregroundStyle(text) }
}
extension View { func mainButton() -> some View { modifier(MainButton()) } }

struct Picture: View {
    @Environment(Model.self) private var model
    let path: String?
    var kind = "poster"
    var name = ""
    var ratio: CGFloat = 2 / 3
    var body: some View {
        Color.secondary.opacity(0.15).aspectRatio(ratio, contentMode: .fit)
            .overlay { Text(name).font(.caption).foregroundStyle(.secondary).multilineTextAlignment(.center).padding(6) }
            .overlay { KeptImage(path: path, kind: kind) { Color.clear } }
            .clipShape(.rect(cornerRadius: 8)).accessibilityHidden(true)
    }
}

struct Poster: View {
    @Environment(Model.self) private var model
    @Environment(\.play) private var play
    let card: Card
    var inContinue = false
    var upNext = false
    /// While titles are being selected (Select.swift): ticked or not.
    var ticked: Bool?
    @State private var adding = false
    var body: some View {
        Group {
            if card.type == "track" { Button { model.sound.play([card]) } label: { face } } else { NavigationLink(value: card) { face } }
        }
        .buttonStyle(.plain).accessibilityLabel(card.spoken)
        .contextMenu {
            if ["movie", "episode"].contains(card.type) { Button("Play", systemImage: "play") { play.card(card) } }
            if card.type == "track" { Button("Play next", systemImage: "text.insert") { model.sound.add([card], next: true) }; Button("Add to queue", systemImage: "text.append") { model.sound.add([card], next: false) } }
            if !card.isSound { Button(card.watched == true ? "Mark as unwatched" : "Mark as watched", systemImage: "checkmark.circle") { mark(model, card.key, card.watched != true) } }
            Button("Add to a list", systemImage: "plus") { adding = true }
            if inContinue { Divider(); Button("Remove from Continue", systemImage: "minus.circle") { dropContinue(model, card) } }
            if upNext { Divider(); Button("Not now", systemImage: "clock.arrow.circlepath") { notNow(model, card) } }
        }
        .sheet(isPresented: $adding) { AddToList(card: card) }
    }
    var face: some View {
        VStack(alignment: .leading, spacing: 4) {
            Picture(path: card.picture, name: card.heading, ratio: card.isSound ? 1 : 2 / 3)
                .overlay(alignment: .topTrailing) {
                    if let n = card.left, n > 0 { badge(Text(n, format: .number)) } else if card.watched == true, !card.isSound { badge(Image(systemName: "checkmark")) }
                }
                .overlay(alignment: .bottom) { if let o = card.offset, let d = card.duration, o > 0, d > 0 { ProgressView(value: min(1, o / d)).padding(6) } }
                .overlay { if let ticked { TickMark(ticked: ticked) } }
            Text(card.heading).font(.subheadline.weight(.semibold)).lineLimit(1)
            if !card.detail.isEmpty { Text(card.detail).font(.caption).foregroundStyle(.secondary).lineLimit(1) }
        }.contentShape(.rect)
    }
    func badge(_ v: some View) -> some View { v.font(.caption.bold()).padding(.horizontal, 7).padding(.vertical, 3).background(.regularMaterial, in: .rect(cornerRadius: 6)).padding(6) }
}

private struct Watched: Encodable { var watched: Bool }
/// Off this person's Continue rows (and Plex's own Continue watching) until it's played again.
@MainActor func dropContinue(_ model: Model, _ card: Card) { Task { if await model.attempt({ try await model.delete("continue/" + card.key) }) { model.notice = "\(card.title) is off Continue until you play it again."; model.changes += 1 } } }
/// Off Up next until something newer happens there: more of it is watched, or a new episode arrives.
@MainActor func notNow(_ model: Model, _ card: Card) { Task { if await model.attempt({ try await model.delete("upnext/" + card.key) }) { model.notice = "\(card.heading) is off Up next for now."; model.changes += 1 } } }
@MainActor func mark(_ model: Model, _ key: String, _ w: Bool) { Task { if await model.attempt({ try await model.tell("watched/" + key, Watched(watched: w)) }) { model.changes += 1 } } }

struct Shelf: View {
    @Environment(Model.self) private var model
    let title: String
    let cards: [Card]
    private var continuing: Bool { title == "Continue watching" || title == "Continue listening" }
    private var upNext: Bool { title == "Up next" }
    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(title).font(.title3.bold()).padding(.horizontal).accessibilityAddTraits(.isHeader)
            ScrollView(.horizontal) { LazyHStack(alignment: .top, spacing: 14) { ForEach(cards) { Poster(card: $0, inContinue: continuing, upNext: upNext).frame(width: model.posterSize) } }.padding(.horizontal) }.scrollIndicators(.hidden)
        }
    }
}

struct PosterGrid: View {
    @Environment(Model.self) private var model
    let cards: [Card]
    var body: some View { WholeAll(items: cards, look: .tiles(model.posterSize, ratio: cards.shape)) { _, c in Poster(card: c) }.padding(.horizontal) }
}

struct HomeView: View {
    @Environment(Model.self) private var model
    var body: some View {
        Loading(id: Live.shared.home) { try await model.get("home") as Home } show: { h in
            let titles = h.rows.map(\.title)
            let by = Dictionary(h.rows.map { ($0.title, $0) }, uniquingKeysWith: { a, _ in a })
            let rows = HomeOrder.shown(titles, order: model.homeOrder, hidden: model.homeHidden).compactMap { by[$0] }
            if rows.isEmpty { ContentUnavailableView("Nothing here yet", systemImage: "tray", description: Text("Frontarr is still copying your library from Plex.")) }
            ScrollView { LazyVStack(alignment: .leading, spacing: 28) { ForEach(rows) { HomeShelf(row: $0, titles: titles) } }.padding(.vertical) }
                .refreshable { model.changes += 1 }
        }
    }
}

struct SearchView: View {
    @Environment(Model.self) private var model
    @State private var text = ""
    @State private var whole = Whole<Card>()
    /// Something was searched for, so what is found (or not) shows.
    @State private var looked = false
    @State private var shape: CGFloat = 2 / 3
    /// Read as plain words instead, until the words change.
    @State private var plain = ""
    @State private var pick = Picking()
    var body: some View {
        WholeScroll(whole: whole, look: .tiles(model.posterSize, ratio: shape)) { i, c in PickPoster(card: c, place: i, whole: whole, pick: pick) } top: {
            VStack(alignment: .leading, spacing: 12) {
                if !plain.isEmpty { PlainWords(q: plain, whole: whole).id(plain) }
                else if !text.trimmingCharacters(in: .whitespaces).isEmpty { Button("Read it as plain words") { plain = text.trimmingCharacters(in: .whitespaces) }.help("Like “90s comedies under 2 hours”") }
            }.padding([.horizontal, .top]).frame(maxWidth: .infinity, alignment: .leading)
            if plain.isEmpty {
                WholeProblem(text: whole.problem)
                if !looked { ContentUnavailableView("Search your library", systemImage: "magnifyingglass", description: Text("Titles, people, music and books.")) }
                else if whole.isEmpty { ContentUnavailableView("Nothing in your library matches.", systemImage: "magnifyingglass", description: Text("Try part of the title, or an actor’s name, or read it as plain words, like “90s comedies under 2 hours”.")) }
                else if whole.total > 0 { Text(count(whole.total, "title")).font(.subheadline).foregroundStyle(.secondary).padding(.horizontal).padding(.top, 8) }
            }
        }
        .selecting(pick, whole)
        .toolbar { ToolbarItem { SelectButton(pick: pick).disabled(whole.total == 0 && !pick.on) } }
        .searchable(text: $text, prompt: "Titles, people, music, books").modifier(FocusSearch())
        // Other words find other titles: nothing stays ticked out of sight.
        .onChange(of: [text, plain]) { pick.clear() }
        .task(id: Door.shared.words) { if let w = Door.shared.words { text = w; Door.shared.words = nil } }
        .task(id: text + "\n" + plain) {
            let q = text.trimmingCharacters(in: .whitespaces)
            if !plain.isEmpty { if plain == q { return }; plain = ""; return }
            guard !q.isEmpty else { looked = false; whole.start = nil; whole.set([]); return }
            try? await Task.sleep(for: .milliseconds(250))
            guard !Task.isCancelled else { return }
            whole.ask(model, "search", ["q": q]) { shape = $0.cards.shape }
            await whole.keepLoading(model)
            if !Task.isCancelled { looked = true; whole.jump(to: 0) }
        }
        // Something was marked watched or changed: the same search again, in place.
        .onChange(of: model.changes) { if looked { Task { try? await whole.load() } } }
    }
}

/// Plain words: "unwatched horror films after 2015". The server reads them
/// with no AI. "Have AI read it" asks Gemini, then OpenAI; Claude only after a
/// yes from the owner, for that one question.
struct PlainWords: View {
    @Environment(Model.self) private var model
    let q: String
    let whole: Whole<Card>
    struct Answer: Decodable { var understood, unknown: [String]; var results, cards: [Card]?; var view: String?; var total: Int?; var can_ai, needs_claude: Bool; var ai, ai_problem: String }
    @State private var a: Answer?
    @State private var busy: LocalizedStringKey?
    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if let a, busy == nil {
                if a.understood.isEmpty { Text("Nothing in that was understood.") }
                else { Text("Looking for: \(a.understood.map { NSLocalizedString($0, comment: "") }.joined(separator: ", ")).") }
                if !a.unknown.isEmpty { Text("Left out: \(a.unknown.joined(separator: ", ")).").foregroundStyle(.secondary) }
                if !a.ai.isEmpty { Text("Read by \(a.ai).").foregroundStyle(.secondary) }
                if !a.ai_problem.isEmpty { Text(LocalizedStringKey(a.ai_problem)).foregroundStyle(.red) }
                if a.needs_claude {
                    Text("Gemini and OpenAI couldn’t read this just now. Claude can, and that uses your Claude credit.")
                    Button("Use Claude this once") { ai(claude: true) }
                } else if a.can_ai, a.ai.isEmpty {
                    HStack { Button("Have AI read it") { ai(claude: false) }; Text("Gemini first, then OpenAI. Claude only if you say yes.").foregroundStyle(.secondary) }
                }
                if whole.total == 0 { Text("Nothing matches all of that. Try fewer words.").foregroundStyle(.secondary) }
                else if whole.total == 1 { Text("1 result").foregroundStyle(.secondary) }
                else { Text("\(whole.total.formatted()) results").foregroundStyle(.secondary) }
            } else { HStack { ProgressView().controlSize(.small); Text(busy ?? "Looking…").foregroundStyle(.secondary) } }
        }
        .task { whole.start = nil; whole.set([]); await model.attempt { try await ask([:]) } }
    }
    private func ask(_ more: [String: String]) async throws {
        let x: Answer = try await model.get("ask", more.merging(["q": q, "whole": "1"]) { $1 }), l = x.cards ?? x.results ?? []
        // The same words again, without AI, if the server forgets the list; with AI only what is asked here counts.
        whole.start = { Whole<Card>.begin(model, view: x.view, total: x.total, l, "ask", ["q": q], 100) }
        try await whole.load()
        if more.isEmpty { whole.start = { let y: Answer = try await model.get("ask", ["q": q, "whole": "1"]); return Whole<Card>.begin(model, view: y.view, total: y.total, y.cards ?? y.results ?? [], "ask", ["q": q], 100) } }
        a = x
    }
    private func ai(claude: Bool) {
        busy = claude ? "Asking Claude…" : "Asking AI…"
        Task { await model.attempt { try await ask(claude ? ["ai": "1", "claude": "1"] : ["ai": "1"]) }; busy = nil }
    }
}

struct LibraryView: View {
    @Environment(Model.self) private var model
    @Environment(\.play) private var play
    let library: Library
    @State private var s = Smart()
    @State private var whole = Whole<Card>()
    @State private var marks: [ListMark] = []
    @State private var big: String?
    @State private var folders = false
    @State private var opened: Bool?
    /// The filters sit beside the titles and start open.
    var filtering: Binding<Bool> { Binding(get: { opened ?? (model.prefs["filters"]?.flag != false) }, set: { on in if on != filtering.wrappedValue { opened = on; model.keep("filters", .bool(on)) } }) }
    @State private var started = false
    @State private var managing = false
    @State private var pick = Picking()
    var kinds: [(String, String)] {
        switch library.kind { case "artist": [("artist", "Artists"), ("album", "Albums"), ("track", "Tracks")]; case "audiobook": [("artist", "Authors"), ("album", "Books"), ("track", "Parts")]; case "show": [("show", "Shows"), ("episode", "Episodes")]; default: [("movie", "Movies")] }
    }
    var body: some View {
        HStack(spacing: 0) {
            VStack(alignment: .leading, spacing: 6) {
                Picker("Show", selection: Binding(get: { folders ? "folders" : s.type }, set: { if $0 == "folders" { folders = true } else { folders = false; s.type = $0 } })) { ForEach(kinds, id: \.0) { Text($0.1).tag($0.0) }; Text("Folders").tag("folders") }.pickerStyle(.segmented).labelsHidden().padding(.horizontal).frame(maxWidth: 420).padding(.top, 6)
                if folders { FoldersView(library: library) } else { titles.selecting(pick, whole) }
            }
            if started, !folders, filtering.wrappedValue {
                Divider()
                ScrollView { FilterPanel(s: $s, library: library) }.frame(width: 300)
            }
        }
        .toolbar {
            ToolbarItemGroup {
                if !folders { SelectButton(pick: pick).disabled(whole.total == 0 && !pick.on) }
                if library.kind != "audiobook" { Button("Shuffle", systemImage: "shuffle") { shuffle() } }
                Menu("Sort", systemImage: "arrow.up.arrow.down") { SortPickers(s: $s) }
                if model.me?.owner == true, library.id.allSatisfy(\.isNumber) { Button("Manage library", systemImage: "wrench.adjustable") { managing = true } }
                Button(s.rules.isEmpty ? "Filters" : "Filters, \(s.rules.count) on", systemImage: s.rules.isEmpty ? "line.3.horizontal.decrease.circle" : "line.3.horizontal.decrease.circle.fill") { filtering.wrappedValue.toggle() }
            }
        }
        .sheet(isPresented: $managing) { ManageLibrary(library: library) }
        .onAppear { if !started { started = true; s = model.prefs["library"]?[library.id]?.read(Smart.self) ?? Smart(); if s.type.isEmpty || model.prefs["library"]?[library.id] == nil { s.type = library.type } } }
        .task(id: [s, model.changes] as [AnyHashable]) {
            guard started, s.type != "movie" || library.type == "movie" else { return }
            try? await Task.sleep(for: .milliseconds(200))
            guard !Task.isCancelled else { return }
            whole.ask(model, "items", query.merging(["marks": "1"]) { $1 }) { marks = $0.marks ?? [] }
            await whole.keepLoading(model)
        }
        // New titles here, or its scan ended (Live). A long list isn't pulled from under a reader who is far down it.
        .onChange(of: Live.shared.library(library.id)) { if started, !folders, whole.first < 24 { Task { try? await whole.load() } } }
        .onChange(of: folders) { pick.stop() }
        .onChange(of: s) { _, new in
            pick.clear() // another choice of titles: nothing stays ticked out of sight
            whole.jump(to: 0)
            var all = model.prefs["library"] ?? .object([:])
            all[library.id] = .of(new)
            if all != model.prefs["library"] { model.keep("library", all) }
        }
    }
    var query: [String: String] {
        struct Group: Encodable { var match: String; var rules: [Rule] }
        let r = s.rules.filter(\.ready)
        var q = ["section": library.id, "type": s.type, "sort": s.sort, "desc": s.desc ? "1" : "", "then": s.then ?? "", "thenDesc": s.thenDesc == true ? "1" : ""]
        if !r.isEmpty, let d = try? JSONEncoder().encode(Group(match: s.match, rules: r)) { q["rules"] = String(decoding: d, as: UTF8.self) }
        return q
    }
    /// Typing a letter jumps to it when the list is by title.
    func typed(_ k: KeyPress) -> KeyPress.Result {
        guard k.modifiers.isDisjoint(with: [.command, .control, .option]), let c = k.characters.uppercased().first else { return .ignored }
        guard let m = marks.first(where: { $0.label == (c.isNumber ? "#" : String(c)) && $0.count > 0 }) else { return .ignored }
        whole.jump(to: m.at); return .handled
    }
    var titles: some View {
        HStack(spacing: 0) {
            WholeScroll(whole: whole, look: .tiles(model.posterSize, ratio: ["artist", "album", "track"].contains(s.type) ? 1 : 2 / 3)) { i, c in PickPoster(card: c, place: i, whole: whole, pick: pick) } top: {
                Text(count(whole.total, "title")).font(.subheadline).foregroundStyle(.secondary).padding(.horizontal)
                WholeProblem(text: whole.problem)
            }
            .focusable().focusEffectDisabled().onKeyPress(characters: .alphanumerics) { typed($0) }
            if marks.count > 1 { MarkStrip(marks: marks, current: whole.line, big: $big) { whole.jump(to: $0.at) } }
        }.overlay { BigMark(label: big) }
    }
    func shuffle() {
        Task { await model.attempt {
            var q = query
            q["sort"] = "random"
            if library.type == "show", s.type == "show" { q["type"] = "episode"; q["rules"] = "" }
            if library.type == "artist" { q["type"] = "track"; if s.type != "track" { q["rules"] = "" } }
            play.all((try await model.get("items", q) as Cards).cards, model)
        } }
    }
}

struct DetailView: View {
    @Environment(Model.self) private var model
    let key: String
    let name: String
    var body: some View {
        Loading(id: [key, String(Live.shared.title(key))]) { try await model.get("title/" + key) as Detail } show: { DetailPage(d: $0) }.navigationTitle(name)
    }
}

struct DetailPage: View {
    @Environment(Model.self) private var model
    @Environment(\.play) private var play
    @Environment(\.openURL) private var openURL
    let d: Detail
    @State private var season: Int?
    @State private var more = More()
    @State private var asking = false
    @State private var canAsk = false // requests are on for this person
    @State private var adding = false
    @State private var files = false
    @State private var editing = false
    var c: Card { d.card }
    var episodes: [Card] { d.episodes ?? [] }
    var next: Card? { c.type == "show" ? d.next ?? episodes.first { ($0.offset ?? 0) > 0 } ?? episodes.first { $0.watched != true && ($0.season ?? 0) > 0 } ?? episodes.first : ["movie", "episode"].contains(c.type) ? c : nil }
    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .top, spacing: 28) { Picture(path: c.picture, name: c.title, ratio: c.isSound ? 1 : 2 / 3).frame(width: 220); about.frame(minWidth: 420, maxWidth: .infinity, alignment: .leading) }
                    VStack(alignment: .leading, spacing: 18) { Picture(path: c.picture, name: c.title, ratio: c.isSound ? 1 : 2 / 3).frame(width: 150); about }
                }.padding(.horizontal)
                if let a = d.albums { PosterGrid(cards: a) }
                if let t = d.tracks { tracks(t) }
                if !episodes.isEmpty { seasons }
                if let x = more.extras, !x.isEmpty {
                    VStack(alignment: .leading) {
                        Text("Trailers and extras").font(.title3.bold()).padding(.horizontal)
                        ScrollView(.horizontal) { LazyHStack(alignment: .top, spacing: 14) { ForEach(x) { e in Button { play.f(.init(key: e.key)) } label: { VStack(alignment: .leading) { Picture(path: e.thumb, kind: "still", name: e.title, ratio: 16 / 9); Text(e.title).font(.subheadline).lineLimit(1) }.frame(width: 230) }.buttonStyle(.plain) } }.padding(.horizontal) }
                    }
                }
                if model.me?.owner == true && model.me?.backtrackarr == true && (c.type == "movie" || c.type == "show") { AutoDeleteBox(key: c.key, title: c.title, movie: c.type == "movie").padding(.horizontal) }
                if model.me?.owner == true { ArrTitleBox(key: c.key).padding(.horizontal) }
                if let s = more.similar, !s.isEmpty { Shelf(title: "More like this", cards: s) }
            }.padding(.vertical)
        }
        .task(id: c.key) { if !c.isSound { more = (try? await model.get("more/" + c.key)) ?? More() } }
        .sheet(isPresented: $adding) { AddToList(card: c) }
        .sheet(isPresented: $asking) { AskFor(title: c.title + ((c.year ?? 0) > 0 ? " (\(c.year!))" : "")) }
        .task { canAsk = await AskFor.offered(model) }
        .sheet(isPresented: $files) { FilesView(name: c.title, files: d.files ?? []) }
        .sheet(isPresented: $editing) { EditTitle(card: c) }
    }
    @ViewBuilder var about: some View {
        VStack(alignment: .leading, spacing: 12) {
            if let k = c.showKey, !k.isEmpty, let s = c.show, !s.isEmpty { NavigationLink(value: Card(key: k, type: c.isSound ? "artist" : "show", title: s)) { Text(c.type == "episode" ? "\(s) · \(c.number)" : s) }.buttonStyle(.plain).foregroundStyle(.tint) }
            Text(c.title).font(.largeTitle.bold()).accessibilityAddTraits(.isHeader)
            Text([c.year.flatMap { $0 > 0 ? String($0) : nil }, d.contentRating, length(c.duration), d.studio].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: "  ·  ")).foregroundStyle(.secondary)
            let facts = (d.badges ?? []) + (d.scores ?? [])
            if !facts.isEmpty { Text(facts.joined(separator: "  ·  ")).font(.subheadline.weight(.medium)) }
            buttons
            if let t = d.tagline, !t.isEmpty { Text(t).italic() }
            if let s = d.summary, !s.isEmpty { Text(s).frame(maxWidth: 680, alignment: .leading).textSelection(.enabled) }
            if let g = d.genres, !g.isEmpty { Text(g.joined(separator: ", ")).foregroundStyle(.secondary) }
            if let x = d.directors, !x.isEmpty { Text("Directed by " + x.joined(separator: ", ")).foregroundStyle(.secondary) }
            if let x = d.cast, !x.isEmpty { Text("With " + x.prefix(10).map(\.tag).joined(separator: ", ")).foregroundStyle(.secondary) }
        }
    }
    @ViewBuilder var buttons: some View {
        HStack(spacing: 10) {
            if let n = next { Button { play.card(n) } label: { Label((n.offset ?? 0) > 0 ? "Resume" + (c.type == "show" ? " " + n.number : " from " + clock(n.offset! / 1000)) : "Play" + (c.type == "show" ? " " + n.number : ""), systemImage: "play.fill") }.mainButton() }
            if let t = d.tracks, !t.isEmpty {
                let at = t.firstIndex { $0.key == d.resume }
                Button(at == nil ? "Play" : "Carry on", systemImage: "play.fill") { model.sound.play(t, at: at ?? 0) }.mainButton()
                Button("Shuffle", systemImage: "shuffle") { model.sound.play(t.shuffled()) }
                if d.resume?.isEmpty != false { Button("Instant mix", systemImage: "wand.and.stars") { model.instantMix(c.key) } }
            }
            if ["movie", "episode"].contains(c.type) { DownloadButton(card: c, size: d.files?.first?.size ?? 0) }
            // One main action and a few beside it; the rest is under More, in the same order as the web and Android.
            if !c.isSound { Button(c.watched == true ? "Mark as unwatched" : "Mark as watched", systemImage: "checkmark.circle") { mark(model, c.key, c.watched != true) } }
            Button("Add to a list", systemImage: "plus") { adding = true }
            Menu {
                if let n = next, (n.offset ?? 0) > 0 { Button("Start over", systemImage: "arrow.counterclockwise") { play.card(n, over: true) } }
                if episodes.count > 1 { Button("Shuffle episodes", systemImage: "shuffle") { play.all(episodes.filter { ($0.season ?? 0) > 0 }.shuffled(), model) } }
                if d.inContinue == true { Button("Remove from Continue", systemImage: "minus.circle") { dropContinue(model, c) } }
                Menu("My rating", systemImage: "star") { Picker("My rating", selection: Binding(get: { Int((d.myRating ?? 0).rounded()) }, set: rate)) { Text("Not rated").tag(0); ForEach((1...10).reversed(), id: \.self) { Text("\($0) of 10").tag($0) } }.pickerStyle(.inline) }
                ShareItems(key: c.key, next: next)
                if canAsk, c.type == "movie" || c.type == "show" { Button("Ask for this", systemImage: "questionmark.bubble") { asking = true } }
                if let t = d.tracks { Button("Play next", systemImage: "text.insert") { model.sound.add(t, next: true) }; Button("Add to queue", systemImage: "text.append") { model.sound.add(t, next: false) } }
                if !(d.files ?? []).isEmpty { Button("File details", systemImage: "doc.text.magnifyingglass") { files = true } }
                if model.me?.owner == true, c.key.allSatisfy(\.isNumber), ["movie", "show", "season", "episode", "artist", "album", "track"].contains(c.type) { Button("Edit…", systemImage: "pencil") { editing = true } }
                ForEach((d.links ?? [:]).sorted { $0.key < $1.key }, id: \.key) { n, u in Button("\(n) page", systemImage: "safari") { if let x = URL(string: u) { openURL(x) } } }
            } label: { Label("More", systemImage: "ellipsis.circle") }.menuStyle(.button).fixedSize()
        }.buttonStyle(.bordered)
    }
    private struct Rating: Encodable { var rating: Int }
    func rate(_ n: Int) { Task { if await model.attempt({ try await model.tell("rate/" + c.key, Rating(rating: n == 0 ? -1 : n)) }) { model.changes += 1 } } }
    @ViewBuilder var seasons: some View {
        let all = episodes.reduce(into: [Int]()) { if !$0.contains($1.season ?? 0) { $0.append($1.season ?? 0) } }, at = season ?? next?.season ?? all.first ?? 1
        VStack(alignment: .leading, spacing: 4) {
            HStack { Text("Episodes").font(.title3.bold()); Spacer(); if all.count > 1 { Picker("Season", selection: Binding(get: { at }, set: { season = $0 })) { ForEach(all, id: \.self) { Text($0 == 0 ? "Specials" : "Season \($0)").tag($0) } }.labelsHidden().fixedSize() } }
            WholeAll(items: episodes.filter { ($0.season ?? 0) == at }, look: .rows(87)) { _, e in VStack(spacing: 0) {
                HStack(spacing: 14) {
                    NavigationLink(value: e) {
                        HStack(spacing: 14) {
                            Picture(path: e.thumb, kind: "still", name: e.number, ratio: 16 / 9).frame(width: 130).overlay(alignment: .bottom) { if let o = e.offset, let l = e.duration, o > 0, l > 0 { ProgressView(value: min(1, o / l)).padding(5) } }
                            VStack(alignment: .leading) { Text("\(e.episode ?? 0). \(e.title)").font(.body.weight(.medium)).lineLimit(2); HStack { if e.watched == true { Image(systemName: "checkmark").accessibilityLabel("Watched") }; Text(length(e.duration) ?? "") }.font(.caption).foregroundStyle(.secondary) }
                            Spacer(minLength: 0)
                        }.contentShape(.rect)
                    }.buttonStyle(.plain)
                    Button("Play \(e.title)", systemImage: "play.fill") { play.card(e) }.labelStyle(.iconOnly).buttonStyle(.bordered)
                }.padding(.vertical, 6)
                Divider()
            } }
        }.padding(.horizontal)
    }
    func tracks(_ t: [Card]) -> some View {
        WholeAll(items: t, look: .rows(38)) { i, x in
            VStack(spacing: 0) {
                Button { model.sound.play(t, at: i) } label: { HStack { Text("\(x.episode ?? i + 1)").foregroundStyle(.secondary).frame(width: 34, alignment: .trailing); Text(x.title).lineLimit(1); Spacer(); Text(clock((x.duration ?? 0) / 1000)).foregroundStyle(.secondary).monospacedDigit() }.padding(.vertical, 10).contentShape(.rect) }
                    .buttonStyle(.plain).contextMenu { Button("Play next") { model.sound.add([x], next: true) }; Button("Add to queue") { model.sound.add([x], next: false) } }
                Divider()
            }
        }.padding(.horizontal)
    }
}

/// A sheet with a title and a way out, sized for the Mac too.
struct Sheet<V: View>: View {
    @Environment(\.dismiss) private var dismiss
    let title: String
    var close = "Done"
    @ViewBuilder let content: V
    var body: some View {
        NavigationStack { content.themed().navigationTitle(title).toolbar { ToolbarItem(placement: .cancellationAction) { Button(close) { dismiss() } } }
        }
        .frame(minWidth: 560, idealWidth: 640, minHeight: 460, idealHeight: 600)
    }
}

struct FilesView: View {
    let name: String
    let files: [FileInfo]
    var body: some View {
        Sheet(title: "Files of \(name)") {
            Form { ForEach(files, id: \.self) { f in Section(f.title) { if let s = f.size, s > 0 { LabeledContent("Size", value: ByteCountFormatter.string(fromByteCount: Int64(s), countStyle: .file)) }; ForEach(Array((f.streams ?? []).enumerated()), id: \.offset) { LabeledContent($0.element.kind, value: $0.element.title) } } } }.formStyle(.grouped)
        }
    }
}

/// The full guide: channels down, six hours across, a line at now, the days Plex has.
struct GuideView: View {
    @Environment(Model.self) private var model
    @Environment(\.play) private var play
    @State private var from = GuideView.start(Date.now.timeIntervalSince1970)
    @State private var picked: Picked?
    @AppStorage("guideFilter") private var filter = ""
    @State private var query = ""
    @State private var searching: String?
    @State private var choosing = false
    @State private var oneChannel: Channel?
    struct Picked: Identifiable { let c: Channel; let a: Airing; var id: String { c.id + "|\(a.begins)" } }
    static let filters = [("", "Everything"), ("fav", "★ Favourites"), ("film", "Films"), ("sport", "Sport"), ("news", "News"), ("new", "New episodes"), ("rec", "Set to record")]
    func fits(_ a: Airing) -> Bool { filter.isEmpty || filter == "fav" || (filter == "new" ? a.new == true && a.type != "movie" : filter == "rec" ? a.sub != nil : a.kind == filter) }
    /// Hidden channels left out, favourites first, and only those with something that fits.
    func shown(_ g: Guide) -> [Channel] {
        var l = g.channels.filter { $0.hidden != true }
        if filter == "fav" { l = l.filter { $0.fav == true } } else if !filter.isEmpty { l = l.filter { $0.airings.contains { fits($0) && $0.ends > from } } }
        return l.filter { $0.fav == true } + l.filter { $0.fav != true }
    }
    static func start(_ t: Double) -> Double { t - t.truncatingRemainder(dividingBy: 1800) - 1800 }
    let span = 6.0 * 3600, perHour: CGFloat = 320, rowH: CGFloat = 56, chW: CGFloat = 180
    var body: some View {
        Loading(id: from) { try await model.get("guide", ["days": "1", "hours": "6", "from": String(Int(from))]) as Guide } show: { g in
            if g.channels.isEmpty { ContentUnavailableView("Plex has no channels set up.", systemImage: "antenna.radiowaves.left.and.right") } else {
                VStack(alignment: .leading, spacing: 0) {
                    bar(g).padding([.horizontal, .top])
                    ScrollView(.vertical) {
                        let chs = shown(g)
                        if chs.isEmpty { Text(filter == "fav" ? "No favourite channels yet. Click ★ beside a channel, or use Your channels." : "Nothing of that kind on now. Try Later, or Everything.").foregroundStyle(.secondary).padding() }
                        HStack(alignment: .top, spacing: 6) {
                            VStack(spacing: 6) { Color.clear.frame(height: 22); ForEach(chs) { c in channel(c, g) } }.frame(width: chW)
                            ScrollView(.horizontal) {
                                VStack(alignment: .leading, spacing: 6) { times(g); ForEach(chs) { c in line(c, g) } }
                                    .overlay(alignment: .topLeading) { if g.now >= from && g.now < from + span { Rectangle().fill(.red).frame(width: 2).offset(x: x(g.now)).accessibilityLabel("Now") } }
                            }
                        }.padding()
                    }
                }
            }
        }
        .sheet(item: $picked) { p in ProgrammeSheet(c: p.c, a: p.a, may: canRecord) }
        .sheet(item: Binding(get: { searching.map { Found(q: $0) } }, set: { if $0 == nil { searching = nil } })) { f in GuideSearchSheet(query: f.q) }
        .sheet(item: $oneChannel) { c in ChannelListSheet(channel: c) }
    }
    @State private var canRecord: Bool?
    struct Found: Identifiable { let q: String; var id: String { q } }
    func x(_ t: Double) -> CGFloat { CGFloat((min(max(t, from), from + span) - from) / 3600) * perHour }
    func bar(_ g: Guide) -> some View {
        let today = Calendar.current.startOfDay(for: Date(timeIntervalSince1970: g.now)).timeIntervalSince1970
        let shown = Calendar.current.startOfDay(for: Date(timeIntervalSince1970: from + 1)).timeIntervalSince1970
        return VStack(alignment: .leading, spacing: 8) {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack {
                    ForEach(0..<max(1, g.days ?? 1), id: \.self) { i in
                        let d = Calendar.current.date(byAdding: .day, value: i, to: Date(timeIntervalSince1970: today))!.timeIntervalSince1970
                        let name = i == 0 ? "Today" : i == 1 ? "Tomorrow" : Date(timeIntervalSince1970: d).formatted(.dateTime.weekday(.abbreviated).month(.abbreviated).day())
                        if d == shown { Button(name) { from = i == 0 ? Self.start(g.now) : d + 18 * 3600 }.mainButton() } else { Button(name) { from = i == 0 ? Self.start(g.now) : d + 18 * 3600 }.buttonStyle(.bordered) }
                    }
                }
            }
            HStack {
                ForEach(Self.filters, id: \.0) { k, name in if filter == k { Button(name) { filter = k }.mainButton() } else { Button(name) { filter = k }.buttonStyle(.bordered) } }
                Button("Your channels…") { choosing = true }.buttonStyle(.link)
                Spacer()
                TextField("Find a show or film", text: $query).textFieldStyle(.roundedBorder).frame(maxWidth: 220).onSubmit { if !query.trimmingCharacters(in: .whitespaces).isEmpty { searching = query } }
                Button("Find") { if !query.trimmingCharacters(in: .whitespaces).isEmpty { searching = query } }.buttonStyle(.bordered)
            }
            .sheet(isPresented: $choosing) { ChannelsSheet(channels: g.channels) }
            .onAppear { canRecord = g.owner }
            HStack {
                Button("Earlier", systemImage: "chevron.left") { from = max(g.now - 6 * 3600, from - 3 * 3600) }.disabled(from <= g.now - 6 * 3600)
                Button("Now") { from = Self.start(g.now) }
                Button("Later", systemImage: "chevron.right") { from += 3 * 3600 }
                Text("\(time(from)) to \(time(from + span)). Click a programme to watch or record it.").foregroundStyle(.secondary)
            }.buttonStyle(.bordered)
        }
    }
    func times(_ g: Guide) -> some View {
        ZStack(alignment: .topLeading) {
            Color.clear.frame(width: x(from + span), height: 22)
            ForEach(Array(stride(from: from - from.truncatingRemainder(dividingBy: 1800) + (from.truncatingRemainder(dividingBy: 1800) == 0 ? 0 : 1800), to: from + span, by: 1800)), id: \.self) { t in
                Text(time(t)).font(.caption).foregroundStyle(.secondary).offset(x: x(t))
            }
        }
    }
    func channel(_ c: Channel, _ g: Guide) -> some View {
        HStack(spacing: 4) {
            Button { play.f(.init(key: "", live: c)) } label: {
                HStack(spacing: 8) { Logo(path: c.logo); Text(c.number).fontWeight(.semibold).monospacedDigit(); Text(c.name).lineLimit(1); Spacer(minLength: 0) }
                    .padding(.horizontal, 8).frame(height: rowH).background(.quaternary, in: .rect(cornerRadius: 8))
            }.buttonStyle(.plain).help("Watch \(c.number) \(c.name)").accessibilityLabel("Watch \(c.number) \(c.name)")
            .contextMenu { Button("This channel’s list") { oneChannel = c }; Button(c.fav == true ? "Not a favourite" : "Make a favourite") { Task { await model.setChannel(c.id, fav: c.fav != true) } }; Button("Hide this channel") { Task { await model.setChannel(c.id, hidden: true) } } }
            Button { Task { await model.setChannel(c.id, fav: c.fav != true) } } label: { Image(systemName: c.fav == true ? "star.fill" : "star").foregroundStyle(c.fav == true ? .yellow : .secondary) }
                .buttonStyle(.plain).help(c.fav == true ? "Favourite" : "Make a favourite").accessibilityLabel((c.fav == true ? "Not a favourite: " : "Make a favourite: ") + "\(c.number) \(c.name)")
        }
    }
    func line(_ c: Channel, _ g: Guide) -> some View {
        ZStack(alignment: .topLeading) {
            Color.clear.frame(width: x(from + span), height: rowH)
            ForEach(c.airings.filter { $0.ends > from && $0.begins < from + span }, id: \.self) { a in
                let on = a.begins <= g.now && a.ends > g.now, w = x(a.ends) - x(a.begins)
                Button { picked = Picked(c: c, a: a) } label: {
                    VStack(alignment: .leading, spacing: 2) {
                        HStack(spacing: 4) { if a.sub != nil { Text(a.series == true ? "Series" : "Rec").font(.caption2.bold()).padding(.horizontal, 4).background(.red, in: .rect(cornerRadius: 4)).foregroundStyle(.white) }; Text(a.show ?? a.title).fontWeight(.medium).lineLimit(1) }
                        Text(a.show != nil && a.show != a.title ? a.title : time(a.begins)).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                    }
                    .padding(.horizontal, 8).frame(width: max(4, w - 3), height: rowH, alignment: .leading)
                    .background(on ? AnyShapeStyle(.tint.opacity(0.25)) : AnyShapeStyle(.quaternary), in: .rect(cornerRadius: 6))
                    .opacity(!fits(a) ? 0.3 : a.ends <= g.now ? 0.55 : 1)
                }.buttonStyle(.plain).offset(x: x(a.begins)).help("\(a.show.map { $0 + ": " } ?? "")\(a.title), \(time(a.begins)) to \(time(a.ends))")
            }
        }
    }
    func time(_ t: Double) -> String { Date(timeIntervalSince1970: t).formatted(date: .omitted, time: .shortened) }
}

/// A channel's logo, from Plex's guide.
struct Logo: View {
    @Environment(Model.self) private var model
    let path: String?
    var body: some View {
        KeptImage(path: path, kind: "guide", fit: true) { Color.clear }
            .frame(width: 44, height: 30).accessibilityHidden(true)
    }
}

/// A programme: what it is, and Watch, Record this one, Record the series, or stop.
struct ProgrammeSheet: View {
    @Environment(Model.self) private var model
    @Environment(\.play) private var play
    @Environment(\.dismiss) private var dismiss
    let c: Channel, a: Airing
    var may: Bool? = nil
    @State private var stopping = false
    @State private var choices = false
    @State private var changing = false
    @State private var skipping = false
    private struct Op: Encodable { var op: String }
    private struct Rec: Encodable { var guid: String; var series: Bool }
    private struct Unrec: Encodable { var sub: String }
    var body: some View {
        let now = Date.now.timeIntervalSince1970, on = a.begins <= now && a.ends > now, over = a.ends <= now, owner = may ?? (model.me?.owner == true)
        Sheet(title: a.show ?? a.title) {
            Form {
                Section {
                    if let s = a.show, s != a.title { LabeledContent(a.season.map { "Season \($0), episode \(a.episode ?? 0)" } ?? "Episode", value: a.title) }
                    LabeledContent("Channel") { HStack { Logo(path: c.logo); Text("\(c.number) \(c.name)") } }
                    LabeledContent("When", value: Date(timeIntervalSince1970: a.begins).formatted(.dateTime.weekday(.wide).month().day().hour().minute()) + " to " + Date(timeIntervalSince1970: a.ends).formatted(date: .omitted, time: .shortened))
                    if let s = a.summary, !s.isEmpty { Text(s) }
                    if a.sub != nil { Label(a.series == true ? "The series is set to record" : "Set to record", systemImage: "record.circle").foregroundStyle(.red) }
                }
                Section {
                    if on && !c.dvr.isEmpty { Button("Watch", systemImage: "play.fill") { dismiss(); play.f(.init(key: "", live: c)) }.mainButton() }
                    if owner && !over, let g = a.guid, a.sub == nil {
                        Button(on ? "Record the rest" : "Record this one", systemImage: "record.circle") { record(g, false) }
                        if a.show != nil { Button("Record the series…", systemImage: "square.stack") { choices = true } }
                    }
                    if owner, a.series == true, a.op != nil, !on, !over { Button("Skip this one", systemImage: "forward") { skipping = true } }
                    if owner, a.series == true, let s = a.sub, s != "?" { Button("Change the series…", systemImage: "slider.horizontal.3") { changing = true } }
                    if owner, let s = a.sub, s != "?" { Button(a.series == true ? "Stop recording the series" : "Don’t record", role: .destructive) { stopping = true } }
                }
            }.formStyle(.grouped)
            .confirmationDialog(a.series == true ? "Stop recording “\(a.show ?? a.title)”?" : "Don’t record this one?", isPresented: $stopping, titleVisibility: .visible) {
                Button(a.series == true ? "Stop recording the series" : "Don’t record", role: .destructive) {
                    Task { if await model.attempt({ try await model.tell("unrecord", Unrec(sub: a.sub ?? "")) }) { model.notice = a.series == true ? "The series won’t record." : "It won’t record."; model.changes += 1; dismiss() } }
                }
            } message: { Text(a.series == true ? "Plex removes the whole series rule. What is already recorded stays." : "") }
            .confirmationDialog("Don’t record this one?", isPresented: $skipping, titleVisibility: .visible) {
                Button("Skip this one", role: .destructive) { Task { if await model.attempt({ try await model.tell("dvr/skip", Op(op: a.op ?? "")) }) { model.notice = "It won’t record this one."; model.changes += 1; dismiss() } } }
            } message: { Text("The rest of the series still records.") }
            .sheet(isPresented: $choices) { RecordChoicesSheet(guid: a.guid, series: true, name: a.show ?? a.title) }
            .sheet(isPresented: $changing) { RecordChoicesSheet(sub: a.sub, name: a.show ?? a.title) }
        }
    }
    func record(_ guid: String, _ series: Bool) {
        Task { if await model.attempt({ try await model.tell("record", Rec(guid: guid, series: series)) }) { model.notice = series ? "The series will record." : "It will record."; model.changes += 1; dismiss() } }
    }
}

// RecordingsView (the DVR page) is in DVR.swift.

struct PhotosView: View {
    @Environment(Model.self) private var model
    let query: [String: String]
    var title: String?
    @State private var whole = Whole<Photo>()
    @State private var open: PhotoAt?
    @State private var album: Photo?
    var body: some View {
        Loading(id: query) { whole.ask(model, "photos", query); try await whole.load() } show: { _ in
            PhotoGrid(whole: whole, words: true, album: { album = $0 }, show: { open = PhotoAt(id: $0) })
                .navigationDestination(item: $album) { PhotosView(query: ["key": $0.key], title: $0.title) }
                .sheet(item: $open) { p in Sheet(title: "Photos") { PhotoPager(whole: whole, at: p.id) } }
        }.navigationTitle(title ?? "Photos")
    }
}
/// The photo opened, by its place in the list.
struct PhotoAt: Identifiable { let id: Int }
struct PhotoPager: View {
    @Environment(Model.self) private var model
    @Environment(\.play) private var play
    @Environment(\.dismiss) private var dismiss
    let whole: Whole<Photo>
    @State var at: Int
    @State private var tries = 0
    var body: some View {
        let p = whole[at]
        AsyncImage(url: p.flatMap { model.image($0.thumb, "photo") }) { x in
            if let i = x.image { i.resizable().scaledToFit() }
            // One that fails is asked for again.
            else { ProgressView().task(id: x.error == nil) { if x.error != nil { try? await Task.sleep(for: .seconds(min(30, 1 + Double(tries) * 3))); if !Task.isCancelled { tries += 1 } } } }
        }
            .id("\(at) \(tries)")
            .frame(maxWidth: .infinity, maxHeight: .infinity).accessibilityLabel(p?.title ?? "")
            .gesture(DragGesture().onEnded { g in if abs(g.translation.width) > 50 { step(g.translation.width < 0 ? 1 : -1) } })
            .overlay { if let p, p.video == true { Button { dismiss(); play.f(.init(key: p.key)) } label: { Label("Play video", systemImage: "play.fill").padding(6) }.mainButton() } }
            .toolbar { ToolbarItemGroup { Button("Previous", systemImage: "chevron.left") { step(-1) }.keyboardShortcut(.leftArrow, modifiers: []); Button("Next", systemImage: "chevron.right") { step(1) }.keyboardShortcut(.rightArrow, modifiers: []) } }
            .onChange(of: at, initial: true) { whole.also = at }.onDisappear { whole.also = nil }
    }
    /// The next one that isn't an album.
    func step(_ n: Int) {
        var i = at + n
        while i >= 0, i < whole.total, whole[i]?.album == true { i += n }
        if i >= 0, i < whole.total { tries = 0; at = i }
    }
}

struct ArrView: View {
    @Environment(Model.self) private var model
    @State private var form: ArrApp?
    var body: some View {
        Loading { try await model.get("arr") as [ArrApp] } show: { l in
            List(l.filter(\.connected) + l.filter { !$0.connected }) { a in
                Section {
                    if let e = a.error, !e.isEmpty { Text(e).foregroundStyle(.red) }
                    ForEach(a.health, id: \.self) { Label($0, systemImage: "exclamationmark.triangle") }
                    ForEach(a.facts, id: \.self) { Text($0) }
                    if a.missing > 0 { Text("\(a.missing) missing") }
                    ForEach(a.queue, id: \.self) { q in VStack(alignment: .leading) { Text(q.title).lineLimit(2); ProgressView(value: min(1, max(0, q.done))); Text([q.status, q.left].filter { !$0.isEmpty }.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary) } }
                    if a.connected { ArrOrder(app: a, on: l.filter(\.connected)) { form = $0 } }
                    Button(a.connected ? "Change name or connection" : "Connect \(a.label)") { form = a }.accessibilityLabel(a.connected ? "Change \(a.label)" : "Connect \(a.label)")
                } header: { Text(a.label) }
            }.refreshable { model.changes += 1 }
        }
        .sheet(item: $form) { ArrForm(app: $0) }
    }
}

/// Plex's own library: look for new files, refresh it, tidy it up and change its settings.
struct ManageLibrary: View {
    @Environment(Model.self) private var model
    let library: Library
    struct Choice: Codable, Hashable { var value, title: String }
    struct Setting: Codable, Identifiable { var id, label, summary, kind, value: String; var options: [Choice] }
    struct Info: Codable { var title, doing: String; var folders: [String]; var busy: Bool; var progress: Int; var scanned: Double; var settings: [Setting] }
    struct Ask: Encodable { var `do`: String; var value = ""; var id = "" }
    struct Job: Identifiable { var id, title, about: String; var ask = "" }
    static let jobs = [
        Job(id: "scan", title: "Scan for new files", about: "Finds titles you added, moved or removed."),
        Job(id: "refresh", title: "Refresh all metadata", about: "Downloads posters, descriptions and ratings again. This can take hours.", ask: "Plex downloads everything in this library again, which can take hours."),
        Job(id: "analyze", title: "Analyze files", about: "Reads picture and sound details of each file again."),
        Job(id: "trash", title: "Empty trash", about: "Forgets titles whose files are gone. Your files aren’t touched.", ask: "Titles whose files are missing are removed from Plex, with their watch history. If a drive is disconnected, connect it first."),
    ]
    @State private var info: Info?
    @State private var problem = ""
    @State private var said = ""
    @State private var name = ""
    @State private var asking: Job?
    @State private var beat = 0
    private func act(_ what: String, _ done: String, value: String = "", id: String = "") {
        problem = ""
        Task {
            do { try await model.tell("library/\(library.id)", Ask(do: what, value: value, id: id)); said = done; beat += 1 }
            catch { problem = error.localizedDescription }
        }
    }
    private func start(_ j: Job) { act(j.id, j.id == "trash" ? "Trash emptied." : "Plex has started.") }
    var body: some View {
        Sheet(title: "Manage \(library.title)") {
            Form {
                if !problem.isEmpty { Text(problem).foregroundStyle(.red) }
                if let l = info {
                    Section {
                        if l.busy {
                            if l.progress > 0 { ProgressView(value: Double(l.progress), total: 100) { Text(l.doing.isEmpty ? "Working…" : l.doing) } } else { ProgressView { Text(l.doing.isEmpty ? "Working…" : l.doing) } }
                            Button("Stop") { act("stop", "Stopped.") }
                        } else { Text(!said.isEmpty ? said : l.scanned > 0 ? "Last looked for new files \(Date(timeIntervalSince1970: l.scanned).formatted(date: .abbreviated, time: .shortened))" : "Nothing is running.").foregroundStyle(.secondary) }
                    }
                    Section("Keep up to date") {
                        ForEach(Self.jobs) { j in
                            HStack { VStack(alignment: .leading) { Text(j.title); Text(j.about).font(.caption).foregroundStyle(.secondary) }; Spacer(); Button("Start") { if j.ask.isEmpty { start(j) } else { asking = j } }.accessibilityLabel(j.title) }
                        }
                    }
                    Section("Name") { HStack { TextField("Library name", text: $name); Button("Save") { act("rename", "Renamed in Plex. The menu follows in a moment.", value: name) }.disabled(name.trimmingCharacters(in: .whitespaces).isEmpty || name == l.title) } }
                    if !l.settings.isEmpty { Section("Settings in Plex") { ForEach(l.settings) { s in row(s) } } }
                    LibraryFoldersPart(id: library.id, title: l.title, start: l.folders) { beat += 1 }
                } else if problem.isEmpty { ProgressView() }
            }.formStyle(.grouped)
        }
        .frame(minWidth: 560, minHeight: 560)
        .alert(asking.map { $0.title + "?" } ?? "", isPresented: Binding(get: { asking != nil }, set: { if !$0 { asking = nil } }), presenting: asking) { j in Button("Start") { start(j) }; Button("Cancel", role: .cancel) {} } message: { Text($0.ask) }
        .task { do { let l: Info = try await model.get("library/\(library.id)"); info = l; name = l.title } catch { problem = error.localizedDescription } }
        .task(id: [beat, info?.busy == true ? 1 : 0]) {
            while info != nil, beat > 0 || info?.busy == true {
                try? await Task.sleep(for: .seconds(2.5))
                guard !Task.isCancelled else { return }
                guard var l: Info = try? await model.get("library/\(library.id)", ["brief": "1"]) else { continue }
                l.settings = info?.settings ?? []; info = l
                if !l.busy { return }
            }
        }
    }
    @ViewBuilder private func row(_ s: Setting) -> some View {
        let v = Binding(get: { info?.settings.first { $0.id == s.id }?.value ?? "" }, set: { n in if let i = info?.settings.firstIndex(where: { $0.id == s.id }) { info?.settings[i].value = n } })
        let saved = Binding(get: { v.wrappedValue }, set: { v.wrappedValue = $0; act("set", "Saved in Plex.", value: $0, id: s.id) })
        VStack(alignment: .leading) {
            switch s.kind {
            case "bool": Toggle(s.label, isOn: Binding(get: { saved.wrappedValue == "1" }, set: { saved.wrappedValue = $0 ? "1" : "0" }))
            case "choice": Picker(s.label, selection: saved) { ForEach(s.options, id: \.self) { Text($0.title).tag($0.value) } }
            default: TextField(s.label, text: v).onSubmit { act("set", "Saved in Plex.", value: v.wrappedValue, id: s.id) }
            }
            if !s.summary.isEmpty { Text(s.summary).font(.caption).foregroundStyle(.secondary) }
        }
    }
}

/// Which copy gets new titles, the order, and another copy of the same app.
struct ArrOrder: View {
    @Environment(Model.self) private var model
    let app: ArrApp, on: [ArrApp]
    let add: (ArrApp) -> Void
    private struct Order: Encodable { var order: [String] }
    private struct Def: Encodable { var def: [String: String] }
    private func save<B: Encodable>(_ b: B) { Task { if await model.attempt({ try await model.tell("arr/prefs", b) }) { model.changes += 1 } } }
    private func move(_ n: Int) { var l = on.map(\.name); guard let i = l.firstIndex(of: app.name), l.indices.contains(i + n) else { return }; l.swapAt(i, i + n); save(Order(order: l)) }
    var body: some View {
        let kind = app.kind ?? app.name, many = app.canAdd == true && on.filter { $0.kind == app.kind }.count > 1
        HStack {
            if many { if app.default == true { Text("New titles go here").foregroundStyle(.secondary) } else { Button("Send new titles here") { save(Def(def: [kind: app.name])) } } }
            if on.count > 1 {
                Button("Move \(app.label) up", systemImage: "arrow.up") { move(-1) }.labelStyle(.iconOnly).disabled(on.first?.name == app.name)
                Button("Move \(app.label) down", systemImage: "arrow.down") { move(1) }.labelStyle(.iconOnly).disabled(on.last?.name == app.name)
            }
            if let n = app.next, !n.isEmpty { Button("Add another \(kind.capitalized)") { add(ArrApp(name: n, kind: kind, title: "Another \(kind.capitalized)", connected: false, health: [], facts: [], queue: [], missing: 0)) } }
        }.buttonStyle(.borderless)
    }
}

struct ArrForm: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    let app: ArrApp
    @State private var address = ""
    @State private var key = ""
    @State private var busy = false
    @State private var problem = ""
    @State private var called = ""
    private struct Connect: Encodable { var name, url, key: String; var title: String? }
    private func send(_ url: String, _ done: String) {
        busy = true; problem = ""
        Task {
            do { try await model.tell("arr/connect", Connect(name: app.name, url: url, key: url.isEmpty ? "" : key, title: url.isEmpty || called.trimmingCharacters(in: .whitespaces).isEmpty || called == app.label ? nil : called.trimmingCharacters(in: .whitespaces))); model.notice = done; model.changes += 1; dismiss() }
            catch { problem = error.localizedDescription }
            busy = false
        }
    }
    var body: some View {
        let name = app.label
        Sheet(title: name, close: "Cancel") {
            Form {
                Section {
                    TextField("Name", text: $called, prompt: Text("Such as Radarr 4K"))
                    TextField("Address", text: $address, prompt: Text("http://192.168.1.20:8989")).autocorrectionDisabled()
                    SecureField("API key", text: $key, prompt: Text(app.connected ? "Key saved; needed again for a new address" : "API key"))
                } footer: { Text("The API key is in \(name) under Settings, General. It’s kept by your Frontarr server.") }
                if !problem.isEmpty { Text(problem).foregroundStyle(.red) }
                Button("Save") { send(address.trimmingCharacters(in: .whitespaces), "\(name) is connected.") }.disabled(busy || address.trimmingCharacters(in: .whitespaces).isEmpty)
                if app.connected { Button("Disconnect", role: .destructive) { send("", "\(name) was disconnected.") }.disabled(busy) }
            }.formStyle(.grouped)
        }
        .onAppear { address = app.url ?? ""; called = app.connected ? app.label : "" }
    }
}

struct MiniPlayer: View {
    @Environment(Model.self) private var model
    let more: () -> Void
    var body: some View {
        let s = model.sound
        HStack(spacing: 12) {
            Button(action: more) { HStack(spacing: 12) { Picture(path: s.info?.thumb, ratio: 1).frame(width: 42); VStack(alignment: .leading) { Text(s.info?.title ?? "").lineLimit(1).font(.subheadline.weight(.semibold)); Text(s.info?.artist ?? "").lineLimit(1).font(.caption).foregroundStyle(.secondary) } }.contentShape(.rect) }.buttonStyle(.plain).accessibilityHint("Shows the queue")
            Spacer()
            Button("Previous", systemImage: "backward.fill") { s.back() }
            Button(s.playing ? "Pause" : "Play", systemImage: s.playing ? "pause.fill" : "play.fill") { s.toggle() }.font(.title2)
            Button("Next", systemImage: "forward.fill") { s.go(1) }
        }.labelStyle(.iconOnly).buttonStyle(.borderless).padding(.horizontal, 14).padding(.vertical, 8).background(Color(hex: model.theme.panel.value))
    }
}

struct QueueView: View {
    @Environment(Model.self) private var model
    @State private var lyrics = false
    var body: some View {
        @Bindable var s = model.sound
        Sheet(title: "Now playing") {
            List {
                if let i = s.info {
                    Section {
                        VStack(spacing: 12) {
                            Picture(path: i.thumb, ratio: 1).frame(maxWidth: 240)
                            Text(i.title).font(.title3.bold()).multilineTextAlignment(.center)
                            Text([i.artist, i.album].compactMap { $0 }.joined(separator: " · ")).foregroundStyle(.secondary)
                            Slider(value: Binding(get: { min(s.time, i.duration / 1000) }, set: { s.seek($0) }), in: 0...max(1, i.duration / 1000)) { Text("Position") }.labelsHidden()
                            HStack { Text(clock(s.time)); Spacer(); Text(clock(i.duration / 1000)) }.font(.caption).monospacedDigit().foregroundStyle(.secondary)
                            HStack(spacing: 28) {
                                Button("Back 15 seconds", systemImage: "gobackward.15") { s.seek(max(0, s.time - 15)) }
                                Button(s.playing ? "Pause" : "Play", systemImage: s.playing ? "pause.circle.fill" : "play.circle.fill") { s.toggle() }.font(.system(size: 46))
                                Button("Forward 30 seconds", systemImage: "goforward.30") { s.seek(s.time + 30) }
                            }.labelStyle(.iconOnly).buttonStyle(.borderless).font(.title)
                            HStack { if i.audiobook == true { Picker("Speed", selection: $s.speed) { ForEach([0.8, 1, 1.25, 1.5, 1.75, 2], id: \.self) { Text("\($0.formatted())×").tag($0) } }.fixedSize() }; SleepPicker().fixedSize() }
                            if i.audiobook != true { MusicOptions(lyrics: $lyrics) }
                        }.frame(maxWidth: .infinity)
                    }
                    if lyrics, i.audiobook != true, s.queue.indices.contains(s.index) { Section("Lyrics") { LyricsView(key: s.queue[s.index].key, lyrics: i.lyrics) } }
                }
                Section("Queue") {
                    ForEach(Array(s.queue.enumerated()), id: \.offset) { i, c in Button { s.jump(i) } label: { HStack { if i == s.index { Image(systemName: "speaker.wave.2.fill").accessibilityLabel("Playing") }; Text(c.title); Spacer(); Text(c.show ?? "").foregroundStyle(.secondary).lineLimit(1) }.contentShape(.rect) }.buttonStyle(.plain) }
                        .onMove { from, to in let now = s.queue[s.index]; s.queue.move(fromOffsets: from, toOffset: to); s.index = s.queue.firstIndex(of: now) ?? 0 }
                        .onDelete { x in let gone = x.filter { $0 < s.index }.count; if !x.contains(s.index) { s.queue.remove(atOffsets: x); s.index -= gone } }
                }
            }
        }
    }
}
