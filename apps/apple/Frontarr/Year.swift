import Charts
import SwiftUI

// A year in review for this person, from Frontarr's copy of the play history.
// The owner can pick anyone.

struct YearData: Decodable {
    struct Top: Decodable, Hashable { var key, title: String; var plays: Int }
    struct Person: Decodable, Hashable { var id: Int; var name: String }
    var year, who, plays, movies, episodes, tracks, hours, untimed, days, busiestPlays: Int
    var name, busiest: String
    var people: [Person]?
    var years, months, weekdays: [Int]
    var topMovies, topShows, topArtists: [Top]
    var complete: Bool
}

struct YearView: View {
    @Environment(Model.self) private var model
    @State private var year = 0
    @State private var who = 0
    static let months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"], days = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"]
    var body: some View {
        Loading(id: "\(year)/\(who)") { try await model.get("year", ["year": year > 0 ? String(year) : "", "who": who > 0 ? String(who) : ""]) as YearData } show: { d in
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    Text("\(String(d.year)) in review" + (who > 0 ? ": \(d.name)" : "")).font(.largeTitle.bold())
                    HStack {
                        Picker("Year", selection: Binding(get: { d.year }, set: { year = $0 })) { ForEach(d.years, id: \.self) { Text(String($0)).tag($0) } }.fixedSize()
                        if let p = d.people, p.count > 1 { Picker("Person", selection: Binding(get: { d.who }, set: { who = $0 })) { ForEach(p, id: \.id) { Text($0.name).tag($0.id) } }.fixedSize() }
                    }
                    if d.plays == 0 {
                        Text("Nothing played in \(String(d.year)) yet.")
                        if !d.complete { Text("The play history is still being copied from Plex.").foregroundStyle(.secondary) }
                    } else {
                        LazyVGrid(columns: [GridItem(.adaptive(minimum: 130))], alignment: .leading, spacing: 10) {
                            stat(d.plays, "play"); stat(d.hours, "hour"); stat(d.movies, "film"); stat(d.episodes, "episode")
                            if d.tracks > 0 { stat(d.tracks, "song") }
                            stat(d.days, "day with something on", "days with something on")
                        }
                        if let day = BTCalendarView.inDate.date(from: d.busiest) {
                            let on = day.formatted(.dateTime.weekday(.wide).month(.wide).day())
                            if d.busiestPlays == 1 { Text("Busiest day: \(on), with 1 play.") } else { Text("Busiest day: \(on), with \(d.busiestPlays.formatted()) plays.") }
                        }
                        if d.untimed == 1 { Text("Hours leave out 1 play of a title no longer in your libraries.").foregroundStyle(.secondary) } else if d.untimed > 1 { Text("Hours leave out \(d.untimed.formatted()) plays of titles no longer in your libraries.").foregroundStyle(.secondary) }
                        bars("By month", d.months, Self.months)
                        bars("By day of the week", d.weekdays, Self.days)
                        tops("Top films", d.topMovies, link: true)
                        tops("Top shows", d.topShows, link: true)
                        tops("Top artists", d.topArtists, link: false)
                    }
                }.padding().frame(maxWidth: 820, alignment: .leading).frame(maxWidth: .infinity, alignment: .leading)
            }
        }
    }
    func stat(_ n: Int, _ one: String, _ rest: String? = nil) -> some View {
        VStack(alignment: .leading) { Text(n.formatted()).font(.title.bold()); Text(n == 1 ? one : rest ?? one + "s").foregroundStyle(.secondary) }
            .frame(maxWidth: .infinity, alignment: .leading).padding(12).background(.quaternary.opacity(0.5), in: RoundedRectangle(cornerRadius: 12))
    }
    func bars(_ title: String, _ v: [Int], _ names: [String]) -> some View {
        VStack(alignment: .leading) {
            Text(title).font(.title2.bold())
            Chart(Array(v.enumerated()), id: \.offset) { i, n in BarMark(x: .value("When", names[i]), y: .value("Plays", n)).foregroundStyle(.tint) }
                .chartXScale(domain: names).frame(height: 150)
        }
    }
    @ViewBuilder func tops(_ title: String, _ l: [YearData.Top], link: Bool) -> some View {
        if !l.isEmpty {
            VStack(alignment: .leading, spacing: 4) {
                Text(title).font(.title2.bold())
                ForEach(Array(l.enumerated()), id: \.offset) { i, t in
                    HStack {
                        Text("\(i + 1).").monospacedDigit().foregroundStyle(.secondary)
                        if link && !t.key.isEmpty { NavigationLink(t.title, value: Card(key: t.key, type: "movie", title: t.title)) } else { Text(t.title) }
                        Text("· \(t.plays.formatted()) \(t.plays == 1 ? "play" : "plays")").foregroundStyle(.secondary)
                    }
                }
            }
        }
    }
}
