import SwiftUI

// The DVR: choices for recording a series or changing a rule, the DVR page
// (recording now, scheduled, series rules, recorded, failed), other showings
// for a clash, your channels, finding something in the guide, and one
// channel's list.

struct DVROptions: Codable {
    struct Setting: Codable, Hashable { var id, label, type, value: String; var options: [[String]]?; var more: Bool? }
    struct Choice: Codable, Hashable { var type: Int; var title: String; var series: Bool; var settings: [Setting]; var library, folder: Int }
    struct Folder: Codable, Hashable { var id: Int; var path: String }
    struct Library: Codable, Hashable { var id: Int; var title: String; var folders: [Folder] }
    var title: String?
    var choices: [Choice]
    var libraries: [Library]
}

private struct RecordBody: Encodable { var guid: String; var series: Bool; var prefs: [String: String] = [:]; var library = 0, folder = 0; var at: Double? = nil; var channel: String? = nil }
private struct RuleBody: Encodable { var sub: String; var prefs: [String: String]; var library, folder: Int }
private struct SubBody: Encodable { var sub: String }
private struct MoveBody: Encodable { var sub, after: String }
private struct OpBody: Encodable { var op: String }
private struct ChannelBody: Encodable { var id: String; var fav, hidden: Bool? }
struct MyChannels: Codable { var fav, hidden: [String] }

extension Model {
    @MainActor func setChannel(_ id: String, fav: Bool? = nil, hidden: Bool? = nil) async {
        if await attempt({ let _: MyChannels = try await post("guide/channel", ChannelBody(id: id, fav: fav, hidden: hidden)) }) { changes += 1 }
    }
}

func airingName(_ a: Airing) -> String { a.show ?? a.title }
func airingAbout(_ a: Airing) -> String {
    var l: [String] = []
    if a.show != nil, let s = a.season, let e = a.episode, s > 0, e > 0 { l.append("S\(s) E\(e)") }
    if let s = a.show, s != a.title { l.append(a.title) }
    if a.new == true { l.append("New") }
    if a.kind == "film" { l.append("Film") }
    return l.joined(separator: " · ")
}
func channelName(_ a: Airing) -> String {
    let c = a.channel ?? "", n = a.number ?? ""
    return !n.isEmpty && c.hasPrefix(n + " ") ? c : [n, c].filter { !$0.isEmpty }.joined(separator: " ")
}
func dayTime(_ t: Double) -> String {
    let d = Date(timeIntervalSince1970: t), cal = Calendar.current
    let day = cal.isDateInToday(d) ? "Today" : cal.isDateInTomorrow(d) ? "Tomorrow" : d.formatted(.dateTime.weekday(.abbreviated).month(.abbreviated).day())
    return day + " " + d.formatted(date: .omitted, time: .shortened)
}

