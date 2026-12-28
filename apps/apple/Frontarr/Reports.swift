import Charts
import SwiftUI
import UniformTypeIdentifiers

// Reports and dashboards, worked out by BackTrackarr for whoever is looking:
// the owner sees everyone, anyone else their own plays. The dashboards (a
// name, dates, and panels in your order) are the ones the web page saves.

struct ReportData: Decodable {
    struct Row: Decodable { var name: String; var plays: Int; var hours: Double }
    struct Day: Decodable { var day: String; var plays: Int; var hours: Double }
    struct Top: Decodable { var title, kind: String; var year: Int?; var plays, people: Int; var hours: Double }
    struct Sent: Decodable { var name: String; var direct, repack, converted: Int }
    struct Item: Decodable { var title, kind, library: String; var year, count: Int?; var added: Double? }
    struct Added: Decodable { var movies, episodes, tracks: Int; var libraries: [Row]; var recent: [Item] }
    struct Never: Decodable { var movies, shows: Int; var items: [Item] }
    struct Report: Decodable {
        var plays, titles: Int; var hours: Double
        var people, libraries, devices, apps, streams: [Row]
        var days: [Day]; var byHour, byWeekday: [Int]; var top: [Top]; var streamsByPerson: [Sent]
        var added: Added; var never: Never
    }
    struct Room: Decodable { var name: String; var bytes: Double; var files: Int }
    struct Storage: Decodable { var bytes: Double; var files: Int; var libraries, qualities: [Room] }
    struct Disk: Decodable { var path: String; var free, total: Double }
    var from, to, user: String
    var everyone: Bool
    var unlinked: Bool?
    var people: [String]
    var report: Report
    var storage: Storage?
    var storageReady: Bool
    var disks: [Disk]
}

/// Text kept in variables isn't looked up by SwiftUI itself: L translates a
/// sentence, and one with values has {} where they go. Names of titles,
/// libraries and people are never passed through it.
func L(_ s: String, _ v: String...) -> String {
    let t = NSLocalizedString(s.replacingOccurrences(of: "{}", with: "%@"), comment: "")
    return v.isEmpty ? t : String(format: t, arguments: v)
}

struct ReportBoard: Codable, Equatable {
    var name = "Everything", range = "30"
    var from: String? = "", to: String? = ""
    var panels = ReportBoard.all.map(\.0)
    static let all = [("when", "When"), ("people", "By person"), ("libraries", "By library"), ("top", "Most watched"), ("devices", "By device"), ("clock", "Time of day and day of the week"),
                      ("streams", "Direct or converted"), ("never", "Never watched"), ("added", "Added"), ("storage", "Storage")]
    static let ranges = [("7", "Last 7 days"), ("30", "Last 30 days"), ("90", "Last 90 days"), ("year", "This year"), ("lastyear", "Last year"), ("all", "All time"), ("custom", "Choose dates…")]
    static func title(_ id: String) -> String { L(all.first { $0.0 == id }?.1 ?? id) }
    static let day: DateFormatter = { let f = DateFormatter(); f.locale = Locale(identifier: "en_US_POSIX"); f.dateFormat = "yyyy-MM-dd"; return f }()
    var dates: (String, String) {
        let now = Date(), cal = Calendar.current, y = cal.component(.year, from: now), today = Self.day.string(from: now)
        func ago(_ n: Int) -> String { Self.day.string(from: cal.date(byAdding: .day, value: -n, to: now) ?? now) }
        switch range {
        case "7": return (ago(6), today)
        case "90": return (ago(89), today)
        case "year": return ("\(y)-01-01", today)
        case "lastyear": return ("\(y - 1)-01-01", "\(y - 1)-12-31")
        case "all": return ("\(y - 20)-01-01", today)
        case "custom": if let from, let to, !from.isEmpty, !to.isEmpty { return (from, to) }
        default: break
        }
        return (ago(29), today)
    }
}
struct ReportBoards: Codable, Equatable { var boards: [ReportBoard] = [ReportBoard()]; var at: Int? = 0 }

