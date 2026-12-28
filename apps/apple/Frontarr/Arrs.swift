import SwiftUI

// The connected apps in full, the same as on the web: on a title's page what
// each copy (Radarr, "Radarr 4K") has of it, with monitor, search, choosing a
// release, quality, remove and subtitles; and the queue, calendar, missing
// and history of one copy or of all together. The server does the work.

private extension JSON {
    func s(_ k: String) -> String { self[k]?.text ?? "" }
    func n(_ k: String) -> Int { if case .number(let v)? = self[k] { Int(v) } else { 0 } }
    func d(_ k: String) -> Double { if case .number(let v)? = self[k] { v } else { 0 } }
    func b(_ k: String) -> Bool { self[k]?.flag ?? false }
    func list(_ k: String) -> [JSON] { if case .array(let l)? = self[k] { l } else { [] } }
    func words(_ k: String) -> [String] { list(k).compactMap(\.text) }
}
private func line(_ parts: [String]) -> String { parts.filter { !$0.isEmpty }.joined(separator: " · ") }

/// What "Choose a release" searches for.
struct ReleaseAsk: Identifiable { let id = UUID(); var app, title: String; var query: [String: String] }

struct ArrTitleBox: View {
    @Environment(Model.self) private var model
    let key: String
    @State private var info: JSON?
    @State private var ask: ReleaseAsk?
    @State private var subs: JSON?
    @State private var removing: JSON?
    @State private var busy = false
    private func load() async { info = try? await model.get("arr/title/" + key) }
    private func act(_ path: String, _ body: [String: JSON], _ said: String = "") {
        busy = true
        Task {
            if await model.attempt({ try await model.tell(path, JSON.object(body)) }), !said.isEmpty { model.notice = said }
            await load(); busy = false
        }
    }
    private var name: String { let i = info ?? .null; return line([i.s("show"), i.s("title")]) }
    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if let i = info, !i.list("apps").isEmpty {
                Text("In your apps").font(.title3.bold())
                ForEach(i.list("apps"), id: \.self) { x in GroupBox { app(x, i).frame(maxWidth: .infinity, alignment: .leading) } label: { Text(x.s("title")) } }
                ForEach(i.list("subs"), id: \.self) { x in GroupBox { subtitles(x).frame(maxWidth: .infinity, alignment: .leading) } label: { Text("Subtitles (\(x.s("title")))") } }
            }
        }
        .disabled(busy)
        .task(id: key) { await load() }
        .sheet(item: $ask) { a in Sheet(title: "Releases for " + a.title) { ReleasesView(ask: a) } }
        .sheet(isPresented: .init(get: { subs != nil }, set: { if !$0 { subs = nil } })) { if let x = subs { Sheet(title: "Subtitles for " + name) { SubtitlesView(sub: x) } } }
        .confirmationDialog("Remove from \(removing?.s("title") ?? "")?", isPresented: .init(get: { removing != nil }, set: { if !$0 { removing = nil } }), presenting: removing) { x in
            Button("Remove, keep the files") { remove(x, false) }
            Button("Remove and delete the files", role: .destructive) { remove(x, true) }
        } message: { x in Text("\(x.s("title")) stops looking for it. Deleting the files takes them off the disk and out of Plex, and can’t be undone.") }
    }
    private func remove(_ x: JSON, _ files: Bool) { act("arr/do", ["app": .string(x.s("name")), "do": .string("delete"), "id": .number(x.d("id")), "files": .bool(files)], "Removed from \(x.s("title")).") }

    @ViewBuilder private func app(_ x: JSON, _ i: JSON) -> some View {
        if !x.s("error").isEmpty { Text(x.s("error")).foregroundStyle(.red) }
        else if x.b("have") { has(x) }
        else { AddTo(app: x, info: i) { act("arr/add", $0, "Added to \(x.s("title")).") } }
    }
    @ViewBuilder private func has(_ x: JSON) -> some View {
        let kind = x.s("kind"), base: [String: JSON] = ["app": .string(x.s("name")), "id": .number(x.d("id"))]
        let whole = ["sonarr": "the show", "radarr": "the film", "lidarr": "the artist", "readarr": "the author"][kind] ?? "it"
        VStack(alignment: .leading, spacing: 10) {
            Text(line([x.b("monitored") ? "Monitored" : "Not monitored"] + x.words("facts"))).foregroundStyle(.secondary)
            if let p = x["part"], !p.s("what").isEmpty {
                let what = "this " + p.s("what"), id = String(p.n("id"))
                let args: [String: JSON] = p.s("what") == "episode" ? ["episodes": .array([.number(p.d("id"))])] : p.s("what") == "album" ? ["album": .number(p.d("id"))] : ["season": .number(p.d("season"))]
                let q = p.s("what") == "episode" ? ["episode": id] : p.s("what") == "album" ? ["album": id] : ["season": String(p.n("season"))]
                Text(line([what.prefix(1).uppercased() + what.dropFirst() + (p.b("monitored") ? ": monitored" : ": not monitored"), p.s("note")])).foregroundStyle(.secondary)
                Flow {
                    Button(p.b("monitored") ? "Stop monitoring \(what)" : "Monitor \(what)") { act("arr/do", base.merging(args) { $1 }.merging(["do": .string("monitor"), "on": .bool(!p.b("monitored"))]) { $1 }) }
                    Button("Search for \(what)") { act("arr/do", base.merging(args) { $1 }.merging(["do": .string("search")]) { $1 }, "\(x.s("title")) is searching.") }.buttonStyle(.borderedProminent)
                    Button("Choose a release") { ask = .init(app: x.s("name"), title: name, query: q.merging(["id": String(x.n("id"))]) { $1 }) }
                }
            }
            Flow {
                Button(x.b("monitored") ? "Stop monitoring \(whole)" : "Monitor \(whole)") { act("arr/do", base.merging(["do": .string("monitor"), "on": .bool(!x.b("monitored"))]) { $1 }) }
                Button("Search for \(whole)") { act("arr/do", base.merging(["do": .string("search")]) { $1 }, "\(x.s("title")) is searching.") }
                if kind == "radarr" { Button("Choose a release") { ask = .init(app: x.s("name"), title: name, query: ["id": String(x.n("id"))]) } }
                Picker("Quality in \(x.s("title"))", selection: .init(get: { x.n("profile") }, set: { v in act("arr/do", base.merging(["do": .string("profile"), "profile": .number(Double(v))]) { $1 }, "Quality changed in \(x.s("title")).") })) {
                    ForEach(x.list("profiles"), id: \.self) { Text($0.s("name")).tag($0.n("id")) }
                }.labelsHidden().fixedSize()
                Button("Remove…", role: .destructive) { removing = x }
            }
            if info?.s("type") == "show", !x.list("seasons").isEmpty {
                DisclosureGroup("Seasons") {
                    ForEach(x.list("seasons"), id: \.self) { s in
                        let label = s.n("season") == 0 ? "Specials" : "Season \(s.n("season"))"
                        HStack {
                            VStack(alignment: .leading) { Text(label); Text(line([s.b("monitored") ? "Monitored" : "Not monitored", "\(s.n("have")) of " + count(s.n("total"), "episode")])).font(.caption).foregroundStyle(.secondary) }
                            Spacer()
                            Button(s.b("monitored") ? "Stop monitoring" : "Monitor") { act("arr/do", base.merging(["do": .string("monitor"), "season": .number(s.d("season")), "on": .bool(!s.b("monitored"))]) { $1 }) }.accessibilityLabel((s.b("monitored") ? "Stop monitoring " : "Monitor ") + label)
                            Button("Search") { act("arr/do", base.merging(["do": .string("search"), "season": .number(s.d("season"))]) { $1 }, "\(x.s("title")) is searching.") }.accessibilityLabel("Search for " + label)
                            Button("Choose a release") { ask = .init(app: x.s("name"), title: name + " " + label.lowercased(), query: ["id": String(x.n("id")), "season": String(s.n("season"))]) }.accessibilityLabel("Choose a release for " + label)
                        }.padding(.vertical, 3)
                    }
                }
            }
        }
    }
    @ViewBuilder private func subtitles(_ x: JSON) -> some View {
        let base: [String: JSON] = ["app": .string(x.s("app")), "kind": .string(x.s("kind")), "id": .number(x.d("id")), "series": .number(x.d("series"))]
        VStack(alignment: .leading, spacing: 10) {
            if x.s("kind") == "series" {
                Text(x.n("count") > 0 ? "\(x.n("count")) episodes missing subtitles" : "No subtitles missing").foregroundStyle(.secondary)
                if x.n("count") > 0 { Button("Search for all missing") { act("arr/subs", base, "\(x.s("title")) is searching for the missing subtitles.") } }
            } else {
                let miss = x.list("missing")
                Text(line([x.words("have").isEmpty ? "Has none yet" : "Has " + x.words("have").joined(separator: ", "), miss.isEmpty ? "None missing" : "Missing " + miss.map(lang).joined(separator: ", ")])).foregroundStyle(.secondary)
                Flow {
                    ForEach(miss, id: \.self) { m in Button("Search and download \(lang(m))") { act("arr/subs", base.merging(["lang": .string(m.s("code")), "hi": .bool(m.b("hi")), "forced": .bool(m.b("forced"))]) { $1 }, "Searched. If one was found it is there now.") } }
                    Button("Choose by hand") { subs = x }
                }
            }
        }
    }
    private func lang(_ m: JSON) -> String { m.s("name") + (m.b("hi") ? " (for the deaf)" : "") + (m.b("forced") ? " (forced)" : "") }
}

