import SwiftUI

/// One of BackTrackarr's pages (History, Calendar, Year in review), read-only,
/// drawn from the blocks BackTrackarr sends. Links to its other pages open here.
struct BTPageView: View {
    @Environment(Model.self) private var model
    let start: String
    @State private var path: String?
    @State private var back: [String] = []
    struct Page: Decodable { var Blocks: [JSON]? }
    static let allowed = ["/", "/history", "/calendar", "/year", "/show"]
    static func ok(_ href: String) -> Bool {
        if href.hasPrefix("?") { return true } // a pager link: only the query, for the page shown
        let p = String(href.split(separator: "?", maxSplits: 1).first ?? "")
        return allowed.contains(p) || p.hasPrefix("/year/") || p.hasPrefix("/title/")
    }
    var here: String { path ?? start }
    var body: some View {
        if here.split(separator: "?").first == "/calendar" { BTCalendarView(path: Binding(get: { here }, set: { path = $0 })) }
        else { page }
    }
    var page: some View {
        Loading(id: here) { try await model.get("backtrackarr/page", ["path": here]) as Page } show: { d in
            ScrollView {
                VStack(alignment: .leading, spacing: 10) {
                    if !back.isEmpty { Button("← Back") { path = back.popLast() }.buttonStyle(.link) }
                    Blocks(list: d.Blocks ?? [], open: go)
                }.padding().frame(maxWidth: .infinity, alignment: .leading)
            }
            .environment(\.btHere, here).environment(\.btReplace, { path = $0 })
        }.onChange(of: start) { path = nil; back = [] }
    }
    func go(_ href: String) {
        guard Self.ok(href) else { return }
        back.append(here); path = href.hasPrefix("?") ? String(here.split(separator: "?", maxSplits: 1).first ?? "") + href : href
    }
}

private extension JSON {
    var str: String? { text }
    var list: [JSON] { if case .array(let a) = self { return a }; return [] }
    var num: Double? { if case .number(let n) = self { return n }; return nil }
}

private struct Blocks: View {
    let list: [JSON]
    let open: (String) -> Void
    var body: some View {
        ForEach(Array(list.enumerated()), id: \.offset) { _, b in block(b) }
    }
    func text(_ b: JSON) -> Text {
        guard case .array(let runs)? = b["runs"] else { return Text(b["text"]?.str ?? "") }
        return runs.reduce(Text("")) { acc, r in
            var t = Text(r["text"]?.str ?? "")
            if r["b"]?.flag == true { t = t.bold() }
            if r["i"]?.flag == true { t = t.italic() }
            if (r["cls"]?.str ?? "").contains("muted") { t = t.foregroundColor(.secondary) }
            return acc + t
        }
    }
    func links(_ b: JSON) -> [(String, String)] {
        (b["runs"]?.list ?? []).compactMap { r in
            guard let h = r["href"]?.str, BTPageView.ok(h) else { return nil }
            return (r["text"]?.str ?? h, h)
        }
    }
    @ViewBuilder func block(_ b: JSON) -> some View {
        let kids = b["children"]?.list ?? []
        switch b["t"]?.str ?? "" {
        case "h":
            let level = Int(b["level"]?.num ?? 2)
            text(b).font(level <= 1 ? .title.bold() : level == 2 ? .title2.bold() : .headline).padding(.top, 6).accessibilityAddTraits(.isHeader)
        case "p":
            let ls = links(b)
            if ls.isEmpty || ls.count == (b["runs"]?.list.count ?? 0) && ls.count > 1 {
                if ls.isEmpty { text(b).fixedSize(horizontal: false, vertical: true) }
                else { linkRow(ls) }
            } else {
                Button { open(ls[0].1) } label: { text(b).multilineTextAlignment(.leading) }.buttonStyle(.plain)
            }
        case "panel", "cell":
            VStack(alignment: .leading, spacing: 8) { Blocks(list: kids, open: open) }
                .padding(b["t"]?.str == "panel" ? 12 : 0)
                .background(b["t"]?.str == "panel" ? AnyShapeStyle(.quaternary.opacity(0.5)) : AnyShapeStyle(.clear), in: RoundedRectangle(cornerRadius: 10))
        case "details":
            DisclosureGroup(b["text"]?.str ?? "More") { VStack(alignment: .leading) { Blocks(list: kids, open: open) } }
        case "table":
            let head = (b["head"]?.list ?? []).compactMap { $0.str }
            VStack(alignment: .leading, spacing: 6) {
                if !head.isEmpty { Text(head.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary) }
                ForEach(Array((b["rows"]?.list ?? []).enumerated()), id: \.offset) { _, row in
                    HStack(alignment: .firstTextBaseline, spacing: 12) {
                        ForEach(Array(row.list.enumerated()), id: \.offset) { _, c in
                            VStack(alignment: .leading, spacing: 2) { Blocks(list: c["children"]?.list ?? [], open: open) }
                        }
                    }
                    Divider()
                }
            }
        case "list":
            ForEach(Array((b["items"]?.list ?? []).enumerated()), id: \.offset) { _, it in
                HStack(alignment: .firstTextBaseline) { Text("•"); VStack(alignment: .leading) { Blocks(list: it.list, open: open) } }
            }
        case "link":
            if let h = b["href"]?.str, BTPageView.ok(h) { Button(b["text"]?.str ?? b["label"]?.str ?? "Open") { open(h) } }
            else { Text(b["text"]?.str ?? "") }
        case "pre": Text(b["text"]?.str ?? "").font(.system(.body, design: .monospaced))
        case "hr": Divider()
        case "form": BTForm(b: b, open: open).id(b)
        default: EmptyView()
        }
    }
    func linkRow(_ ls: [(String, String)]) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack { ForEach(ls, id: \.1) { l in Button(l.0) { open(l.1) } } }
        }
    }
}

