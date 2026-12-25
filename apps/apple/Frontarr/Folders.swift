import SwiftUI

/// A library as its folders on disk.
struct FoldersView: View {
    @Environment(Model.self) private var model
    @Environment(\.play) private var play
    let library: Library
    struct Folder: Codable, Hashable { var title, key: String }
    struct Page: Codable { var folders: [Folder]; var items: [Card] }
    @State private var trail: [Folder] = []
    @State private var open: Photo?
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
            Loading(id: trail) { try await model.get("folders", ["section": library.id, "key": trail.last?.key ?? ""]) as Page } show: { d in
                let shots = d.items.filter { ["photo", "clip"].contains($0.type) }.map { Photo(key: $0.key, title: $0.title, thumb: $0.thumb, video: $0.type == "clip") }
                let titles = d.items.filter { !["photo", "clip"].contains($0.type) }
                ScrollView {
                    VStack(alignment: .leading, spacing: 18) {
                        Text("\(count(d.folders.count, "folder")), \(count(d.items.count, "title"))").font(.subheadline).foregroundStyle(.secondary).padding(.horizontal)
                        if !d.folders.isEmpty {
                            LazyVGrid(columns: [GridItem(.adaptive(minimum: 220), spacing: 10)], spacing: 10) {
                                ForEach(d.folders, id: \.self) { f in
                                    Button { trail.append(f) } label: { Label(f.title, systemImage: "folder").lineLimit(2).frame(maxWidth: .infinity, alignment: .leading).padding(10).background(.quaternary.opacity(0.5), in: .rect(cornerRadius: 8)).contentShape(.rect) }.buttonStyle(.plain)
                                }
                            }.padding(.horizontal)
                        }
                        if !shots.isEmpty { PhotoGrid(photos: shots, album: { _ in }, show: { open = $0 }) }
                        if !titles.isEmpty {
                            LazyVGrid(columns: [GridItem(.adaptive(minimum: model.posterSize), spacing: 14, alignment: .top)], spacing: 18) {
                                ForEach(titles) { c in
                                    if c.plain == true { VStack(alignment: .leading, spacing: 4) { Picture(path: c.thumb, name: c.title); Text(c.title).font(.subheadline.weight(.semibold)).lineLimit(1); Text("Not copied yet").font(.caption).foregroundStyle(.secondary) }.help("Not in Frontarr’s copy yet").accessibilityElement(children: .combine) }
                                    else { Poster(card: c) }
                                }
                            }.padding(.horizontal)
                        }
                        if d.folders.isEmpty, d.items.isEmpty { Text("This folder is empty.").foregroundStyle(.secondary).padding(.horizontal) }
                    }.padding(.vertical, 8)
                }
                .sheet(item: $open) { p in Sheet(title: "Photos") { PhotoPager(photos: shots, at: p) } }
            }.id(trail)
        }
    }
}

/// Albums, photos and videos as squares. A video plays when clicked.
struct PhotoGrid: View {
    @Environment(\.play) private var play
    let photos: [Photo]
    let album: (Photo) -> Void
    let show: (Photo) -> Void
    var body: some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 120), spacing: 10)], spacing: 10) {
            ForEach(photos) { p in
                Button { if p.album == true { album(p) } else if p.video == true { play.f(.init(key: p.key)) } else { show(p) } } label: {
                    VStack {
                        Picture(path: p.thumb, kind: "photo", name: p.album == true ? "Album" : p.title, ratio: 1)
                            .overlay { if p.video == true { Image(systemName: "play.circle.fill").font(.system(size: 34)).foregroundStyle(.white, .black.opacity(0.55)) } }
                        if p.album == true { Text(p.title).font(.subheadline).lineLimit(1) }
                    }
                }.buttonStyle(.plain).accessibilityLabel(p.video == true ? "Play video \(p.title)" : p.title)
            }
        }.padding(.horizontal)
    }
}

/// A photo library: its albums, everything at once by when it was taken, or its folders.
struct PhotoLibraryView: View {
    @Environment(Model.self) private var model
    let library: Library
    @State private var view = "albums"
    @State private var year = ""
    @State private var month = ""
    @State private var kind = ""
    @State private var every: [Photo]?
    @State private var open: Photo?
    private var years: [String] { Set((every ?? []).compactMap { p in p.taken.map { String($0.prefix(4)) } }.filter { $0.count == 4 && Int($0) != nil }).sorted(by: >) }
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
                Loading(id: [year, month, kind]) { try await load() } show: { l in
                    ScrollView {
                        Text(kind.isEmpty ? "\(l.count.formatted()) photos and videos" : count(l.count, kind)).font(.subheadline).foregroundStyle(.secondary).frame(maxWidth: .infinity, alignment: .leading).padding(.horizontal)
                        if l.isEmpty { Text("Nothing matches. Try another year or month.").foregroundStyle(.secondary).padding() }
                        PhotoGrid(photos: l, album: { _ in }, show: { open = $0 }).padding(.bottom)
                    }.sheet(item: $open) { p in Sheet(title: "Photos") { PhotoPager(photos: l, at: p) } }
                }.id([year, month, kind])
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
    private func load() async throws -> [Photo] {
        // The years come from everything in the library, so a filter never hides them.
        if every == nil { every = try await model.get("photos", ["section": library.id, "flat": "1"]) }
        if year.isEmpty, month.isEmpty, kind.isEmpty { return every ?? [] }
        return try await model.get("photos", ["section": library.id, "flat": "1", "year": year, "month": month, "kind": kind])
    }
}