struct CSVFile: FileDocument {
    static let readableContentTypes = [UTType.commaSeparatedText]
    var text = ""
    init(_ rows: [[String]]) {
        text = "\u{feff}" + rows.map { $0.map { $0.contains(where: { "\",\r\n".contains($0) }) ? "\"" + $0.replacingOccurrences(of: "\"", with: "\"\"") + "\"" : $0 }.joined(separator: ",") }.joined(separator: "\r\n") + "\r\n"
    }
    init(configuration: ReadConfiguration) throws {}
    func fileWrapper(configuration: WriteConfiguration) throws -> FileWrapper { FileWrapper(regularFileWithContents: Data(text.utf8)) }
}

struct ReportsView: View {
    @Environment(Model.self) private var model
    @State private var who = ""
    @State private var again = 0
    @State private var naming = "" // "new" or "rename" while asking for a name
    @State private var name = ""
    @State private var removing = false
    @State private var file: CSVFile?
    @State private var fileName = ""

    private var saved: ReportBoards {
        var s = model.prefs["reports"]?.read(ReportBoards.self) ?? ReportBoards()
        if s.boards.isEmpty { s.boards = [ReportBoard()] }
        for i in s.boards.indices { s.boards[i].panels.removeAll { id in !ReportBoard.all.contains { $0.0 == id } } }
        s.at = min(max(0, s.at ?? 0), s.boards.count - 1)
        return s
    }
    private var board: ReportBoard { let s = saved; return s.boards[s.at ?? 0] }
    private func change(_ f: (inout ReportBoards, Int) -> Void) { var s = saved; f(&s, s.at ?? 0); model.keep("reports", .of(s)) }
    private func edit(_ f: (inout ReportBoard) -> Void) { change { s, i in f(&s.boards[i]) } }

    var body: some View {
        let (from, to) = board.dates
        Loading(id: "\(from)/\(to)/\(who)/\(again)") { try await model.get("reports", ["from": from, "to": to, "who": who]) as ReportData } show: { d in
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    Text(saved.boards.count > 1 ? L("Reports: {}", board.name == "Everything" ? L(board.name) : board.name) : L("Reports")).font(.largeTitle.bold())
                    choices(d)
                    if d.unlinked == true { Text("BackTrackarr doesn’t know which plays are yours yet. Ask the owner to link you to your Plex name there.").foregroundStyle(.red) }
                    Text(d.everyone ? (d.user.isEmpty ? L("All plays, {} to {}.", nice(d.from), nice(d.to)) : L("{}’s plays, {} to {}.", model.person(d.user), nice(d.from), nice(d.to))) : L("Your plays, {} to {}.", nice(d.from), nice(d.to))).foregroundStyle(.secondary)
                    LazyVGrid(columns: [GridItem(.adaptive(minimum: 150))], alignment: .leading, spacing: 10) {
                        stat(d.report.plays.formatted(), L(d.report.plays == 1 ? "play" : "plays")); stat(d.report.hours.formatted(), L(d.report.hours == 1 ? "hour" : "hours")); stat(d.report.titles.formatted(), L(d.report.titles == 1 ? "film, show or artist" : "films, shows and artists"))
                    }
                    ForEach(Array(board.panels.enumerated()), id: \.element) { i, id in panel(id, i, d) }
                    if board.panels.isEmpty { Text("Every panel is hidden. Bring them back under Dashboard options.").foregroundStyle(.secondary) }
                }.padding().frame(maxWidth: 900, alignment: .leading).frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .alert(naming == "new" ? L("Name for the new dashboard") : L("New name"), isPresented: Binding(get: { !naming.isEmpty }, set: { if !$0 { naming = "" } })) {
            TextField("Name", text: $name)
            Button("Save") {
                let n = String(name.trimmingCharacters(in: .whitespaces).prefix(60)), new = naming == "new"
                if !n.isEmpty { change { s, i in if new { var b = s.boards[i]; b.name = n; s.boards.append(b); s.at = s.boards.count - 1 } else { s.boards[i].name = n } } }
            }
            Button("Cancel", role: .cancel) {}
        } message: { if naming == "new" { Text("Keeps these dates and panels, so you can come back to them.") } }
        .confirmationDialog(L("Remove the dashboard “{}”?", board.name), isPresented: $removing) {
            Button("Remove", role: .destructive) { change { s, i in if s.boards.count > 1 { s.boards.remove(at: i); s.at = 0 } } }
        } message: { Text("The plays themselves stay.") }
        .fileExporter(isPresented: Binding(get: { file != nil }, set: { if !$0 { file = nil } }), document: file, contentType: .commaSeparatedText, defaultFilename: fileName) { r in
            if case .failure(let e) = r { model.notice = e.localizedDescription }
        }
    }