private struct BTHereKey: EnvironmentKey { static let defaultValue = "" }
private struct BTReplaceKey: EnvironmentKey { static let defaultValue: (String) -> Void = { _ in } }
fileprivate extension EnvironmentValues {
    var btHere: String { get { self[BTHereKey.self] } set { self[BTHereKey.self] = newValue } }
    var btReplace: (String) -> Void { get { self[BTReplaceKey.self] } set { self[BTReplaceKey.self] = newValue } }
}

/// A form on one of BackTrackarr's pages that only looks things up (History's search,
/// type and person, its page number). Forms that would change BackTrackarr aren't drawn.
private struct BTForm: View {
    let b: JSON
    let open: (String) -> Void
    @Environment(\.btHere) private var here
    @Environment(\.btReplace) private var replace
    @State private var vals: [String: String] = [:]
    @State private var ready = false
    static func flat(_ l: [JSON]) -> [JSON] { l.flatMap { x in x["t"]?.str == "field" || x["t"]?.str == "button" ? [x] : flat(x["children"]?.list ?? []) } }
    var target: String? {
        let a = (b["action"]?.str ?? "").isEmpty ? here : (b["action"]?.str ?? "")
        let p = String(a.split(separator: "?", maxSplits: 1).first ?? "")
        return (b["method"]?.str ?? "get").lowercased() == "get" && BTPageView.ok(p) ? p : nil
    }
    var body: some View {
        if target != nil {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(alignment: .center, spacing: 10) { items(b["children"]?.list ?? []) }.padding(.vertical, 2)
            }
            .onAppear {
                guard !ready else { return }
                for f in Self.flat(b["children"]?.list ?? []) where f["t"]?.str == "field" {
                    let name = f["name"]?.str ?? ""
                    if f["type"]?.str == "checkbox" { if f["checked"]?.flag == true { vals[name] = f["value"]?.str ?? "on" } }
                    else { vals[name] = f["value"]?.str ?? "" }
                }
                ready = true
            }
        }
    }
    func items(_ l: [JSON]) -> AnyView {
        AnyView(ForEach(Array(l.enumerated()), id: \.offset) { _, x in item(x) })
    }
    @ViewBuilder func item(_ x: JSON) -> some View {
        let name = x["name"]?.str ?? ""
        let text = Binding(get: { vals[name] ?? "" }, set: { vals[name] = $0 })
        switch (x["t"]?.str ?? "", x["type"]?.str ?? "") {
        case ("field", "hidden"): EmptyView()
        case ("field", "select"):
            Picker(x["label"]?.str ?? "", selection: Binding(get: { vals[name] ?? "" }, set: { vals[name] = $0; submit() })) {
                ForEach(Array((x["options"]?.list ?? []).enumerated()), id: \.offset) { _, o in Text(o["label"]?.str ?? "").tag(o["value"]?.str ?? "") }
            }.fixedSize()
        case ("field", "checkbox"):
            Toggle(x["label"]?.str ?? "", isOn: Binding(get: { vals[name] != nil }, set: { vals[name] = $0 ? (x["value"]?.str ?? "on") : nil; submit() }))
        case ("field", let t):
            if let l = x["label"]?.str, !l.isEmpty, x["placeholder"]?.str?.isEmpty == false || t == "number" { Text(l).foregroundStyle(.secondary) }
            TextField(x["placeholder"]?.str ?? x["label"]?.str ?? "", text: text).textFieldStyle(.roundedBorder)
                .frame(width: t == "number" ? 70 : 240).onSubmit(submit)
        case ("button", _): Button(x["text"]?.str ?? "Go", action: submit)
        default:
            if x["children"] != nil && !["panel", "details", "table", "list"].contains(x["t"]?.str ?? "") { items(x["children"]?.list ?? []) }
            else { Blocks(list: [x], open: open).fixedSize() }
        }
    }
    func submit() {
        guard let to = target else { return }
        let ok = CharacterSet.alphanumerics.union(.init(charactersIn: "-._~"))
        var q: [String] = []
        for f in Self.flat(b["children"]?.list ?? []) where f["t"]?.str == "field" {
            let name = f["name"]?.str ?? ""
            guard !name.isEmpty, let v = vals[name], !v.isEmpty else { continue }
            q.append(name + "=" + (v.addingPercentEncoding(withAllowedCharacters: ok) ?? v))
        }
        replace(to + (q.isEmpty ? "" : "?" + q.joined(separator: "&")))
    }
}

