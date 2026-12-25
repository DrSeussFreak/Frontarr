import SwiftUI
import UniformTypeIdentifiers

// Edit a title on Plex, as Plex's own "Edit" does (the owner only): details,
// tags and people, posters, backgrounds and logos, fixing the match, and the
// files (refresh, analyse, delete one). Everything saved is locked, so Plex
// keeps it when it refreshes.

struct MetaInfo: Decodable {
    struct Field: Decodable, Identifiable { var id, label, value: String; var locked: Bool; var long: Bool? }
    struct Tag: Codable, Hashable { var tag: String; var role: String? }
    struct TagList: Decodable, Identifiable { var id, label: String; var tags: [Tag]; var locked: Bool; var roles: Bool? }
    struct File: Decodable, Identifiable { var id: Int; var name: String?; var size: Double?; var resolution: String?; var container: String? }
    var key, type, title: String
    var year: Int?
    var fields: [Field]
    var tags: [TagList]?
    var canMatch, matched: Bool
    var art: Bool?
    var pictures: [String]?
    var files: [File]?
}
private struct PicChoice: Decodable, Identifiable { var url, src: String; var selected: Bool; var provider: String; var id: String { url } }
private struct MatchResult: Decodable, Identifiable { var guid, name: String; var year: Int; var score: Int; var src: String; var summary: String?; var id: String { guid } }
private struct OK: Decodable { var ok: Bool? }

struct EditTitle: View {
    @Environment(Model.self) private var model
    let card: Card
    @State private var info: MetaInfo?
    @State private var part = "words"
    @State private var changed = false
    var body: some View {
        Sheet(title: "Edit “\(card.title)”") {
            VStack(alignment: .leading, spacing: 12) {
                if let info {
                    Picker("What to change", selection: $part) { ForEach(parts(info), id: \.0) { Text($0.1).tag($0.0) } }.pickerStyle(.segmented).labelsHidden()
                    switch part {
                    case "tags": TagsPart(key: card.key, info: info, saved: reload)
                    case "poster", "art", "logo": PicturesPart(key: card.key, kind: part, saved: { changed = true })
                    case "match": MatchPart(key: card.key, info: info, saved: { changed = true })
                    case "tools": ToolsPart(key: card.key, info: info, saved: reload)
                    default: WordsPart(key: card.key, info: info, saved: reload)
                    }
                } else { ProgressView().frame(maxWidth: .infinity) }
            }.padding()
        }
        .frame(minWidth: 680, minHeight: 560)
        .task { await reload() }
        .onDisappear { if changed { model.changes += 1 } }
    }
    func parts(_ i: MetaInfo) -> [(String, String)] {
        let k = i.pictures ?? (i.art == true ? ["poster", "art"] : ["poster"])
        return [("words", "Details"), (i.tags?.isEmpty == false ? ("tags", "Tags & people") : nil), ("poster", "Poster"), (k.contains("art") ? ("art", "Background") : nil), (k.contains("logo") ? ("logo", "Logo") : nil),
                (i.canMatch ? ("match", "Fix match") : nil), ("tools", "Files & tools")].compactMap { $0 }
    }
    func reload() async { changed = true; await model.attempt { info = try await model.get("meta/" + card.key) } }
}

private struct WordsPart: View {
    @Environment(Model.self) private var model
    let key: String
    let info: MetaInfo
    let saved: () async -> Void
    @State private var values: [String: String] = [:]
    @State private var busy = false
    private struct Send: Encodable { var values: [String: String]?; var unlock: String? }
    var body: some View {
        Form {
            Text("What you change here is locked, so Plex keeps it when it refreshes. Unlock a field to let Plex fill it in again.").foregroundStyle(.secondary)
            ForEach(info.fields) { f in
                let b = Binding(get: { values[f.id] ?? f.value }, set: { values[f.id] = $0 })
                VStack(alignment: .leading, spacing: 4) {
                    HStack {
                        Text(f.label).font(.headline)
                        if f.locked { Text("Locked").font(.caption).padding(.horizontal, 6).overlay(Capsule().stroke(.secondary)); Button("Unlock") { Task { busy = true; if await model.attempt({ let _: OK = try await model.post("meta/" + key, Send(unlock: f.id)) }) { await saved() }; busy = false } }.buttonStyle(.link) }
                    }
                    if f.long == true { TextEditor(text: b).frame(minHeight: 110).font(.body) }
                    else { TextField(f.id == "originallyAvailableAt" ? "Like 1994-06-24" : f.label, text: b).labelsHidden() }
                }
            }
            HStack { Spacer(); Button("Save") { save() }.keyboardShortcut(.defaultAction).disabled(busy) }
        }.formStyle(.grouped)
    }
    func save() {
        let changed = values.filter { k, v in info.fields.first { $0.id == k }?.value != v }
        if changed.isEmpty { model.notice = "Nothing was changed."; return }
        Task { busy = true; if await model.attempt({ let _: OK = try await model.post("meta/" + key, Send(values: changed)) }) { values = [:]; await saved() }; busy = false }
    }
}