/// Buttons side by side, onto a next line when they don't fit.
private struct Flow: Layout {
    var gap = 8.0
    private func place(_ width: Double, _ subs: Subviews) -> ([CGPoint], CGSize) {
        var x = 0.0, y = 0.0, row = 0.0, wide = 0.0, out: [CGPoint] = []
        for s in subs {
            let z = s.sizeThatFits(.unspecified)
            if x > 0, x + z.width > width { x = 0; y += row + gap; row = 0 }
            out.append(.init(x: x, y: y)); x += z.width + gap; row = max(row, z.height); wide = max(wide, x - gap)
        }
        return (out, .init(width: wide, height: y + row))
    }
    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize { place(proposal.width ?? .infinity, subviews).1 }
    func placeSubviews(in b: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        for (s, p) in zip(subviews, place(b.width, subviews).0) { s.place(at: .init(x: b.minX + p.x, y: b.minY + p.y), proposal: .unspecified) }
    }
}

private struct AddTo: View {
    let app: JSON, info: JSON
    let add: ([String: JSON]) -> Void
    @State private var profile = 0
    @State private var folder = 0
    @State private var now = true
    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Not in \(app.s("title"))." + (app.b("default") && info.list("apps").count > 1 ? " New titles here go to it." : "")).foregroundStyle(.secondary)
            if info.s("ref").isEmpty { Text("Plex doesn’t say which title this is. Add it from Add titles on the web page.").font(.callout).foregroundStyle(.secondary) } else {
                Flow {
                    Picker("Quality in \(app.s("title"))", selection: $profile) { ForEach(app.list("profiles"), id: \.self) { Text($0.s("name")).tag($0.n("id")) } }.labelsHidden().fixedSize()
                    Picker("Folder in \(app.s("title"))", selection: $folder) { ForEach(app.list("folders"), id: \.self) { Text($0.s("name")).tag($0.n("id")) } }.labelsHidden().fixedSize()
                    Toggle("Start searching for it", isOn: $now)
                    Button("Add to \(app.s("title"))") { add(["app": .string(app.s("name")), "q": .string(info.s("term")), "ref": .string(info.s("ref")), "profile": .number(Double(profile)), "folder": .number(Double(folder)), "search": .bool(now)]) }.disabled(profile == 0 || folder == 0)
                }
            }
        }.onAppear { profile = app.list("profiles").first?.n("id") ?? 0; folder = app.list("folders").first?.n("id") ?? 0 }
    }
}

