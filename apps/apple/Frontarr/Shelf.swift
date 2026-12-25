import SwiftUI

// Audiobookshelf's books and podcasts, through BackTrackarr: its libraries in
// the sidebar, series, a book's chapters and bookmarks, a podcast's episodes.
// They play in the music player; the place goes back to Audiobookshelf (the
// owner's) or is kept in Frontarr (everyone else's). The same book in Plex is
// shown once, and its page lets you choose which one plays.

struct BookShelf: Codable {
    struct Library: Codable, Hashable { var id, name, kind: String }
    var libraries: [Library]
}
struct ShelfBook: Codable, Hashable, Identifiable {
    var id, kind, title: String
    var author, series, episodeTitle: String?
    var episodes: Int?
    var progress: Double?
    var done: Bool?
}
struct ShelfSeries: Codable, Hashable, Identifiable { var id, name: String; var count: Int; var cover: String?; var library: String? }
private struct ShelfList: Codable { var items: [ShelfBook]?; var series: [ShelfSeries]?; var total, pages: Int?; var plexOnly: [Card]?; var name: String? }
private struct ShelfPage: Codable {
    struct Series: Codable, Hashable { var id, name: String; var sequence: String? }
    struct Chapter: Codable, Hashable { var start, end: Double; var title: String }
    struct File: Codable, Hashable { var ino: String; var start, duration: Double }
    struct Episode: Codable, Hashable { var id, title, ino: String; var description, number: String?; var published: Double?; var duration: Double; var at: Double?; var done: Bool? }
    struct Mark: Codable, Hashable { var title: String; var time: Double }
    var id, kind, title, library: String
    var subtitle, author, narrator, year, description, plex: String?
    var duration, at, progress, bedtimeIn: Double?
    var done: Bool?
    var savesPlace: Bool
    var inSeries: [Series]?
    var chapters: [Chapter]?
    var tracks: [File]?
    var parts: [Episode]?
    var bookmarks: [Mark]?
}

/// One file of a book, or an episode, as the music player's queue holds it.
@MainActor struct ShelfPart {
    var item, episode, ino, title, author, album: String
    var start, length, total: Double
    var bedtimeIn: Double?
    static var all: [String: ShelfPart] = [:]
    static func same(_ a: String, _ b: String) -> Bool { guard let x = all[a], let y = all[b] else { return false }; return x.item == y.item && x.episode == y.episode }

    private struct Tell: Encodable { var item, episode, session, state: String; var time, duration, listened: Double; var device = "Mac" }
    private struct Told: Decodable { var session: String }
    private static var session = "", open = "", last = 0.0, playing = false
    private static var sending: Task<Void, Never>?
    /// Reports go one at a time, in order, so Audiobookshelf's session is opened once.
    static func tell(_ model: Model, _ p: ShelfPart, _ state: String, at: Double) {
        let key = p.item + "/" + p.episode, heard = playing && open == key && at > last && at - last < 60 ? at - last : 0
        let new = open != key
        open = key; last = at; playing = state == "playing"
        let before = sending
        sending = Task {
            await before?.value
            if new { session = "" }
            if let r: Told = try? await model.post("abs/place", Tell(item: p.item, episode: p.episode, session: session, state: state, time: at, duration: p.total, listened: heard)) { session = r.session }
        }
    }
}

private struct ShelfPoster: View {
    let book: ShelfBook
    var under: String?
    var body: some View {
        NavigationLink(value: book) {
            VStack(alignment: .leading, spacing: 4) {
                Picture(path: "abs:" + book.id, name: book.title, ratio: 1)
                    .overlay(alignment: .bottom) { if let p = book.progress, p > 0, book.done != true { ProgressView(value: min(1, p)).padding(4) } }
                    .overlay(alignment: .topTrailing) { if book.done == true { Image(systemName: "checkmark.circle.fill").padding(6).accessibilityLabel("Finished") } }
                Text(book.title).lineLimit(1).font(.subheadline.weight(.semibold))
                Text(under ?? book.episodeTitle ?? (book.kind == "podcast" ? "\(book.episodes ?? 0) episodes" : book.author ?? "")).lineLimit(1).font(.caption).foregroundStyle(.secondary)
            }.contentShape(.rect)
        }.buttonStyle(.plain).accessibilityElement(children: .combine)
    }
}