/// The choices for recording a series (guid) or for changing a rule (sub).
struct RecordChoicesSheet: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    var guid: String?
    var sub: String?
    var series = true
    var name: String
    @State private var values: [String: String] = [:]
    @State private var library = 0
    @State private var folder = 0
    @State private var stopping = false
    var body: some View {
        Sheet(title: sub != nil ? "Change “\(name)”" : series ? "Record the series: \(name)" : "Record \(name)", close: "Cancel") {
            Loading { try await model.get("dvr/options", sub != nil ? ["sub": sub!] : ["guid": guid ?? ""]) as DVROptions } show: { o in
                if let c = o.choices.first(where: { sub != nil || $0.series == series }) {
                    Form {
                        Section { ForEach(c.settings.filter { $0.more != true }, id: \.self) { s in setting(s) } } footer: { if sub == nil { Text(series ? "Every episode that comes on, with these choices. You can change them later on the DVR page." : "Just this showing.") } }
                        if !o.libraries.isEmpty {
                            Section("Where it goes") {
                                Picker("Library", selection: $library) { ForEach(o.libraries, id: \.id) { Text($0.title).tag($0.id) } }
                                if let l = o.libraries.first(where: { $0.id == library }) { Picker("Folder", selection: $folder) { ForEach(l.folders, id: \.id) { Text($0.path).tag($0.id) } } }
                            }
                        }
                        let more = c.settings.filter { $0.more == true }
                        if !more.isEmpty { Section("More choices") { ForEach(more, id: \.self) { s in setting(s) } } }
                        Section {
                            Button(sub != nil ? "Save" : series ? "Record the series" : "Record") { save(c) }.mainButton()
                            if sub != nil { Button("Stop recording it", role: .destructive) { stopping = true } }
                        }
                    }.formStyle(.grouped)
                    .onAppear { if library == 0 { library = c.library; folder = c.folder; if !o.libraries.contains(where: { $0.id == library }) { library = o.libraries.first?.id ?? 0 } } }
                    .onChange(of: library) { if let l = o.libraries.first(where: { $0.id == library }), !l.folders.contains(where: { $0.id == folder }) { folder = l.folders.first?.id ?? 0 } }
                    .confirmationDialog("Stop recording “\(name)”?", isPresented: $stopping, titleVisibility: .visible) {
                        Button("Stop recording it", role: .destructive) { Task { if await model.attempt({ try await model.tell("unrecord", SubBody(sub: sub ?? "")) }) { model.notice = "“\(name)” won’t record any more."; model.changes += 1; dismiss() } } }
                    } message: { Text("What is already recorded stays.") }
                } else { ContentUnavailableView(series ? "Plex can only record this one showing, not a series." : "Plex can’t record this.", systemImage: "record.circle") }
            }
        }
    }
    func binding(_ s: DVROptions.Setting) -> Binding<String> { Binding(get: { values[s.id] ?? s.value }, set: { values[s.id] = $0 }) }
    @ViewBuilder func setting(_ s: DVROptions.Setting) -> some View {
        if let opts = s.options {
            Picker(s.label, selection: binding(s)) { ForEach(opts, id: \.self) { o in Text(o.count > 1 ? o[1] : o[0]).tag(o[0]) } }
        } else if s.type == "bool" {
            Toggle(s.label, isOn: Binding(get: { (values[s.id] ?? s.value) == "true" }, set: { values[s.id] = $0 ? "true" : "false" }))
        } else if s.type == "int" {
            Stepper("\(s.label): \(values[s.id] ?? s.value)", value: Binding(get: { Int(values[s.id] ?? s.value) ?? 0 }, set: { values[s.id] = String($0) }), in: 0...180)
        } else { TextField(s.label, text: binding(s)) }
    }
    func save(_ c: DVROptions.Choice) {
        let prefs = values.filter { k, v in c.settings.first { $0.id == k }?.value != v }
        Task {
            let ok = await model.attempt {
                if let sub { try await model.tell("dvr/rule", RuleBody(sub: sub, prefs: prefs, library: library, folder: folder)) }
                else { try await model.tell("record", RecordBody(guid: guid ?? "", series: series, prefs: prefs, library: library, folder: folder)) }
            }
            if ok { model.notice = sub != nil ? "Changed." : series ? "The series will record." : "It will record."; model.changes += 1; dismiss() }
        }
    }
}

/// Other showings of a programme, to record one of them instead of one that clashes.
struct OtherShowingsSheet: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    let a: Airing
    struct Showings: Codable { var showings: [Airing] }
    var body: some View {
        Sheet(title: "Other showings of \(airingName(a))") {
            Loading { try await model.get("dvr/showings", ["guid": a.guid ?? ""]) as Showings } show: { s in
                let l = s.showings.filter { !($0.begins == a.begins && $0.channelId == a.channelId) }
                if l.isEmpty { ContentUnavailableView("The guide has no other showing of it.", systemImage: "calendar", description: Text("To keep it, skip another recording at that time, or move this series up in Series rules.")) } else {
                    List(l, id: \.self) { x in
                        HStack { VStack(alignment: .leading) { Text(dayTime(x.begins)).fontWeight(.medium); Text([channelName(x), airingAbout(x)].filter { !$0.isEmpty }.joined(separator: " · ")).font(.subheadline).foregroundStyle(.secondary) }; Spacer()
                            if x.sub != nil { Text("Set to record").foregroundStyle(.red) } else { Button("Record this one instead") { instead(x) } }
                        }
                    }
                }
            }
        }
    }
    func instead(_ x: Airing) {
        Task {
            if await model.attempt({
                try await model.tell("record", RecordBody(guid: x.guid ?? "", series: false, at: x.begins, channel: x.channelId))
                if let op = a.op { try await model.tell("dvr/skip", OpBody(op: op)) }
            }) { model.notice = "It will record then, and the one that clashed won’t."; model.changes += 1; dismiss() }
        }
    }
}