private struct ReleasesView: View {
    @Environment(Model.self) private var model
    let ask: ReleaseAsk
    @State private var sent: Set<String> = []
    var body: some View {
        Loading { try await model.get("arr/releases", ask.query.merging(["app": ask.app]) { $1 }) as JSON } show: { d in
            let l = d.list("releases")
            if l.isEmpty { ContentUnavailableView("The indexers have nothing for this right now.", systemImage: "magnifyingglass") } else {
                List(l, id: \.self) { r in
                    HStack {
                        VStack(alignment: .leading, spacing: 3) {
                            Text(r.s("title"))
                            Text(line([r.s("quality"), r.s("size"), r.s("indexer"), count(r.n("age"), "day") + " old", r.s("protocol") == "torrent" ? count(r.n("seeders"), "seeder") : ""])).font(.caption).foregroundStyle(.secondary)
                            if r.b("rejected") { Text(line(r.words("why"))).font(.caption).foregroundStyle(.red) }
                        }
                        Spacer()
                        Button(sent.contains(r.s("guid")) ? "Sent" : r.b("rejected") ? "Get it anyway" : "Get this one") {
                            Task { if await model.attempt({ try await model.tell("arr/grab", JSON.object(["app": .string(ask.app), "guid": .string(r.s("guid")), "indexerId": .number(r.d("indexerId"))])) }) { sent.insert(r.s("guid")) } }
                        }.disabled(sent.contains(r.s("guid"))).accessibilityLabel("Get " + r.s("title"))
                    }
                }
            }
        }.frame(minWidth: 620, minHeight: 420)
    }
}