private struct ShelfGrid<Content: View>: View {
    @Environment(Model.self) private var model
    @ViewBuilder let content: Content
    var body: some View { LazyVGrid(columns: [GridItem(.adaptive(minimum: model.posterSize), spacing: 14, alignment: .top)], spacing: 18) { content }.padding(.horizontal) }
}

private struct SeriesPoster: View {
    let series: ShelfSeries
    let library: String
    var body: some View {
        NavigationLink(value: ShelfSeries(id: series.id, name: series.name, count: series.count, library: library)) {
            VStack(alignment: .leading, spacing: 4) {
                Picture(path: series.cover.flatMap { $0.isEmpty ? nil : "abs:" + $0 }, name: series.name, ratio: 1)
                Text(series.name).lineLimit(1).font(.subheadline.weight(.semibold))
                Text(series.count == 1 ? "1 book" : "\(series.count) books").font(.caption).foregroundStyle(.secondary)
            }.contentShape(.rect)
        }.buttonStyle(.plain)
    }
}

struct ShelfView: View {
    @Environment(Model.self) private var model
    let library: String
    @State private var tab = "books"
    @State private var sort = "title"
    @State private var show = ""
    @State private var text = ""
    @State private var search = ""
    @State private var page = 0
    private var podcasts: Bool { model.shelf.first { $0.id == library }?.kind == "podcast" }
    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                HStack {
                    if !podcasts { Picker("What to show", selection: $tab) { Text("Books").tag("books"); Text("Series").tag("series") }.pickerStyle(.segmented).labelsHidden().fixedSize() }
                    if tab == "books" {
                        Picker("Sort", selection: $sort) { Text("By title").tag("title"); Text("By author").tag("author"); Text("Newest first").tag("added"); Text("By year").tag("year"); Text("Longest first").tag("length") }.fixedSize()
                        Picker("Show", selection: $show) { Text("Everything").tag(""); Text("Started").tag("started"); Text("Not started").tag("new"); Text("Finished").tag("finished") }.fixedSize()
                    }
                }.padding(.horizontal)
                Loading(id: [tab, sort, show, search, String(page)] as [String]) { try await load() } show: { d in
                    VStack(alignment: .leading, spacing: 18) {
                        if let s = d.series, !s.isEmpty { ShelfGrid { ForEach(s) { SeriesPoster(series: $0, library: library) } } }
                        if let l = d.items, !l.isEmpty { ShelfGrid { ForEach(l) { ShelfPoster(book: $0) } } }
                        if (d.items ?? []).isEmpty, (d.series ?? []).isEmpty { ContentUnavailableView(search.isEmpty ? "Nothing here yet" : "Nothing found", systemImage: "books.vertical") }
                        if let n = d.pages, n > 1 {
                            HStack { Button("Earlier") { page -= 1 }.disabled(page == 0); Text("Page \(page + 1) of \(n)").foregroundStyle(.secondary); Button("Later") { page += 1 }.disabled(page >= n - 1) }.padding(.horizontal)
                        }
                        if let l = d.plexOnly, !l.isEmpty { Text("Only in Plex").font(.title2.bold()).padding(.horizontal); PosterGrid(cards: l) }
                    }
                }
            }.padding(.vertical)
        }
        .searchable(text: $text, prompt: "Search this library")
        .task(id: text) { try? await Task.sleep(for: .milliseconds(300)); if !Task.isCancelled, search != text { page = 0; search = text } }
        .onChange(of: [tab, sort, show]) { page = 0 }
    }
    private func load() async throws -> ShelfList {
        if !search.isEmpty { return try await model.get("abs/library/" + library, ["q": search]) }
        if tab == "series" { return try await model.get("abs/library/\(library)/series", ["page": String(page)]) }
        return try await model.get("abs/library/" + library, ["page": String(page), "sort": sort, "show": show, "plex": podcasts ? "" : "1"])
    }
}