    @ViewBuilder private func choices(_ d: ReportData) -> some View {
        let s = saved, b = board
        HStack {
            if s.boards.count > 1 {
                Picker("Dashboard", selection: Binding(get: { s.at ?? 0 }, set: { n in change { s, _ in s.at = n } })) { ForEach(s.boards.indices, id: \.self) { Text(s.boards[$0].name == "Everything" ? L("Everything") : s.boards[$0].name).tag($0) } }.fixedSize()
            }
            Picker("Dates", selection: Binding(get: { b.range }, set: { r in edit { b in if r == "custom" { (b.from, b.to) = b.dates }; b.range = r } })) { ForEach(ReportBoard.ranges, id: \.0) { Text(L($0.1)).tag($0.0) } }.fixedSize()
            if d.people.count > 1 { Picker("Person", selection: $who) { Text("Everyone").tag(""); ForEach(d.people, id: \.self) { Text(model.person($0)).tag($0) } }.fixedSize() }
            Menu("Dashboard options") {
                Button("Save as a new dashboard…") { name = ""; naming = "new" }
                Button("Rename…") { name = b.name; naming = "rename" }
                if s.boards.count > 1 { Button("Remove this dashboard…", role: .destructive) { removing = true } }
                let off = ReportBoard.all.filter { !b.panels.contains($0.0) }
                if !off.isEmpty { Section("Hidden panels") { ForEach(off, id: \.0) { p in Button(L("Show") + " " + L(p.1)) { edit { $0.panels.append(p.0) } } } } }
            }.fixedSize()
        }
        if b.range == "custom" {
            let (f, t) = b.dates, from = ReportBoard.day.date(from: f) ?? Date(), to = ReportBoard.day.date(from: t) ?? Date()
            HStack {
                DatePicker("From", selection: Binding(get: { from }, set: { x in edit { $0.from = ReportBoard.day.string(from: x); $0.to = t } }), in: ...to, displayedComponents: .date).fixedSize()
                DatePicker("to", selection: Binding(get: { to }, set: { x in edit { $0.to = ReportBoard.day.string(from: x); $0.from = f } }), in: from...max(from, Date()), displayedComponents: .date).fixedSize()
            }
        }
    }