/// Auto-delete for one movie or show: set here, carried out by BackTrackarr. What is shown is what
/// BackTrackarr holds (AutoDelete.swift): read when the page opens and again after each save.
struct AutoDeleteBox: View {
    @Environment(Model.self) private var model
    let key, title: String
    let movie: Bool
    typealias Rule = AutoDeleteRule
    struct Info: Codable { var on: Bool?; var people: [String]?; var rules: [Rule]?; var names: [ShownName]?; var keep_in_playlists: Bool? }
    @State private var info: Info?
    /// The rules as BackTrackarr holds them; `info` is what is on screen, which may not be saved yet.
    @State private var held: [Rule] = []
    @State private var failed: String?
    @State private var again = 0
    @State private var reads = 0
    @State private var saving = false
    @State private var asking: Rule?
    @State private var saves = 0
    static let waits = [(0, "Straight away"), (5, "5 minutes"), (15, "15 minutes"), (30, "30 minutes"), (60, "1 hour"), (120, "2 hours"), (180, "3 hours"), (360, "6 hours"), (720, "12 hours"), (1440, "1 day")]
    var body: some View {
        VStack(alignment: .leading) {
            Color.clear.frame(height: 0)
            if let i = info, (i.rules ?? []).isEmpty {
                VStack(alignment: .leading, spacing: 10) {
                    Text("Auto-delete").font(.title3.bold()).accessibilityAddTraits(.isHeader)
                    Text(movie ? "BackTrackarr doesn’t find this title in Radarr, so auto-delete can’t be set for it here." : "BackTrackarr doesn’t find this title in Sonarr, so auto-delete can’t be set for it here.").foregroundStyle(.secondary)
                }
            } else if info == nil, let f = failed {
                // Not a silence: without this, a rule that couldn't be read looked like a title with no auto-delete.
                VStack(alignment: .leading, spacing: 10) {
                    Text("Auto-delete").font(.title3.bold()).accessibilityAddTraits(.isHeader)
                    Text("Auto-delete couldn’t be read from BackTrackarr just now.").foregroundStyle(.secondary)
                    Text(f).foregroundStyle(.secondary)
                    Button("Try again") { again += 1 }
                }
            } else if let i = info, let rules = i.rules, !rules.isEmpty {
                VStack(alignment: .leading, spacing: 10) {
                    Text("Auto-delete").font(.title3.bold()).accessibilityAddTraits(.isHeader)
                    Text("BackTrackarr deletes the files once everyone ticked has watched, after the wait." + (i.on == false ? " Auto-delete is switched off in BackTrackarr, so nothing is deleted until it is on." : "")).foregroundStyle(.secondary)
                    ForEach(rules.indices, id: \.self) { n in ruleView(n, many: rules.count > 1, people: i.people ?? []).id("\(n)/\(reads)") } // drawn afresh from each read, the wait's own choice too
                    if failed != nil { Text("BackTrackarr couldn’t be read again just now, so this is as it was a moment ago.").foregroundStyle(.secondary) }
                }
            }
        }
        .task(id: key + "/\(again)") { _ = await read() }
        .confirmationDialog(asking?.whole_series == true ? "Delete all of \(title), and take it out of Sonarr, once everyone ticked has watched every episode and the show has ended?" : "Delete \(title)'s files after watching?", isPresented: Binding(get: { asking != nil }, set: { if !$0 { asking = nil } }), titleVisibility: .visible) {
            Button(asking?.whole_series == true ? "Delete the whole show when finished" : "Delete after watching", role: .destructive) { if let r = asking { save(r) } }
        }
    }
    /// Reads what BackTrackarr holds and shows it. Nil when it couldn't be read; what is on screen then stays.
    @discardableResult func read() async -> Info? {
        do {
            let i: Info = try await model.get("backtrackarr/autodelete", ["key": key])
            info = i; held = i.rules ?? []; failed = nil; reads += 1
            if let n = i.names { model.moreNames = n }
            return i
        } catch { if !Task.isCancelled { failed = error.localizedDescription }; return nil }
    }
    func binding(_ n: Int) -> Binding<Rule> { Binding(get: { info!.rules![n] }, set: { info!.rules![n] = $0 }) }
    @ViewBuilder func ruleView(_ n: Int, many: Bool, people: [String]) -> some View {
        let r = binding(n)
        VStack(alignment: .leading, spacing: 8) {
            if many { Text("In " + r.wrappedValue.instance.replacingOccurrences(of: "_", with: " ")).bold() }
            Toggle("Delete after watching", isOn: r.enabled)
            if !movie && r.wrappedValue.whole_series != nil {
                Toggle("Delete the whole show when finished", isOn: Binding(get: { r.wrappedValue.whole_series == true }, set: { r.wrappedValue.whole_series = $0 }))
                Text("Takes the show out of Sonarr, with every file, once everyone ticked has watched every episode and the show has ended. Until then no episode is deleted, unless “Delete after watching” is on too.").font(.callout).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            }
            if people.isEmpty { Text("No one to choose yet.").foregroundStyle(.secondary) }
            else {
                Text("Once these have watched:").foregroundStyle(.secondary)
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 130), alignment: .leading)], alignment: .leading) {
                    ForEach(people, id: \.self) { p in
                        Toggle(model.person(p), isOn: Binding(get: { (r.wrappedValue.users ?? []).contains(p) }, set: { on in
                            var u = r.wrappedValue.users ?? []; u.removeAll { $0 == p }; if on { u.append(p) }; r.wrappedValue.users = u }))
                    }
                }
            }
            if !movie && r.wrappedValue.keep_last != nil {
                HStack {
                    Text("Always keep the newest")
                    TextField("How many", value: Binding(get: { r.wrappedValue.keep_last ?? 0 }, set: { r.wrappedValue.keep_last = min(500, max(0, $0)) }), format: .number)
                        .textFieldStyle(.roundedBorder).frame(width: 60).accessibilityLabel("Newest episodes to always keep")
                    Text("episodes (0: none)")
                }
            }
            if info?.keep_in_playlists == true { Text("Anything in a Plex playlist stays too.").foregroundStyle(.secondary) }
            // Nothing is sent until Save: said as soon as what is on screen differs from what BackTrackarr holds.
            if let h = held.first(where: { $0.id == r.wrappedValue.id }), autoDeleteUnsaved(held: h, shown: r.wrappedValue) {
                Text("Not saved yet. Press Save to send this to BackTrackarr.").bold().foregroundStyle(.tint)
            }
            HStack {
                WaitPicker(minutes: r.wait_minutes)
                Button(saving ? "Saving…" : "Save") {
                    let v = r.wrappedValue
                    if (v.enabled || v.whole_series == true) && (v.users ?? []).isEmpty { model.notice = "Tick who has to watch it first."; return }
                    if v.wait_minutes < 0 || v.wait_minutes > 525_600 { model.notice = "Choose a wait from 0 minutes up to a year."; return }
                    if v.enabled || v.whole_series == true { asking = v } else { save(v) }
                }.disabled(saving)
            }
            if r.wrappedValue.tagged == true { Text("Also chosen by its tag in " + (movie ? "Radarr." : "Sonarr.")).foregroundStyle(.secondary) }
            // An older BackTrackarr has no such list.
            if info?.keep_in_playlists != nil { WaitingFiles(instance: r.wrappedValue.instance, arrID: r.wrappedValue.arr_id, title: title, saved: saves) }
        }.padding(12).background(.quaternary.opacity(0.5), in: RoundedRectangle(cornerRadius: 10))
    }
    func save(_ r: Rule) {
        Task {
            saving = true; defer { saving = false }
            do {
                try await model.tell("backtrackarr/autodelete", r)
                // What BackTrackarr holds now is read back and shown: the switches follow it, not what was clicked.
                let now = (await read())?.rules?.first { $0.id == r.id }
                if now == nil, let n = held.firstIndex(where: { $0.id == r.id }) { held[n] = r } // it took the save; it just couldn't be read back
                saves += 1
                model.notice = autoDeleteSaid(title: title, sent: r, held: now, person: { model.person($0) })
            } catch { model.notice = error.localizedDescription }
        }
    }
}