struct ShelfSeriesView: View {
    @Environment(Model.self) private var model
    let series: ShelfSeries
    var body: some View {
        Loading(id: series) { try await model.get("abs/series/\(series.library ?? "")/\(series.id)") as ShelfList } show: { d in
            ScrollView { ShelfGrid { ForEach(d.items ?? []) { ShelfPoster(book: $0, under: $0.series) } }.padding(.vertical) }
        }.navigationTitle(series.name)
    }
}

struct BookView: View {
    @Environment(Model.self) private var model
    let id, name: String
    private struct Mark: Encodable { var item, episode, state: String }
    private struct PlexTitle: Decodable { var tracks: [Card]?; var resume: String? }
    var body: some View {
        Loading(id: id) { try await model.get("abs/item/" + id) as ShelfPage } show: { d in
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    HStack(alignment: .top, spacing: 24) { Picture(path: "abs:" + id, name: d.title, ratio: 1).frame(width: 220); about(d) }
                    if let l = d.bookmarks, !l.isEmpty { part("Bookmarks") { ForEach(l, id: \.self) { b in row(b.title.isEmpty ? "Bookmark" : b.title, clock(b.time), icon: "bookmark.fill") { play(d, at: b.time) } } } }
                    if let l = d.chapters, !l.isEmpty { part("Chapters") { ForEach(Array(l.enumerated()), id: \.offset) { i, c in
                        let here = started(d) && (d.at ?? 0) >= c.start && (d.at ?? 0) < c.end
                        row(c.title.isEmpty ? "Chapter \(i + 1)" : c.title, clock(c.end - c.start), icon: here ? "speaker.wave.2.fill" : nil) { play(d, at: here ? d.at ?? 0 : c.start) }
                    } } }
                    if d.kind == "podcast" { part("Episodes") { ForEach(d.parts ?? [], id: \.self) { e in episode(d, e) } } }
                }.padding().frame(maxWidth: .infinity, alignment: .leading)
            }
        }.navigationTitle(name)
    }
    private func started(_ d: ShelfPage) -> Bool { (d.at ?? 0) > 30 && d.done != true }
    @ViewBuilder private func about(_ d: ShelfPage) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(d.title).font(.largeTitle.bold())
            if let s = d.subtitle { Text(s).foregroundStyle(.secondary) }
            Text([d.author.map { "By " + $0 }, d.narrator.map { "Read by " + $0 }].compactMap { $0 }.joined(separator: " · "))
            ForEach(d.inSeries ?? [], id: \.self) { s in NavigationLink(value: ShelfSeries(id: s.id, name: s.name, count: 0, library: d.library)) { Text(s.name + ((s.sequence ?? "").isEmpty ? "" : ", book " + s.sequence!)) }.buttonStyle(.link) }
            Text([d.year, length((d.duration ?? 0) * 1000), d.done == true ? "Finished" : started(d) ? "\(Int((d.progress ?? 0) * 100))% heard" : nil].compactMap { $0 }.joined(separator: " · ")).foregroundStyle(.secondary)
            if d.kind != "podcast" {
                HStack {
                    if !(d.tracks ?? []).isEmpty {
                        Button(started(d) ? "Carry on at " + clock(d.at ?? 0) : d.done == true ? "Listen again" : "Play", systemImage: "play.fill") { play(d, at: started(d) ? d.at ?? 0 : 0) }.mainButton()
                        if started(d) { Button("Start over") { play(d, at: 0) } }
                    }
                    if let k = d.plex { Button("Play the Plex copy") { plex(k) } }
                    mark(d.done == true, "")
                }
                if let k = d.plex { NavigationLink("This book is in Plex too. Each copy keeps its own place.", value: Card(key: k, type: "album", title: d.title)).buttonStyle(.link) }
            }
            Text(d.savesPlace ? "Your place is kept in Audiobookshelf, so its own apps carry on where you stop here." : "Your place is kept in Frontarr. Audiobookshelf itself only knows the owner’s.").font(.caption).foregroundStyle(.secondary)
            if let t = d.description { Text(t).textSelection(.enabled).frame(maxWidth: 640, alignment: .leading) }
        }
    }
    private func part<V: View>(_ name: String, @ViewBuilder _ rows: () -> V) -> some View { VStack(alignment: .leading, spacing: 0) { Text(name).font(.title2.bold()).padding(.bottom, 8); rows() }.frame(maxWidth: 860, alignment: .leading) }
    private func row(_ title: String, _ time: String, icon: String?, _ act: @escaping () -> Void) -> some View {
        VStack(spacing: 0) { Button(action: act) { HStack { if let icon { Image(systemName: icon).foregroundStyle(.tint) }; Text(title); Spacer(); Text(time).monospacedDigit().foregroundStyle(.secondary) }.padding(.vertical, 9).contentShape(.rect) }.buttonStyle(.plain); Divider() }
    }
    private func episode(_ d: ShelfPage, _ e: ShelfPage.Episode) -> some View {
        let on = (e.at ?? 0) > 30 && e.done != true
        return VStack(spacing: 0) {
            HStack(alignment: .top) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(e.title).fontWeight(.semibold)
                    Text([e.published.map { Date(timeIntervalSince1970: $0).formatted(date: .abbreviated, time: .omitted) }, e.number, length(e.duration * 1000), e.done == true ? "Finished" : on ? clock(e.duration - (e.at ?? 0)) + " left" : nil].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary)
                    if let t = e.description, !t.isEmpty { Text(t).font(.caption).lineLimit(3).foregroundStyle(.secondary) }
                }
                Spacer()
                Button(on ? "Carry on" : "Play") { play(d, e, at: on ? e.at ?? 0 : 0) }.mainButton()
                mark(e.done == true, e.id)
            }.padding(.vertical, 10)
            Divider()
        }
    }
    private func mark(_ done: Bool, _ episode: String) -> some View {
        Button(done ? "Mark not finished" : "Mark finished") { Task { await model.attempt { try await model.tell("abs/place", Mark(item: id, episode: episode, state: done ? "unfinished" : "finished")); model.changes += 1 } } }
    }
    private func play(_ d: ShelfPage, _ e: ShelfPage.Episode? = nil, at: Double) {
        let files = e.map { [ShelfPage.File(ino: $0.ino, start: 0, duration: $0.duration)] } ?? d.tracks ?? []
        let total = e?.duration ?? max(d.duration ?? 0, files.last.map { $0.start + $0.duration } ?? 0)
        var cards: [Card] = []
        for (i, f) in files.enumerated() {
            let key = "abs|\(d.id)|\(e?.id ?? "")|\(i)", name = e?.title ?? (files.count > 1 ? "\(d.title), part \(i + 1) of \(files.count)" : d.title)
            ShelfPart.all[key] = ShelfPart(item: d.id, episode: e?.id ?? "", ino: f.ino, title: name, author: d.author ?? "", album: d.title, start: f.start, length: f.duration, total: total, bedtimeIn: d.bedtimeIn)
            cards.append(Card(key: key, type: "track", title: name, thumb: "abs:" + d.id, show: d.author))
        }
        let i = files.lastIndex { at >= $0.start } ?? 0
        guard files.indices.contains(i) else { return }
        model.sound.play(shelf: cards, at: i, from: at - files[i].start)
    }
    private func plex(_ key: String) {
        Task { await model.attempt {
            let t: PlexTitle = try await model.get("title/" + key)
            let l = t.tracks ?? []
            if l.isEmpty { model.notice = "Plex has no files for this one." } else { model.sound.play(l, at: l.firstIndex { $0.key == t.resume } ?? 0) }
        } }
    }
}
