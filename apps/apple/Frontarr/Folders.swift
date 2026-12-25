import SwiftUI

/// A library as its folders on disk.
struct FoldersView: View {
    @Environment(Model.self) private var model
    @Environment(\.play) private var play
    let library: Library
    struct Folder: Codable, Hashable, Identifiable { var title, key: String; var id: String { key } }
    struct Page: Codable { var folders: [Folder]; var items: [Card] }
    @State private var trail: [Folder] = []
    @State private var open: PhotoAt?
    @State private var shots = Whole<Photo>()
    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            ScrollView(.horizontal) {
                HStack(spacing: 6) {
                    Button(library.title) { trail = [] }.disabled(trail.isEmpty)
                    ForEach(trail.indices, id: \.self) { i in
                        Image(systemName: "chevron.right").font(.caption).foregroundStyle(.secondary).accessibilityHidden(true)
                        Button(trail[i].title) { trail = Array(trail.prefix(i + 1)) }.disabled(i == trail.count - 1)
                    }
                }.buttonStyle(.link).padding(.horizontal).padding(.vertical, 8)
            }.scrollIndicators(.hidden)
            Loading(id: trail) {
                let d: Page = try await model.get("folders", ["section": library.id, "key": trail.last?.key ?? ""])
                shots.set(d.items.filter { ["photo", "clip"].contains($0.type) }.map { Photo(key: $0.key, title: $0.title, thumb: $0.thumb, video: $0.type == "clip") })
                return d
            } show: { d in
                let titles = d.items.filter { !["photo", "clip"].contains($0.type) }
                ScrollView {
                    VStack(alignment: .leading, spacing: 18) {
                        Text("\(count(d.folders.count, "folder")), \(count(d.items.count, "title"))").font(.subheadline).foregroundStyle(.secondary).padding(.horizontal)
                        if !d.folders.isEmpty {
                            WholeAll(items: d.folders, look: .boxes(220, height: 40)) { _, f in
                                Button { trail.append(f) } label: { Label(f.title, systemImage: "folder").lineLimit(1).truncationMode(.middle).padding(.horizontal, 10).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading).background(.quaternary.opacity(0.5), in: .rect(cornerRadius: 8)).contentShape(.rect) }.buttonStyle(.plain).help(f.title)
                            }.padding(.horizontal)
                        }
                        if shots.total > 0 { WholeGrid(whole: shots, look: PhotoGrid<EmptyView>.look(false)) { i, p in PhotoTile(p: p, words: false) { open = PhotoAt(id: i) } }.padding(.horizontal) }
                        if !titles.isEmpty {
                            WholeAll(items: titles, look: .tiles(model.posterSize, ratio: titles.shape)) { _, c in
                                if c.plain == true { VStack(alignment: .leading, spacing: 4) { Picture(path: c.thumb, name: c.title); Text(c.title).font(.subheadline.weight(.semibold)).lineLimit(1); Text("Not copied yet").font(.caption).foregroundStyle(.secondary) }.help("Not in Frontarr’s copy yet").accessibilityElement(children: .combine) }
                                else { Poster(card: c) }
                            }.padding(.horizontal)
                        }
                        if d.folders.isEmpty, d.items.isEmpty { Text("This folder is empty.").foregroundStyle(.secondary).padding(.horizontal) }
                    }.padding(.vertical, 8)
                }
                .sheet(item: $open) { p in Sheet(title: "Photos") { PhotoPager(whole: shots, at: p.id) } }
            }.id(trail)
        }
    }
}