/// One title's files that will be deleted, each with Keep.
private struct WaitingFiles: View {
    @Environment(Model.self) private var model
    let instance: String, arrID: Int, title: String, saved: Int
    struct File: Codable, Identifiable { var key: String; var item: String?; var due: Double; var kept: Bool; var id: String { key } }
    struct Answer: Codable { var on: Bool?; var files: [File]? }
    struct Change: Codable { var instance: String; var arr_id: Int; var key: String; var keep: Bool }
    @State private var answer: Answer?
    @State private var failed = false
    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Color.clear.frame(height: 0)
            if failed { Text("What is waiting to be deleted isn’t known right now.").foregroundStyle(.secondary) }
            else if let files = answer?.files, !files.isEmpty {
                Text(answer?.on == false ? "Would be deleted if auto-delete were on in BackTrackarr:" : "Waiting to be deleted:").foregroundStyle(.secondary)
                ForEach(files) { f in
                    HStack {
                        Text((f.item ?? "").isEmpty ? title : f.item!)
                        Text(f.kept ? "Kept" : f.due > Date().timeIntervalSince1970 ? "after " + Date(timeIntervalSince1970: f.due).formatted(date: .abbreviated, time: .shortened) : "at the next check").foregroundStyle(.secondary)
                        Button(f.kept ? "Allow again" : "Keep") { change(f) }
                    }
                }
            }
        }
        .task(id: saved) { await load() }
    }
    func load() async {
        do { answer = try await model.get("backtrackarr/autodelete/waiting", ["instance": instance, "arr_id": String(arrID)]); failed = false }
        catch { if !Task.isCancelled { failed = true } }
    }
    func change(_ f: File) {
        Task {
            do {
                try await model.tell("backtrackarr/autodelete/keep", Change(instance: instance, arr_id: arrID, key: f.key, keep: !f.kept))
                model.notice = f.kept ? "It can be deleted again" : "Kept: it won’t be deleted"
                await load()
            } catch { model.notice = error.localizedDescription }
        }
    }
}