private struct SubtitlesView: View {
    @Environment(Model.self) private var model
    let sub: JSON
    @State private var got: Set<String> = []
    var body: some View {
        Loading { try await model.get("arr/subs/find", ["app": sub.s("app"), "kind": sub.s("kind"), "id": String(sub.n("id"))]) as JSON } show: { d in
            let l = d.list("found")
            if l.isEmpty { ContentUnavailableView("The providers have nothing for it.", systemImage: "captions.bubble") } else {
                List(l, id: \.self) { f in
                    HStack {
                        VStack(alignment: .leading) { Text(f.s("release").isEmpty ? f.s("provider") : f.s("release")); Text(line([f.s("lang"), f.b("hi") ? "for the deaf" : "", f.b("forced") ? "forced" : "", f.s("provider"), "match \(f.n("score"))"])).font(.caption).foregroundStyle(.secondary) }
                        Spacer()
                        Button(got.contains(f.s("subtitle")) ? "Downloaded" : "Get this one") {
                            Task { if await model.attempt({ try await model.tell("arr/subs/get", JSON.object(["app": .string(sub.s("app")), "kind": .string(sub.s("kind")), "id": .number(sub.d("id")), "series": .number(sub.d("series")), "provider": .string(f.s("provider")), "subtitle": .string(f.s("subtitle")), "format": .string(f.s("format")), "hi": .bool(f.b("hi")), "forced": .bool(f.b("forced"))])) }) { got.insert(f.s("subtitle")) } }
                        }.disabled(got.contains(f.s("subtitle")))
                    }
                }
            }
        }.frame(minWidth: 560, minHeight: 380)
    }
}