/// Every channel: ★ for a favourite, and whether it shows in the guide.
struct ChannelsSheet: View {
    @Environment(Model.self) private var model
    let channels: [Channel]
    @State private var fav: Set<String> = []
    @State private var hidden: Set<String> = []
    var body: some View {
        Sheet(title: "Your channels") {
            List {
                Section { ForEach(channels) { c in
                    HStack {
                        Button { toggle(c, fav: true) } label: { Image(systemName: fav.contains(c.id) ? "star.fill" : "star").foregroundStyle(fav.contains(c.id) ? .yellow : .secondary) }.buttonStyle(.plain).accessibilityLabel(fav.contains(c.id) ? "Favourite" : "Make a favourite")
                        Logo(path: c.logo); Text(c.number).monospacedDigit().fontWeight(.semibold); Text(c.name); Spacer()
                        Toggle("Show", isOn: Binding(get: { !hidden.contains(c.id) }, set: { _ in toggle(c, fav: false) }))
                    }
                } } footer: { Text("★ puts a channel at the top. Turn Show off to leave it out of the guide. Only you see these.") }
            }
        }
        .onAppear { fav = Set(channels.filter { $0.fav == true }.map(\.id)); hidden = Set(channels.filter { $0.hidden == true }.map(\.id)) }
    }
    func toggle(_ c: Channel, fav f: Bool) {
        if f { let on = !fav.contains(c.id); if on { fav.insert(c.id) } else { fav.remove(c.id) }; Task { await model.setChannel(c.id, fav: on) } }
        else { let hide = !hidden.contains(c.id); if hide { hidden.insert(c.id) } else { hidden.remove(c.id) }; Task { await model.setChannel(c.id, hidden: hide) } }
    }
}

/// Shows and films found in the guide, with their coming showings.
struct GuideSearchSheet: View {
    @Environment(Model.self) private var model
    let query: String
    @State private var picked: GuideView.Picked?
    @State private var series: Airing?
    struct Found: Codable, Hashable { var guid, title, type: String; var year: Int?; var sub: String?; var showings: [Airing] }
    struct Results: Codable { var results: [Found]; var owner: Bool? }
    var body: some View {
        Sheet(title: "“\(query)” in the guide") {
            Loading(id: query) { try await model.get("guide/search", ["q": query]) as Results } show: { r in
                if r.results.isEmpty { ContentUnavailableView("Nothing in the guide called “\(query)”.", systemImage: "magnifyingglass") } else {
                    List { ForEach(r.results, id: \.self) { f in
                        Section {
                            if f.showings.isEmpty { Text("Not on in the coming days.").foregroundStyle(.secondary) }
                            ForEach(f.showings.prefix(8), id: \.self) { a in
                                Button { picked = .init(c: Channel(id: a.channelId ?? "", dvr: "", number: a.number ?? "", name: a.channel ?? "", logo: a.logo, airings: []), a: a) } label: {
                                    HStack { Text(dayTime(a.begins)).monospacedDigit().frame(width: 150, alignment: .leading); Text(channelName(a)).frame(width: 160, alignment: .leading); Text(airingAbout(a)).foregroundStyle(.secondary); Spacer(); if a.sub != nil { Text(a.series == true ? "Series" : "Rec").font(.caption2.bold()).padding(.horizontal, 4).background(.red, in: .rect(cornerRadius: 4)).foregroundStyle(.white) } }
                                }.buttonStyle(.plain)
                            }
                        } header: {
                            HStack { Text(f.title + (f.year.map { " (\($0))" } ?? "")).font(.headline); if f.sub != nil { Text("Series set to record").foregroundStyle(.red) }; Spacer()
                                if r.owner == true, f.sub == nil, f.type == "show", let a = f.showings.first { Button("Record the series…") { series = a } }
                            }
                        }
                    } }
                }
            }
        }
        .sheet(item: $picked) { p in ProgrammeSheet(c: p.c, a: p.a) }
        .sheet(item: Binding(get: { series.map { GuideView.Picked(c: Channel(id: "", dvr: "", number: "", name: "", airings: []), a: $0) } }, set: { if $0 == nil { series = nil } })) { p in RecordChoicesSheet(guid: p.a.guid, series: true, name: airingName(p.a)) }
    }
}