private struct TagsPart: View {
    @Environment(Model.self) private var model
    let key: String
    let info: MetaInfo
    let saved: () async -> Void
    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                Text("Saving a list locks it, so Plex keeps it when it refreshes. Unlock to let Plex fill it in again.").foregroundStyle(.secondary)
                ForEach(info.tags ?? []) { l in TagListEdit(key: key, list: l, saved: saved).id(l.id + l.tags.map(\.tag).joined()) }
            }.frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

private struct TagListEdit: View {
    @Environment(Model.self) private var model
    let key: String
    let list: MetaInfo.TagList
    let saved: () async -> Void
    @State private var have: [MetaInfo.Tag] = []
    @State private var name = ""
    @State private var role = ""
    @State private var busy = false
    private struct Send: Encodable { var field: String; var tags: [MetaInfo.Tag]?; var unlock: Bool? }
    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(list.label).font(.headline)
                if list.locked { Text("Locked").font(.caption).padding(.horizontal, 6).overlay(Capsule().stroke(.secondary)); Button("Unlock") { send(Send(field: list.id, unlock: true)) }.buttonStyle(.link) }
            }
            if have.isEmpty { Text("None").foregroundStyle(.secondary) }
            FlowTags(tags: have) { t in have.removeAll { $0 == t } }
            HStack {
                TextField(list.roles == true ? "Add a name" : "Add", text: $name).onSubmit(add).frame(maxWidth: 240)
                if list.roles == true { TextField("Part played", text: $role).onSubmit(add).frame(maxWidth: 200) }
                Button("Add", action: add)
                Spacer()
                Button("Save \(list.label.lowercased())") { add(); send(Send(field: list.id, tags: have)) }.disabled(busy)
            }
        }
        .onAppear { have = list.tags }
    }
    func add() {
        let v = name.trimmingCharacters(in: .whitespaces)
        guard !v.isEmpty else { return }
        if !have.contains(where: { $0.tag.lowercased() == v.lowercased() }) { have.append(.init(tag: v, role: role.isEmpty ? nil : role)) }
        name = ""; role = ""
    }
    private func send(_ b: Send) { Task { busy = true; if await model.attempt({ let _: OK = try await model.post("meta/" + key + "/tags", b) }) { model.notice = "\(list.label) saved to Plex."; await saved() }; busy = false } }
}

/// Names that wrap onto several lines, each with a button to take it away.
private struct FlowTags: View {
    let tags: [MetaInfo.Tag]
    let remove: (MetaInfo.Tag) -> Void
    var body: some View {
        let rows = stride(from: 0, to: tags.count, by: 4).map { Array(tags[$0..<min($0 + 4, tags.count)]) }
        VStack(alignment: .leading, spacing: 4) {
            ForEach(rows.indices, id: \.self) { i in
                HStack(spacing: 6) {
                    ForEach(rows[i], id: \.self) { t in
                        HStack(spacing: 2) {
                            Text(t.tag + (t.role.map { $0.isEmpty ? "" : " as \($0)" } ?? "")).lineLimit(1)
                            Button { remove(t) } label: { Image(systemName: "xmark.circle.fill") }.buttonStyle(.plain).accessibilityLabel("Take away \(t.tag)")
                        }.padding(.horizontal, 8).padding(.vertical, 2).overlay(Capsule().stroke(.secondary.opacity(0.6)))
                    }
                }
            }
        }
    }
}