    // ---- the panels ----
    @ViewBuilder private func panel(_ id: String, _ i: Int, _ d: ReportData) -> some View {
        if id != "people" || d.everyone || d.report.people.count > 1 {
            VStack(alignment: .leading, spacing: 8) {
                HStack {
                    Text(ReportBoard.title(id)).font(.title2.bold())
                    Spacer()
                    Menu {
                        let rows = csv(id, d).enumerated().map { $0.offset == 0 ? $0.element.map { L($0) } : $0.element }
                        Button("Save as CSV…") { fileName = "frontarr-\(id)-\(d.from)-to-\(d.to)"; file = CSVFile(rows) }.disabled(rows.count < 2)
                        Divider()
                        Button("Move up") { edit { $0.panels.swapAt(i, i - 1) } }.disabled(i == 0)
                        Button("Move down") { edit { $0.panels.swapAt(i, i + 1) } }.disabled(i >= board.panels.count - 1)
                        Button("Hide") { edit { $0.panels.removeAll { $0 == id } } }
                    } label: { Label(L("Options for {}", ReportBoard.title(id)), systemImage: "ellipsis.circle").labelStyle(.iconOnly) }.menuStyle(.button).buttonStyle(.plain).fixedSize()
                }
                content(id, d)
            }.padding(.top, 8)
        }
    }
    @ViewBuilder private func content(_ id: String, _ d: ReportData) -> some View {
        let r = d.report
        switch id {
        case "when":
            if r.days.isEmpty { nothing() } else {
                let o = overTime(d)
                Chart(o, id: \.0) { BarMark(x: .value("When", $0.0, unit: $0.2), y: .value("Plays", $0.1)).foregroundStyle(.tint) }.frame(height: 170)
            }
        case "people": plays(r.people.map { .init(name: model.person($0.name), plays: $0.plays, hours: $0.hours) })
        case "libraries": plays(r.libraries)
        case "top":
            if r.top.isEmpty { nothing() } else {
                let people = d.user.isEmpty && d.everyone
                table(["Title", "Kind", "Plays", "Hours"] + (people ? ["People"] : []), r.top.map { [titled($0.title, $0.year), kind($0.kind), $0.plays.formatted(), $0.hours.formatted()] + (people ? [$0.people.formatted()] : []) })
            }
        case "devices":
            plays(r.devices.map(known))
            if !r.apps.isEmpty { Text("By app").font(.headline).padding(.top, 6); plays(r.apps.map(known)) }
        case "clock":
            if r.plays == 0 { nothing() } else {
                Chart(Array(r.byHour.enumerated()), id: \.offset) { h, n in BarMark(x: .value("Hour", h), y: .value("Plays", n), width: .ratio(0.7)).foregroundStyle(.tint) }
                    .chartXScale(domain: -0.5...23.5).chartXAxis { AxisMarks(values: [0, 6, 12, 18]) { v in AxisValueLabel(hour(v.as(Int.self) ?? 0)) } }.frame(height: 130)
                Chart(Array(r.byWeekday.enumerated()), id: \.offset) { w, n in BarMark(x: .value("Day", L(YearView.days[w])), y: .value("Plays", n)).foregroundStyle(.tint) }.chartXScale(domain: YearView.days.map { L($0) }).frame(height: 130)
            }
        case "streams":
            let total = r.streams.reduce(0) { $0 + $1.plays }
            if total == 0 { Text("Nothing noted in these dates. BackTrackarr notes how each stream is sent while it plays, starting from the day it was updated to do so; older plays can’t be told apart.").foregroundStyle(.secondary) } else {
                lines(Self.sent.map { s in let n = r.streams.first { $0.name == s.0 }?.plays ?? 0; return (L(s.1), Double(n), "\(count(n, "stream")) · \(Int((Double(n) / Double(total) * 100).rounded()))%") })
                ForEach(Self.sent, id: \.0) { Text("\(Text(verbatim: L($0.1) + ":").bold()) \(Text(verbatim: L($0.2)))").font(.callout).foregroundStyle(.secondary) }
                if r.streamsByPerson.count > 1 { table(["Person", "As it is", "Repackaged", "Converted"], r.streamsByPerson.map { [model.person($0.name), $0.direct.formatted(), $0.repack.formatted(), $0.converted.formatted()] }) }
            }
        case "never":
            let n = r.never
            if n.items.isEmpty { Text("Everything has been played at least once.").foregroundStyle(.secondary) } else {
                let films = count(n.movies, "film"), shows = count(n.shows, "show")
                Text(d.user.isEmpty ? L("Nobody has played: {} and {}.", films, shows) : d.everyone ? L("Never played by {}: {} and {}.", model.person(d.user), films, shows) : L("You have never played: {} and {}.", films, shows))
                Text("The ones in the library longest come first. This doesn’t go by the dates above.").foregroundStyle(.secondary)
                if n.movies + n.shows > n.items.count { Text(L("Only the first {} are listed.", n.items.count.formatted())).foregroundStyle(.secondary) }
                table(["Title", "Kind", "Library", "In the library since"], n.items.map { [titled($0.title, $0.year), kind($0.kind), $0.library, date($0.added)] })
            }
        case "added":
            let a = r.added
            if a.movies + a.episodes + a.tracks == 0 { Text("Nothing was added in these dates.").foregroundStyle(.secondary) } else {
                Text(L("Added: {}.", [a.movies > 0 ? count(a.movies, "film") : nil, a.episodes > 0 ? count(a.episodes, "episode") : nil, a.tracks > 0 ? count(a.tracks, "song") : nil].compactMap { $0 }.joined(separator: ", ")))
                lines(a.libraries.map { ($0.name, Double($0.plays), $0.plays.formatted() + " " + L("added")) })
                if !a.recent.isEmpty { Text("Newest").font(.headline).padding(.top, 6); table(["Title", "Library", "Added"], a.recent.map { x in [titled(x.title, x.year) + (x.count.map { " · " + count($0, "episode") } ?? ""), x.library, date(x.added)] }) }
            }
        case "storage":
            if let s = d.storage, d.storageReady {
                Text(L("{} in {}, as Plex lists them. This doesn’t go by the dates above.", size(s.bytes), count(s.files, "file")))
                Text("By library").font(.headline); rooms(s.libraries)
                Text("By quality").font(.headline).padding(.top, 6); rooms(s.qualities)
                if !d.disks.isEmpty {
                    Text("Room left on the disks").font(.headline).padding(.top, 6)
                    lines(d.disks.map { ($0.path, ($0.total - $0.free) / $0.total, L("{} free of {}", size($0.free), size($0.total))) }, top: 1)
                    Text("The bar is how full each disk is, as Sonarr and Radarr see it.").foregroundStyle(.secondary)
                }
            } else {
                Text("Adding up the size of every file. This takes a minute the first time.")
                Button("Look again") { again += 1 }
            }
        default: EmptyView()
        }
    }
    static let sent = [("direct", "Sent as it is", "The file went to the device untouched. Best picture, least work for the server."), ("repack", "Repackaged", "Same picture and sound, put in a wrapper the device can open. Hardly any work."), ("converted", "Converted", "The server re-made the picture or sound while playing. Uses the most power, and can look worse.")]