/// One channel's programmes for a day.
struct ChannelListSheet: View {
    @Environment(Model.self) private var model
    @Environment(\.play) private var play
    let channel: Channel
    @State private var from = GuideView.start(Date.now.timeIntervalSince1970)
    @State private var picked: GuideView.Picked?
    var body: some View {
        Sheet(title: "\(channel.number) \(channel.name)") {
            Loading(id: from) { try await model.get("guide", ["channel": channel.id, "hours": "24", "from": String(Int(from))]) as Guide } show: { g in
                let c = g.channels.first ?? channel
                List {
                    Section {
                        HStack { Button("Earlier", systemImage: "chevron.left") { from -= 86400 }.disabled(from <= g.now - 6 * 3600); Button("Now") { from = GuideView.start(g.now) }; Button("Later", systemImage: "chevron.right") { from += 86400 }; Spacer(); Button("Watch", systemImage: "play.fill") { play.f(.init(key: "", live: c)) }.mainButton() }.buttonStyle(.bordered)
                    }
                    ForEach(c.airings, id: \.self) { a in
                        let on = a.begins <= g.now && a.ends > g.now
                        Button { picked = .init(c: c, a: a) } label: {
                            HStack { Text(dayTime(a.begins)).monospacedDigit().frame(width: 150, alignment: .leading); VStack(alignment: .leading) { HStack { if a.sub != nil { Text(a.series == true ? "Series" : "Rec").font(.caption2.bold()).padding(.horizontal, 4).background(.red, in: .rect(cornerRadius: 4)).foregroundStyle(.white) }; Text(airingName(a)).fontWeight(.medium) }; Text(airingAbout(a)).font(.subheadline).foregroundStyle(.secondary) }; Spacer(); if on { Text("On now").foregroundStyle(.tint) } }
                                .opacity(a.ends <= g.now ? 0.55 : 1)
                        }.buttonStyle(.plain)
                    }
                }
            }
        }
        .sheet(item: $picked) { p in ProgrammeSheet(c: p.c, a: p.a) }
    }
}