/// The wait before auto-delete: a set choice up to a day, or any number of
/// minutes, hours or days.
private struct WaitPicker: View {
    @Binding var minutes: Int
    @State private var custom: Bool
    @State private var amount: Int
    @State private var unit: Int
    init(minutes: Binding<Int>) {
        _minutes = minutes
        let m = minutes.wrappedValue
        let preset = AutoDeleteBox.waits.contains { $0.0 == m }
        let u = [1440, 60, 1].first { m > 0 && m % $0 == 0 } ?? 1
        _custom = State(initialValue: !preset)
        _amount = State(initialValue: preset ? 1 : m / u)
        _unit = State(initialValue: preset ? 60 : u)
    }
    var body: some View {
        HStack {
            Picker("Then wait", selection: Binding(get: { custom ? -1 : minutes }, set: { v in
                if v < 0 { custom = true; minutes = amount * unit } else { custom = false; minutes = v } })) {
                ForEach(AutoDeleteBox.waits, id: \.0) { Text($0.1).tag($0.0) }
                Text("Custom…").tag(-1)
            }.frame(maxWidth: 260)
            if custom {
                TextField("How many", value: Binding(get: { amount }, set: { amount = max(0, $0); minutes = amount * unit }), format: .number)
                    .textFieldStyle(.roundedBorder).frame(width: 60)
                Picker("Unit", selection: Binding(get: { unit }, set: { unit = $0; minutes = amount * unit })) {
                    Text("minutes").tag(1); Text("hours").tag(60); Text("days").tag(1440)
                }.labelsHidden().fixedSize()
            }
        }
    }
}