private struct PicturesPart: View {
    @Environment(Model.self) private var model
    let key, kind: String
    let saved: () -> Void
    @State private var list: [PicChoice]?
    @State private var link = ""
    @State private var picking = false
    @State private var busy = false
    private struct Pick: Encodable { var url: String }
    var name: String { ["art": "background", "logo": "logo"][kind] ?? "poster" }
    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Button("Upload from this Mac…") { picking = true }
                Text("JPEG, PNG, WebP or GIF, up to 15 MB.").foregroundStyle(.secondary)
            }
            HStack {
                TextField("A picture’s web address, https://…", text: $link).onSubmit(fromLink)
                Button("Use this link", action: fromLink).disabled(busy || link.isEmpty)
            }
            ScrollView {
                if let list {
                    if list.isEmpty { Text("Plex has no other \(name)s for this title. Upload one, or paste a link.").foregroundStyle(.secondary) }
                    LazyVGrid(columns: [GridItem(.adaptive(minimum: kind == "poster" ? 120 : 200), spacing: 12)], spacing: 12) {
                        ForEach(list) { p in
                            Button { use(p) } label: {
                                VStack {
                                    AsyncImage(url: model.url(p.src)) { i in i.resizable().scaledToFit() } placeholder: { Color.secondary.opacity(0.15) }
                                        .aspectRatio(kind == "poster" ? 2 / 3 : 16 / 9, contentMode: .fit)
                                        .overlay { if p.selected { RoundedRectangle(cornerRadius: 6).stroke(.tint, lineWidth: 3) } }
                                    Text(p.selected ? "In use" : p.provider).font(.caption).lineLimit(1)
                                }
                            }.buttonStyle(.plain).disabled(busy).accessibilityLabel(p.selected ? "In use: \(p.provider)" : "Use this \(name): \(p.provider)")
                        }
                    }
                } else { ProgressView() }
            }
        }
        .task(id: kind) { await load() }
        .fileImporter(isPresented: $picking, allowedContentTypes: [.jpeg, .png, .webP, .gif]) { r in if case .success(let u) = r { upload(u) } }
    }
    func load() async { list = nil; await model.attempt { list = try await model.get("meta/\(key)/pictures", ["kind": kind]) } }
    func use(_ p: PicChoice) {
        guard !p.selected else { return }
        Task { busy = true; if await model.attempt({ let _: OK = try await model.post("meta/\(key)/pictures?kind=\(kind)", Pick(url: p.url)) }) { model.notice = "The new \(name) is in use."; saved() }; await load(); busy = false }
    }
    func fromLink() {
        let l = link.trimmingCharacters(in: .whitespaces)
        guard !l.isEmpty else { return }
        Task { busy = true; if await model.attempt({ let _: OK = try await model.post("meta/\(key)/link?kind=\(kind)", Pick(url: l)) }) { link = ""; model.notice = "Plex fetched it and uses it now."; saved() }; await load(); busy = false }
    }
    func upload(_ file: URL) {
        Task {
            busy = true
            defer { busy = false }
            let open = file.startAccessingSecurityScopedResource()
            defer { if open { file.stopAccessingSecurityScopedResource() } }
            guard let data = try? Data(contentsOf: file) else { model.notice = "That file couldn’t be read."; return }
            if data.count > 15 << 20 { model.notice = "That picture is too large. The limit is 15 MB."; return }
            let type = UTType(filenameExtension: file.pathExtension)?.preferredMIMEType ?? "image/jpeg"
            guard let u = model.url("/api/meta/\(key)/upload?kind=\(kind)") else { return }
            do { try await Lock.shared.beforeRisk() } catch { model.notice = error.localizedDescription; return }
            var r = URLRequest(url: u)
            r.httpMethod = "POST"; r.httpBody = data; r.setValue(type, forHTTPHeaderField: "Content-Type")
            do {
                let (d, resp) = try await URLSession.shared.data(for: r)
                if (resp as? HTTPURLResponse)?.statusCode != 200 { model.notice = (try? JSONDecoder().decode([String: String].self, from: d))?["error"] ?? "Uploading didn’t work."; return }
                model.notice = "Uploaded. Plex uses it now."; saved(); await load()
            } catch { model.notice = error.localizedDescription }
        }
    }
}