/// The DVR page: recording now, scheduled by day, series rules in priority
/// order, what was recorded, and what failed.
struct RecordingsView: View {
    @Environment(Model.self) private var model
    @State private var tab = "planned"
    @State private var change: Recordings.Rule?
    @State private var others: Airing?
    @State private var removing: Recordings.Rule?
    @State private var removingOld = false
    @State private var skipping: Airing?
    var body: some View {
        Loading { try await model.get("recordings") as Recordings } show: { r in
            let now = r.now ?? Date.now.timeIntervalSince1970, may = r.canRecord ?? (model.me?.owner == true)
            let on = r.scheduled.filter { $0.begins <= now && $0.ends > now }, soon = r.scheduled.filter { $0.begins > now }
            let clashes = r.scheduled.filter { $0.clash == true && $0.ends > now }.count
            let rules = r.rules.sorted { ($0.order ?? 0) < ($1.order ?? 0) }, old = rules.filter { $0.state == "old" && $0.sub != nil }
            VStack(alignment: .leading, spacing: 0) {
                HStack {
                    Picker("Show", selection: $tab) {
                        Text("Recording now" + (on.isEmpty ? "" : " (\(on.count))")).tag("now"); Text("Scheduled (\(soon.count))").tag("planned"); Text("Series rules (\(rules.count))").tag("rules")
                        Text("Recorded" + ((r.recorded ?? []).isEmpty ? "" : " (\(r.recorded!.count))")).tag("done"); Text("Failed" + ((r.failed ?? []).isEmpty ? "" : " (\(r.failed!.count))")).tag("failed")
                    }.pickerStyle(.segmented).labelsHidden()
                    Button("Open the guide") { Door.shared.ask(.page("live")) }
                }.padding()
                HStack { Text((r.tuners ?? 0) > 0 ? "\(on.count) of \(r.tuners!) tuners recording now." : "\(on.count) recording now."); if clashes > 0 { Label("\(clashes) recordings clash", systemImage: "exclamationmark.triangle.fill").foregroundStyle(.red) } else { Text("No clashes.") } }.foregroundStyle(.secondary).padding(.horizontal)
                if tab == "done", let l = r.recorded, !l.isEmpty {
                    ScrollView {
                        WholeAll(items: l.map { x in Card(key: x.key, type: x.type, title: x.title, thumb: x.thumb, show: x.show, season: x.season, episode: x.episode) }, look: .tiles(130)) { _, c in Poster(card: c) }.padding()
                        Text("What came into your library for these rules in the last 30 days. Open one to watch it, or to delete it (that always asks first).").font(.footnote).foregroundStyle(.secondary).frame(maxWidth: .infinity, alignment: .leading).padding([.horizontal, .bottom])
                    }
                } else { List {
                    switch tab {
                    case "now": if on.isEmpty { Text("Nothing is recording now.").foregroundStyle(.secondary) } else { ForEach(on, id: \.self) { line($0, r, now, may) } }
                    case "rules":
                        Section {
                            if may && !old.isEmpty { Button("Remove the \(old.count) old rules", role: .destructive) { removingOld = true } }
                            if rules.isEmpty { Text("No series rules yet. In the guide, click a show and choose Record the series.").foregroundStyle(.secondary) }
                            ForEach(Array(rules.enumerated()), id: \.element) { i, x in rule(x, i, rules, may, now) }
                        } footer: { Text("In order of priority: when two clash, the one higher up records. Active: something is planned. Waiting: nothing planned, but there were episodes in the last year. Old: nothing for over a year.") }
                    case "done":
                        Text("Nothing in the last 30 days.").foregroundStyle(.secondary)
                    case "failed": if (r.failed ?? []).isEmpty { Text("Nothing has failed lately.").foregroundStyle(.secondary) } else { ForEach(r.failed!, id: \.self) { a in HStack { airing(a, dayTime(a.begins)); if may, a.guid != nil { Button("Find another showing") { others = a } } } } }
                    default:
                        if soon.isEmpty { Text("Nothing is set to record. Find something in the guide and click Record.").foregroundStyle(.secondary) }
                        let days = Dictionary(grouping: soon) { Calendar.current.startOfDay(for: Date(timeIntervalSince1970: $0.begins)) }
                        ForEach(days.keys.sorted(), id: \.self) { d in Section(d.formatted(.dateTime.weekday(.wide).month().day())) { ForEach(days[d]!, id: \.self) { line($0, r, now, may) } } }
                    }
                }.refreshable { model.changes += 1 } }
            }
            .confirmationDialog("Remove all \(old.count) old rules?", isPresented: $removingOld, titleVisibility: .visible) {
                Button("Remove \(old.count) rules", role: .destructive) { Task { if await model.attempt({ for x in old { try await model.tell("unrecord", SubBody(sub: x.sub!)) } }) { model.notice = "Removed the old rules."; model.changes += 1 } } }
            } message: { Text(old.map(\.title).joined(separator: ", ") + ". What is already recorded stays.") }
        }
        .sheet(item: Binding(get: { change.map { Wrap(rule: $0) } }, set: { if $0 == nil { change = nil } })) { w in RecordChoicesSheet(sub: w.rule.sub, name: w.rule.title) }
        .sheet(item: Binding(get: { others.map { GuideView.Picked(c: Channel(id: "", dvr: "", number: "", name: "", airings: []), a: $0) } }, set: { if $0 == nil { others = nil } })) { p in OtherShowingsSheet(a: p.a) }
        .confirmationDialog("Stop recording “\(removing?.title ?? "")”?", isPresented: Binding(get: { removing != nil }, set: { if !$0 { removing = nil } }), titleVisibility: .visible) {
            Button("Stop recording it", role: .destructive) { if let x = removing { Task { if await model.attempt({ try await model.tell("unrecord", SubBody(sub: x.sub ?? "")) }) { model.notice = "“\(x.title)” won’t record any more."; model.changes += 1 } } } }
        } message: { Text("What is already recorded stays.") }
        .confirmationDialog("Don’t record this one?", isPresented: Binding(get: { skipping != nil }, set: { if !$0 { skipping = nil } }), titleVisibility: .visible) {
            Button("Don’t record it", role: .destructive) { if let a = skipping { Task { if await model.attempt({ if a.series == true, let op = a.op { try await model.tell("dvr/skip", OpBody(op: op)) } else { try await model.tell("unrecord", SubBody(sub: a.sub ?? "")) } }) { model.notice = "It won’t record."; model.changes += 1 } } } }
        } message: { Text(skipping?.series == true ? "The rest of the series still records." : "") }
    }
    struct Wrap: Identifiable { let rule: Recordings.Rule; var id: String { rule.sub ?? rule.title } }
    func line(_ a: Airing, _ r: Recordings, _ now: Double, _ may: Bool) -> some View {
        HStack {
            airing(a, a.begins <= now ? "Until \(time(a.ends))" : time(a.begins))
            if a.clash == true { Label("Clash", systemImage: "exclamationmark.triangle.fill").foregroundStyle(.red).help("More recordings at this time than tuners. One will be missed.") }
            if may && a.clash == true && a.guid != nil { Button("Other showings") { others = a } }
            if may && a.begins > now && (a.series == true && a.op != nil || a.series != true && a.sub != nil && a.sub != "?") { Button(a.series == true ? "Skip this one" : "Don’t record") { skipping = a } }
        }
    }
    func rule(_ x: Recordings.Rule, _ i: Int, _ rules: [Recordings.Rule], _ may: Bool, _ now: Double) -> some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                HStack { Text(x.title).fontWeight(.medium); Text(["active": "Active", "waiting": "Waiting", "old": "Old"][x.state ?? ""] ?? "").font(.caption).padding(.horizontal, 6).padding(.vertical, 1).overlay(RoundedRectangle(cornerRadius: 5).stroke(x.state == "active" ? Color.accentColor : .secondary)) }
                Text([x.airings ?? "", x.state == "active" ? "Next: " + dayTime(x.next ?? 0) : (x.last ?? 0) > 0 ? "Last episode " + Date(timeIntervalSince1970: x.last!).formatted(date: .abbreviated, time: .omitted) : "Nothing in your library yet"].filter { !$0.isEmpty }.joined(separator: " · ")).font(.subheadline).foregroundStyle(.secondary)
                Text("Goes to \(x.library ?? "Plex’s choice")" + (x.folder.map { " · \($0)" } ?? "")).font(.subheadline).foregroundStyle(.secondary)
            }.opacity(x.state == "old" ? 0.6 : 1)
            Spacer()
            if may, let sub = x.sub {
                Button { move(sub, i >= 2 ? rules[i - 2].sub ?? "" : "") } label: { Image(systemName: "arrow.up") }.disabled(i == 0).help("Higher priority").accessibilityLabel("Higher priority: \(x.title)")
                Button { move(sub, rules[i + 1].sub ?? "") } label: { Image(systemName: "arrow.down") }.disabled(i == rules.count - 1).help("Lower priority").accessibilityLabel("Lower priority: \(x.title)")
                Button("Change…") { change = x }
                Button("Remove", role: .destructive) { removing = x }
            }
        }
    }
    func move(_ sub: String, _ after: String) { Task { if await model.attempt({ try await model.tell("dvr/move", MoveBody(sub: sub, after: after)) }) { model.changes += 1 } } }
    func airing(_ a: Airing, _ when: String) -> some View {
        HStack(spacing: 12) { Text(when).monospacedDigit().frame(width: 110, alignment: .leading); Logo(path: a.logo); VStack(alignment: .leading) { Text(airingName(a)).fontWeight(.medium); Text([airingAbout(a), channelName(a), a.series == true ? "Series" : "Just this one"].filter { !$0.isEmpty }.joined(separator: " · ")).font(.subheadline).foregroundStyle(.secondary) }; Spacer() }
    }
    func time(_ t: Double) -> String { Date(timeIntervalSince1970: t).formatted(date: .omitted, time: .shortened) }
}