/// An album, photo or video as a square. A video plays when clicked.
struct PhotoTile: View {
    @Environment(\.play) private var play
    let p: Photo
    let words: Bool
    let open: () -> Void
    var body: some View {
        Button { if p.video == true { play.f(.init(key: p.key)) } else { open() } } label: {
            VStack(spacing: 4) {
                Picture(path: p.thumb, kind: "photo", name: p.album == true ? "Album" : p.title, ratio: 1)
                    .overlay { if p.video == true { Image(systemName: "play.circle.fill").font(.system(size: 34)).foregroundStyle(.white, .black.opacity(0.55)) } }
                if words, p.album == true { Text(p.title).font(.subheadline).lineLimit(1) }
            }.contentShape(.rect)
        }.buttonStyle(.plain).accessibilityLabel(p.video == true ? "Play video \(p.title)" : p.title)
    }
}
/// A page of them, with what is said above. words: there may be albums, which have a name under them.
struct PhotoGrid<Top: View>: View {
    let whole: Whole<Photo>
    let words: Bool
    let album: (Photo) -> Void
    let show: (Int) -> Void
    @ViewBuilder let top: Top
    var body: some View {
        WholeScroll(whole: whole, look: Self.look(words)) { i, p in PhotoTile(p: p, words: words) { if p.album == true { album(p) } else { show(i) } } } top: { top }
    }
    static func look(_ words: Bool) -> WholeLook { .tiles(120, ratio: 1, text: words ? 22 : 0) }
}
extension PhotoGrid where Top == EmptyView {
    init(whole: Whole<Photo>, words: Bool, album: @escaping (Photo) -> Void, show: @escaping (Int) -> Void) { self.init(whole: whole, words: words, album: album, show: show) { EmptyView() } }
}

/// A photo library: its albums, everything at once by when it was taken, or its folders.
struct PhotoLibraryView: View {
    @Environment(Model.self) private var model
    let library: Library
    @State private var view = "albums"
    @State private var year = ""
    @State private var month = ""
    @State private var kind = ""
    @State private var years: [String] = []
    @State private var whole = Whole<Photo>()
    @State private var open: PhotoAt?
    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Picker("Show", selection: $view) { Text("Albums").tag("albums"); Text("All photos").tag("all"); Text("Folders").tag("folders") }.pickerStyle(.segmented).labelsHidden().frame(maxWidth: 320)
                if view == "all" {
                    Picker("Year taken", selection: $year) { Text("Any year").tag(""); ForEach(years.contains(year) || year.isEmpty ? years : [year] + years, id: \.self) { Text($0).tag($0) } }.fixedSize()
                    Picker("Month taken", selection: $month) { Text("Any month").tag(""); ForEach(1...12, id: \.self) { Text(Calendar.current.monthSymbols[$0 - 1]).tag(String($0)) } }.fixedSize()
                    Picker("Kind", selection: $kind) { Text("Photos and videos").tag(""); Text("Photos").tag("photo"); Text("Videos").tag("video") }.fixedSize()
                }
                Spacer()
            }.labelsHidden().padding(.horizontal).padding(.vertical, 8)
            switch view {
            case "folders": FoldersView(library: library)
            case "all":
                PhotoGrid(whole: whole, words: false, album: { _ in }, show: { open = PhotoAt(id: $0) }) {
                    WholeProblem(text: whole.problem)
                    if whole.ready { Text(kind.isEmpty ? "\(whole.total.formatted()) photos and videos" : count(whole.total, kind)).font(.subheadline).foregroundStyle(.secondary).padding(.horizontal) } else if whole.problem == nil { ProgressView().frame(maxWidth: .infinity).padding() }
                    if whole.isEmpty { Text("Nothing matches. Try another year or month.").foregroundStyle(.secondary).padding() }
                }
                .sheet(item: $open) { p in Sheet(title: "Photos") { PhotoPager(whole: whole, at: p.id) } }
                .task(id: [year, month, kind, String(model.changes)]) {
                    // The years come from everything in the library, so a filter never hides them.
                    whole.ask(model, "photos", ["section": library.id, "flat": "1", "year": year, "month": month, "kind": kind]) { if let y = $0.years { years = y } }
                    await whole.keepLoading(model)
                }
                .onChange(of: [year, month, kind]) { whole.jump(to: 0) }
            default: PhotosView(query: ["section": library.id], title: library.title)
            }
        }
        // The same choice as on the web, kept per library.
        .onAppear { let p = model.prefs["library"]?[library.id]; view = p?["view"]?.read(String.self) == "all" ? "all" : "albums"; year = p?["year"]?.read(String.self) ?? ""; month = p?["month"]?.read(String.self) ?? ""; kind = p?["kind"]?.read(String.self) ?? "" }
        .onChange(of: [view, year, month, kind]) {
            guard view != "folders" else { return }
            var all = model.prefs["library"] ?? .object([:]), mine = all[library.id] ?? .object([:])
            mine["view"] = .of(view); mine["year"] = .of(year); mine["month"] = .of(month); mine["kind"] = .of(kind)
            all[library.id] = mine
            if all != model.prefs["library"] { model.keep("library", all) }
        }
    }
}