private struct MatchPart: View {
    @Environment(Model.self) private var model
    let key: String
    let info: MetaInfo
    let saved: () -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var title = ""
    @State private var year = ""
    @State private var list: [MatchResult]?
    @State private var unmatching = false
    private struct Choose: Encodable { var guid, name: String; var year: Int }
    private struct Empty: Encodable {}
    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(info.matched ? "Wrong title, poster or description? Search for the right one and choose it." : "This title isn’t matched yet. Search for it and choose the right one.").foregroundStyle(.secondary)
            HStack { TextField("Title", text: $title).onSubmit { Task { await search() } }; TextField("Year", text: $year).frame(width: 70); Button("Search") { Task { await search() } }.keyboardShortcut(.defaultAction) }
            ScrollView {
                if let list {
                    if list.isEmpty { Text("Nothing found. Try a shorter title, or no year.") }
                    ForEach(list) { m in
                        HStack(alignment: .top, spacing: 12) {
                            AsyncImage(url: model.url(m.src)) { i in i.resizable().scaledToFit() } placeholder: { Color.secondary.opacity(0.15) }.frame(width: 60, height: 90)
                            VStack(alignment: .leading) { Text(m.name + (m.year > 0 ? " (\(m.year))" : "")).bold(); Text("Score \(m.score)").font(.caption).foregroundStyle(.secondary); if let s = m.summary { Text(s).font(.caption).lineLimit(3) } }
                            Spacer()
                            Button("Choose") { Task { if await model.attempt({ let _: OK = try await model.post("meta/\(key)/match", Choose(guid: m.guid, name: m.name, year: m.year)) }) { model.notice = "Matched. Plex is getting the new details."; saved(); dismiss() } } }
                        }
                    }
                } else { ProgressView() }
            }
            if info.matched { Button("Unmatch…", role: .destructive) { unmatching = true } }
        }
        .task { title = info.title; year = (info.year ?? 0) > 0 ? String(info.year!) : ""; await search() }
        .confirmationDialog("Unmatch “\(info.title)”? Plex forgets its details, poster and description until you match it again. Your files aren’t touched.", isPresented: $unmatching) {
            Button("Unmatch", role: .destructive) { Task { if await model.attempt({ let _: OK = try await model.post("meta/\(key)/unmatch", Empty()) }) { saved(); dismiss() } } }
        }
    }
    func search() async { list = nil; await model.attempt { list = try await model.get("meta/\(key)/matches", ["title": title, "year": year]) }; if list == nil { list = [] } }
}

private struct ToolsPart: View {
    @Environment(Model.self) private var model
    let key: String
    let info: MetaInfo
    let saved: () async -> Void
    @State private var deleting: MetaInfo.File?
    @State private var typed = ""
    private struct Empty: Encodable {}
    private struct Gone: Encodable { var media: Int }
    var body: some View {
        Form {
            LabeledContent { Button("Refresh details") { Task { if await model.attempt({ let _: OK = try await model.post("refresh/" + key, Empty()) }) { model.notice = "Plex is fetching its details again." } } } } label: { Text("Plex fetches this title’s details and pictures again (locked fields stay).") }
            LabeledContent { Button("Analyse") { Task { if await model.attempt({ let _: OK = try await model.post("meta/\(key)/analyze", Empty()) }) { model.notice = "Plex is analysing the files." } } } } label: { Text("Plex looks at the files again: length, picture and sound.") }
            if let fs = info.files, !fs.isEmpty {
                Section("Files") {
                    ForEach(fs) { f in
                        LabeledContent {
                            Button("Delete file…", role: .destructive) { typed = ""; deleting = f }
                        } label: {
                            VStack(alignment: .leading) { Text(f.name ?? "File"); Text([f.resolution.map { Int($0) != nil ? $0 + "p" : $0 }, f.container?.uppercased(), f.size.map { fileSize($0) }].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary) }
                        }
                    }
                }
            }
        }.formStyle(.grouped)
        .sheet(item: $deleting) { f in
            VStack(alignment: .leading, spacing: 12) {
                Text("Delete \(f.name ?? "this file") from the disk?").font(.headline)
                Text("This can’t be undone. Plex can only do it when “Allow media deletion” is on in its settings. Type DELETE to go ahead.").foregroundStyle(.secondary)
                TextField("DELETE", text: $typed)
                HStack { Spacer(); Button("Keep it") { deleting = nil }.keyboardShortcut(.cancelAction)
                    Button("Delete", role: .destructive) { let id = f.id; deleting = nil; Task { if await model.attempt({ let _: OK = try await model.post("meta/\(key)/deletefile", Gone(media: id)) }) { model.notice = "Deleted."; await saved() } } }.disabled(typed != "DELETE") }
            }.padding().frame(width: 420)
        }
    }
}