/// BackTrackarr's Calendar: each day with what airs, comes out or releases.
struct BTCalendarView: View {
    @Environment(Model.self) private var model
    @Binding var path: String
    @State private var open: Card?
    struct Item: Decodable { var title: String; var detail, kind, what, from: String?; var at: Double?; var here, Mine: Bool? }
    struct Day: Decodable, Identifiable { var Date: String; var InMonth, Today: Bool?; var Items: [Item]?; var id: String { Date } }
    struct Both { var cal: Cal; var recs: Recordings? }
    struct Cal: Decodable { var Label, View, Prev, Next, Today, Month, Week, Problem: String?; var NoArr: Bool?; var Days: [Day]? }
    var mine: Bool { path.contains("mine=1") }
    func withMine(_ u: String?, _ on: Bool) -> String {
        guard let u, !u.isEmpty else { return path }
        let parts = u.split(separator: "?", maxSplits: 1)
        var q = (parts.count > 1 ? parts[1].split(separator: "&").map(String.init) : []).filter { !$0.hasPrefix("mine=") }
        if on { q.append("mine=1") }
        return String(parts[0]) + (q.isEmpty ? "" : "?" + q.joined(separator: "&"))
    }
    static let inDate: DateFormatter = { let f = DateFormatter(); f.dateFormat = "yyyy-MM-dd"; return f }()
    static let outDate: DateFormatter = { let f = DateFormatter(); f.setLocalizedDateFormatFromTemplate("EEEEdMMMM"); return f }()
    var body: some View {
        Loading(id: path) { Both(cal: try await model.get("backtrackarr/page", ["path": path, "data": "1"]), recs: model.me?.live == true ? try? await model.get("recordings") : nil) } show: { both in
            let d = both.cal
            // Your recordings go on the same days, beside what Sonarr and Radarr expect.
            let recs = Dictionary(grouping: both.recs?.scheduled ?? []) { Self.inDate.string(from: Date(timeIntervalSince1970: $0.begins)) }
            let days = (d.Days ?? []).filter { $0.InMonth != false && ($0.Today == true || !($0.Items ?? []).isEmpty || recs[String($0.Date.prefix(10))] != nil) }
            let week: String? = {
                guard (d.Days ?? []).contains(where: { $0.Today == true }), let t = d.Today else { return d.Week }
                let p = t.split(separator: "?", maxSplits: 1)
                let q = (p.count > 1 ? p[1].split(separator: "&").map(String.init) : []).filter { !$0.hasPrefix("view=") } + ["view=week"]
                return String(p[0]) + "?" + q.joined(separator: "&")
            }()
            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    Text(d.Label ?? "Calendar").font(.title.bold())
                    HStack {
                        Button("← Earlier") { path = withMine(d.Prev, mine) }
                        Button("Today") { path = withMine(d.Today, mine) }
                        Button("Later →") { path = withMine(d.Next, mine) }
                        Divider().frame(height: 18)
                        Picker("View", selection: Binding(get: { d.View ?? "month" }, set: { path = withMine($0 == "week" ? week : d.Month, mine) })) { Text("Month").tag("month"); Text("Week").tag("week") }.pickerStyle(.segmented).labelsHidden().frame(width: 160)
                        Toggle("★ Only mine", isOn: Binding(get: { mine }, set: { path = withMine(path, $0) })).toggleStyle(.button)
                    }
                    if let p = d.Problem, !p.isEmpty { Text(p).foregroundStyle(.red) }
                    if d.NoArr == true { Text("Connect Sonarr or Radarr in BackTrackarr to see what comes out.").foregroundStyle(.secondary) }
                    if days.isEmpty { Text("Nothing on these days.").foregroundStyle(.secondary) }
                    ForEach(days) { day in
                        VStack(alignment: .leading, spacing: 6) {
                            let date = Self.inDate.date(from: String(day.Date.prefix(10)))
                            Text((date.map { Self.outDate.string(from: $0) } ?? day.Date) + (day.Today == true ? " · today" : "")).font(.headline).foregroundStyle(day.Today == true ? AnyShapeStyle(.tint) : AnyShapeStyle(.primary))
                            let rs = recs[String(day.Date.prefix(10))] ?? []
                            if (day.Items ?? []).isEmpty && rs.isEmpty { Text("Nothing today.").foregroundStyle(.secondary) }
                            ForEach(rs, id: \.self) { a in
                                VStack(alignment: .leading, spacing: 2) {
                                    Label(a.show.flatMap { $0.isEmpty ? nil : $0 } ?? a.title, systemImage: "record.circle").bold()
                                    Text([a.season.map { "S\($0) E\(a.episode ?? 0)" } ?? "", Date(timeIntervalSince1970: a.begins).formatted(date: .omitted, time: .shortened), a.channel ?? "", "recording"].filter { !$0.isEmpty }.joined(separator: " · ")).font(.callout).foregroundStyle(.secondary)
                                }.frame(maxWidth: .infinity, alignment: .leading).padding(10).background(Color.red.opacity(0.18), in: RoundedRectangle(cornerRadius: 8))
                            }
                            ForEach(Array((day.Items ?? []).enumerated()), id: \.offset) { _, x in
                                Button { find(x.title) } label: {
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text((x.Mine == true ? "★ " : "") + x.title).bold()
                                        Text(line(x)).font(.callout).foregroundStyle(.secondary)
                                    }.frame(maxWidth: .infinity, alignment: .leading).padding(10)
                                        .background(.quaternary.opacity(0.5), in: RoundedRectangle(cornerRadius: 8)).contentShape(Rectangle())
                                }.buttonStyle(.plain)
                            }
                        }.padding(.top, 4)
                    }
                }.padding().frame(maxWidth: 800, alignment: .leading).frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .navigationDestination(item: $open) { DetailView(key: $0.key, name: $0.title).themed() }
    }
    func line(_ x: Item) -> String {
        var time = x.what ?? ""
        if let at = x.at, at > 0, x.kind == "episode" || x.what == "airs" { time = Date(timeIntervalSince1970: at).formatted(date: .omitted, time: .shortened) }
        return [x.detail ?? "", time, x.here == true ? "✓ ready" : ""].filter { !$0.isEmpty }.joined(separator: " · ")
    }
    func find(_ title: String) {
        Task {
            await model.attempt {
                let cs = (try await model.get("search", ["q": title]) as Cards).cards.filter { $0.type == "show" || $0.type == "movie" }
                if let hit = cs.first(where: { $0.title.lowercased() == title.lowercased() }) ?? cs.first { open = hit }
                else { model.notice = title + " isn't in Plex yet." }
            }
        }
    }
}