    private func csv(_ id: String, _ d: ReportData) -> [[String]] {
        let r = d.report
        func rows(_ first: String, _ l: [ReportData.Row]) -> [[String]] { [[first, "Plays", "Hours"]] + l.map { [$0.name, "\($0.plays)", "\($0.hours)"] } }
        func items(_ l: [ReportData.Item], _ when: String) -> [[String]] { [["Title", "Year", "Kind", "Episodes", "Library", when]] + l.map { x in [x.title, x.year.map(String.init) ?? "", kind(x.kind), x.count.map(String.init) ?? "", x.library, x.added.map { ReportBoard.day.string(from: Date(timeIntervalSince1970: $0)) } ?? ""] } }
        switch id {
        case "when": return [["Day", "Plays", "Hours"]] + r.days.map { [$0.day, "\($0.plays)", "\($0.hours)"] }
        case "people": return rows("Person", r.people.map { .init(name: model.person($0.name), plays: $0.plays, hours: $0.hours) })
        case "libraries": return rows("Library", r.libraries)
        case "top": return [["Title", "Year", "Kind", "Plays", "Hours", "People"]] + r.top.map { x in [x.title, x.year.map(String.init) ?? "", kind(x.kind), "\(x.plays)", "\(x.hours)", "\(x.people)"] }
        case "devices": return [["Device or app", "Kind", "Plays", "Hours"]] + r.devices.map(known).map { [$0.name, L("Device"), "\($0.plays)", "\($0.hours)"] } + r.apps.map(known).map { [$0.name, L("App"), "\($0.plays)", "\($0.hours)"] }
        case "clock": return r.plays == 0 ? [] : [["When", "Plays"]] + r.byHour.enumerated().map { [hour($0.offset), "\($0.element)"] } + r.byWeekday.enumerated().map { [L(YearView.days[$0.offset]), "\($0.element)"] }
        case "streams": return [["Person", "Sent as it is", "Repackaged", "Converted"]] + r.streamsByPerson.map { [model.person($0.name), "\($0.direct)", "\($0.repack)", "\($0.converted)"] }
        case "never": return items(r.never.items, "In the library since")
        case "added": return items(r.added.recent, "Added")
        default:
            guard let s = d.storage else { return [] }
            return [["Library or quality", "Kind", "Bytes", "Files"]] + s.libraries.map { [$0.name, L("Library"), String(format: "%.0f", $0.bytes), "\($0.files)"] } + s.qualities.map { [$0.name, L("Quality"), String(format: "%.0f", $0.bytes), "\($0.files)"] }
        }
    }