/// Queue, calendar, missing and history, of one copy or of all together.
struct ArrListsView: View {
    @Environment(Model.self) private var model
    @State private var what = "queue"
    @State private var app = ""
    /// Missing and history come in pages of 50; the next ones load as the end comes near.
    @State private var further: [JSON] = []
    @State private var ended = false
    @State private var loading = false
    @State private var beat = 0
    @State private var ask: ReleaseAsk?
    @State private var removing: JSON?
    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Picker("Show", selection: $what) { Text("Queue").tag("queue"); Text("Calendar").tag("calendar"); Text("Missing").tag("missing"); Text("History").tag("history") }.pickerStyle(.segmented).labelsHidden()
            Loading(id: asked) { let d: JSON = try await model.get("arr/list/" + what, ["app": app, "page": "1"]); further = []; ended = d.list("items").count < 50; return d } show: { d in
                VStack(alignment: .leading, spacing: 10) {
                    if d.list("apps").count > 1 { Picker("Which app", selection: $app) { Text("All together").tag(""); ForEach(d.list("apps"), id: \.self) { Text($0.s("title")).tag($0.s("name")) } }.fixedSize() }
                    ForEach(d.words("problems"), id: \.self) { Text($0).foregroundStyle(.red) }
                    if d.list("items").isEmpty { ContentUnavailableView(["queue": "Nothing is downloading.", "calendar": "Nothing is due in the next 30 days.", "missing": "Nothing monitored is missing."][what] ?? "Nothing has happened yet.", systemImage: "tray") }
                    else {
                        let l = d.list("items") + further
                        List {
                            ForEach(Array(l.enumerated()), id: \.offset) { i, r in row(r, d).onAppear { if i >= l.count - 15 { more(2 + further.count / 50) } } }
                            if paged, !ended { ProgressView().controlSize(.small).frame(maxWidth: .infinity).onAppear { more(2 + further.count / 50) } }
                        }
                    }
                    if paged { Text("\(d.n("total").formatted()) in all").foregroundStyle(.secondary) }
                }
            }.id(what + "/" + app) // another tab or app starts empty, never with the last one's titles
        }.frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading).padding()
        .task(id: what) { while what == "queue", !Task.isCancelled { try? await Task.sleep(for: .seconds(20)); if removing == nil, ask == nil, !Task.isCancelled { beat += 1 } } }
        .sheet(item: $ask) { a in Sheet(title: "Releases for " + a.title) { ReleasesView(ask: a) } }
        .confirmationDialog("Take this out of the queue?", isPresented: .init(get: { removing != nil }, set: { if !$0 { removing = nil } }), presenting: removing) { r in
            Button("Remove") { drop(r, false) }
            Button("Remove, and never take this release again") { drop(r, true) }
        } message: { Text(line([$0.s("title"), $0.s("sub")])) }
    }
    private var paged: Bool { what == "missing" || what == "history" }
    private var asked: String { "\(what)/\(app)/\(beat)" }
    /// The next page, asked for again until it comes.
    private func more(_ page: Int) {
        guard paged, !ended, !loading else { return }
        loading = true
        let mine = asked
        Task {
            for w in [1.0, 3, 8, 20, 40, 60, 60, 60] {
                guard mine == asked else { break }
                if let d: JSON = try? await model.get("arr/list/" + what, ["app": app, "page": String(page)]) {
                    if mine == asked { further += d.list("items"); ended = d.list("items").count < 50 }
                    break
                }
                try? await Task.sleep(for: .seconds(w))
            }
            loading = false
        }
    }
    private func drop(_ r: JSON, _ block: Bool) { Task { if await model.attempt({ try await model.tell("arr/queue/remove", JSON.object(["app": .string(r.s("app")), "id": .number(r.d("id")), "blocklist": .bool(block)])) }) { model.notice = "Removed from the queue."; beat += 1 } } }
    private func when(_ s: String, time: Bool) -> String {
        guard let t = (try? Date(s, strategy: .iso8601)) ?? (try? Date(s, strategy: .iso8601.year().month().day())) else { return "" }
        return time ? t.formatted(date: .abbreviated, time: .shortened) : dayText(t)
    }
    @ViewBuilder private func row(_ r: JSON, _ d: JSON) -> some View {
        let tag = app.isEmpty && d.list("apps").count > 1 ? r.s("appTitle") : ""
        HStack {
            VStack(alignment: .leading, spacing: 3) {
                if r.s("key").isEmpty { Text(r.s("title")).fontWeight(.medium) } else { NavigationLink(value: Card(key: r.s("key"), type: d.list("apps").first { $0.s("name") == r.s("app") }?.s("kind") == "sonarr" ? "show" : "movie", title: r.s("title"))) { Text(r.s("title")).fontWeight(.medium) } }
                if !r.s("sub").isEmpty { Text(r.s("sub")).font(.subheadline).foregroundStyle(.secondary) }
                if what == "queue" { ProgressView(value: min(1, max(0, r.d("done")))) }
                Text(line(what == "queue" ? ["\(Int((r.d("done") * 100).rounded()))%", r.s("status"), r.s("left").isEmpty ? "" : r.s("left") + " left", r.s("size"), r.s("client"), tag] : what == "history" ? [when(r.s("when"), time: true), r.s("said"), r.s("quality"), tag] : [when(r.s("when"), time: false), r.b("have") ? "On disk" : "", tag])).font(.caption).foregroundStyle(.secondary)
                if what == "history", !r.s("release").isEmpty { Text(r.s("release")).font(.caption).foregroundStyle(.secondary) }
                ForEach(r.words("why"), id: \.self) { Text($0).font(.caption).foregroundStyle(.red) }
            }
            Spacer()
            if what == "queue" { Button("Remove…") { removing = r }.accessibilityLabel("Remove \(r.s("title")) from the queue") }
            if what == "missing" {
                let part: [String: JSON] = r.n("episode") > 0 ? ["episodes": .array([.number(r.d("episode"))])] : r.n("album") > 0 ? ["album": .number(r.d("album"))] : [:]
                Button("Search") { Task { if await model.attempt({ try await model.tell("arr/do", JSON.object(["app": .string(r.s("app")), "do": .string("search"), "id": .number(r.d("series"))].merging(part) { $1 })) }) { model.notice = "\(r.s("appTitle")) is searching." } } }.accessibilityLabel("Search for " + r.s("title"))
                if !r.s("app").hasPrefix("readarr") { Button("Choose a release") { ask = .init(app: r.s("app"), title: line([r.s("title"), r.s("sub")]), query: ["id": String(r.n("series"))].merging(r.n("episode") > 0 ? ["episode": String(r.n("episode"))] : r.n("album") > 0 ? ["album": String(r.n("album"))] : [:]) { $1 }) }.accessibilityLabel("Choose a release for " + r.s("title")) }
            }
        }.padding(.vertical, 3)
    }
}