    // ---- small pieces ----
    private func known(_ r: ReportData.Row) -> ReportData.Row { r.name == "Unknown" ? .init(name: L("Unknown"), plays: r.plays, hours: r.hours) : r }
    private func overTime(_ d: ReportData) -> [(Date, Int, Calendar.Component)] {
        let cal = Calendar.current, day = ReportBoard.day
        guard let start = day.date(from: board.range == "all" ? d.report.days[0].day : d.from), let end = day.date(from: d.to) else { return [] }
        let span = (cal.dateComponents([.day], from: start, to: end).day ?? 0) + 1, unit: Calendar.Component = span > 1100 ? .year : span > 62 ? .month : .day
        func bin(_ x: Date) -> Date { cal.dateInterval(of: unit, for: x)?.start ?? x }
        var n: [Date: Int] = [:], x = bin(start)
        while x <= end { n[x] = 0; guard let next = cal.date(byAdding: unit, value: 1, to: x) else { break }; x = next }
        for p in d.report.days { if let t = day.date(from: p.day) { n[bin(t), default: 0] += p.plays } }
        return n.sorted { $0.key < $1.key }.map { ($0.key, $0.value, unit) }
    }
    private func nothing() -> some View { Text("Nothing played in these dates.").foregroundStyle(.secondary) }
    private func stat(_ n: String, _ t: String) -> some View {
        VStack(alignment: .leading) { Text(n).font(.title.bold()); Text(t).foregroundStyle(.secondary) }
            .frame(maxWidth: .infinity, alignment: .leading).padding(12).background(.quaternary.opacity(0.5), in: RoundedRectangle(cornerRadius: 12))
    }
    @ViewBuilder private func plays(_ l: [ReportData.Row]) -> some View {
        if l.isEmpty { nothing() } else { lines(l.map { ($0.name, Double($0.plays), "\(count($0.plays, "play")) · \($0.hours.formatted()) h") }) }
    }
    private func rooms(_ l: [ReportData.Room]) -> some View { lines(l.map { ($0.name, $0.bytes, "\(size($0.bytes)) · \(count($0.files, "file"))") }) }
    private func lines(_ l: [(String, Double, String)], top: Double? = nil) -> some View {
        let most = top ?? max(1, l.map(\.1).max() ?? 1)
        return Grid(alignment: .leading, horizontalSpacing: 12, verticalSpacing: 8) {
            ForEach(Array(l.enumerated()), id: \.offset) { _, x in
                GridRow {
                    Text(x.0).lineLimit(1).truncationMode(.middle).frame(maxWidth: 240, alignment: .leading).help(x.0)
                    GeometryReader { g in ZStack(alignment: .leading) { Capsule().fill(.quaternary); Capsule().fill(.tint).frame(width: max(3, g.size.width * min(1, x.1 / most))) } }.frame(height: 9).accessibilityHidden(true)
                    Text(x.2).monospacedDigit().foregroundStyle(.secondary).fixedSize()
                }.accessibilityElement(children: .combine)
            }
        }
    }
    private func table(_ head: [String], _ rows: [[String]]) -> some View {
        Grid(alignment: .leading, horizontalSpacing: 18, verticalSpacing: 6) {
            GridRow { ForEach(head, id: \.self) { Text(L($0)).font(.callout.bold()).foregroundStyle(.secondary) } }
            Divider()
            ForEach(Array(rows.enumerated()), id: \.offset) { _, r in GridRow { ForEach(Array(r.enumerated()), id: \.offset) { i, t in Text(t).lineLimit(2).frame(maxWidth: i == 0 ? .infinity : nil, alignment: .leading) } } }
        }.textSelection(.enabled)
    }
    private func count(_ n: Int, _ one: String) -> String { "\(n.formatted()) \(L(n == 1 ? one : one + "s"))" }
    private func titled(_ t: String, _ y: Int?) -> String { if let y, y > 0 { "\(t) (\(String(y)))" } else { t } }
    private func kind(_ k: String) -> String { ["movie": L("Film"), "show": L("TV show"), "artist": L("Artist")][k] ?? "" }
    private func date(_ s: Double?) -> String { s.map { Date(timeIntervalSince1970: $0).formatted(date: .abbreviated, time: .omitted) } ?? "" }
    private func nice(_ s: String) -> String { ReportBoard.day.date(from: s)?.formatted(date: .abbreviated, time: .omitted) ?? s }
    private func size(_ n: Double) -> String { ByteCountFormatter.string(fromByteCount: Int64(n), countStyle: .file) }
    private func hour(_ h: Int) -> String { (Calendar.current.date(bySettingHour: h, minute: 0, second: 0, of: Date()) ?? Date()).formatted(date: .omitted, time: .shortened) }
}
