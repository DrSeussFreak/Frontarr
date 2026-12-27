import AppKit
import SwiftUI

// Select mode on a library's page, in Search and in a list: ticks on the posters and a bar at the
// bottom that adds all the ticked titles to a list or, for the owner, edits them together. The
// rules are in Choosing.swift. What is ticked stays ticked when it is scrolled away.

@MainActor @Observable final class Picking {
    private(set) var on = false
    private(set) var chosen = Choosing()
    private(set) var busy = false
    /// Counts up when the ticks are thrown away, so an answer that comes late isn't added to new ones.
    @ObservationIgnored private var turn = 0
    func start() { on = true }
    func stop() { on = false; clear() }
    func clear() { turn += 1; chosen.clear(); busy = false }
    func tap(_ c: Card, _ place: Int, _ whole: Whole<Card>, _ model: Model) {
        if let r = chosen.tap(Chosen(key: c.key, type: c.type), at: place, list: whole.version, range: (NSApp.currentEvent?.modifierFlags ?? NSEvent.modifierFlags).contains(.shift)) { many(r, chosen.has(c.key), whole, model) }
    }
    /// Ticks everything between two places, loaded or not.
    func many(_ r: Range<Int>, _ tick: Bool, _ whole: Whole<Card>, _ model: Model) {
        let (places, cut) = Choosing.fit(r), mine = turn
        guard !places.isEmpty else { return }
        if cut { model.notice = String(localized: "That’s the most at once: \(Choosing.most.formatted()) titles.") }
        busy = true
        Task {
            await model.attempt { let got = try await whole.some(places, model); if mine == turn, on { chosen.set(got, tick) } }
            if mine == turn { busy = false }
        }
    }
}

/// A poster that opens its title, or takes a tick while titles are being selected.
struct PickPoster: View {
    @Environment(Model.self) private var model
    let card: Card
    let place: Int
    let whole: Whole<Card>
    let pick: Picking
    var body: some View {
        if pick.on {
            let ticked = pick.chosen.has(card.key)
            Button { pick.tap(card, place, whole, model) } label: {
                Poster(card: card, ticked: ticked).face
            }
            .buttonStyle(.plain).accessibilityLabel(card.spoken).accessibilityAddTraits(ticked ? [.isSelected] : [])
        } else { Poster(card: card) }
    }
}

/// The mark on a poster while titles are being selected.
struct TickMark: View {
    let ticked: Bool
    var body: some View {
        Image(systemName: ticked ? "checkmark.circle.fill" : "circle").font(.title2).symbolRenderingMode(.palette)
            .foregroundStyle(AnyShapeStyle(.white), ticked ? AnyShapeStyle(.tint) : AnyShapeStyle(.white))
            .background(Circle().fill(.black.opacity(0.45))).padding(6)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            .overlay { if ticked { RoundedRectangle(cornerRadius: 8).strokeBorder(.tint, lineWidth: 3) } }
    }
}

struct SelectButton: View {
    let pick: Picking
    var body: some View {
        Button(pick.on ? "Done selecting" : "Select", systemImage: pick.on ? "checkmark.circle.fill" : "checkmark.circle") { if pick.on { pick.stop() } else { pick.start() } }
            .help("Tick titles to add them to a list at once")
    }
}

/// What can be done with the ticked titles.
private struct PickBar: View {
    @Environment(Model.self) private var model
    let pick: Picking
    let whole: Whole<Card>
    private struct Group: Identifiable { let id = UUID(); var titles: [Chosen]; var left = 0 }
    @State private var adding: Group?
    @State private var editing: Group?
    var body: some View {
        HStack(spacing: 10) {
            Text("\(pick.chosen.count) chosen").fontWeight(.semibold).monospacedDigit()
            if pick.busy { ProgressView().controlSize(.small) }
            Spacer(minLength: 8)
            Button("Add to list…") { if some() { adding = Group(titles: pick.chosen.all) } }.mainButton()
            if model.me?.owner == true { Button("Edit together…", action: edit) }
            Button("Select all") { pick.many(0..<whole.total, true, whole, model) }.disabled(whole.total == 0)
            Button("Clear") { pick.clear() }
            Button("Done") { pick.stop() }.keyboardShortcut(.cancelAction)
        }
        .disabled(pick.busy).lineLimit(1).padding(.horizontal, 14).padding(.vertical, 10)
        .background(Color(hex: model.theme.panel.value)).overlay(alignment: .top) { Divider() }
        .accessibilityElement(children: .contain).accessibilityLabel("Chosen titles")
        .sheet(item: $adding) { AddToList(titles: $0.titles) }
        .sheet(item: $editing) { EditTogether(titles: $0.titles, left: $0.left) }
    }
    private func some() -> Bool { if pick.chosen.count == 0 { model.notice = String(localized: "Tick some titles first.") }; return pick.chosen.count > 0 }
    private func edit() {
        guard some() else { return }
        switch pick.chosen.editable {
        case .yes(let own, let left): editing = Group(titles: own, left: left)
        case .mixed: model.notice = String(localized: "Choose titles of one kind (all films, all shows…) from your own server.")
        case .tooMany: model.notice = String(localized: "Choose between 1 and 500 titles.")
        }
    }
}
extension View {
    /// The bar below a whole list while its titles are being selected.
    func selecting(_ pick: Picking, _ whole: Whole<Card>) -> some View {
        safeAreaInset(edge: .bottom, spacing: 0) { if pick.on { PickBar(pick: pick, whole: whole) } }
    }
}

/// Several titles of one kind at once: some details, and tags added or taken away (the owner only).
private struct EditTogether: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    let titles: [Chosen]
    let left: Int
    @State private var info: MetaInfo?
    @State private var values: [String: String] = [:]
    @State private var add: [String: String] = [:]
    @State private var remove: [String: String] = [:]
    @State private var problem = ""
    @State private var busy = false
    private struct Answer: Decodable { var changed: Int? }
    var body: some View {
        Sheet(title: titles.count == 1 ? String(localized: "Edit 1 title") : String(localized: "Edit \(titles.count) titles together"), close: String(localized: "Cancel")) {
            Form {
                Section {
                    Text("Only what you fill in changes, on every chosen title, and is locked so Plex keeps it.").foregroundStyle(.secondary)
                    if left > 0 { Text("Titles on somebody else’s server are left out.").foregroundStyle(.secondary) }
                    if !problem.isEmpty { Text(LocalizedStringKey(problem)).foregroundStyle(.red) }
                }
                if let info {
                    Section {
                        ForEach(info.fields.filter { ["year", "contentRating", "studio", "originallyAvailableAt"].contains($0.id) }) { f in
                            TextField(LocalizedStringKey(f.label), text: text($values, f.id), prompt: Text(f.id == "originallyAvailableAt" ? "Like 1994-06-24" : "Leave empty to keep each as it is"))
                        }
                    }
                    ForEach((info.tags ?? []).filter { $0.roles != true }) { l in
                        Section(LocalizedStringKey(l.label)) {
                            TextField("Add", text: text($add, l.id), prompt: Text("Names to add, separated by commas"))
                            TextField("Take away", text: text($remove, l.id), prompt: Text("Names to take away, separated by commas"))
                        }
                    }
                } else if problem.isEmpty { ProgressView().frame(maxWidth: .infinity) }
                else { Button("Try again") { Task { await load() } } }
            }.formStyle(.grouped).autocorrectionDisabled()
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button(titles.count == 1 ? "Save" : "Save to all \(titles.count)", action: save).disabled(busy || info == nil) } }
        }
        .frame(minWidth: 620, minHeight: 560)
        .task { await load() }
    }
    private func text(_ d: Binding<[String: String]>, _ k: String) -> Binding<String> { Binding(get: { d.wrappedValue[k] ?? "" }, set: { d.wrappedValue[k] = $0 }) }
    /// Which details and tags this kind of title has is asked of the first one.
    private func load() async {
        problem = ""
        do { info = try await model.get("meta/" + titles[0].key) } catch is CancellationError {} catch { problem = error.localizedDescription }
    }
    private func save() {
        let e = TogetherEdit(keys: titles.map(\.key), values: values, add: add, remove: remove)
        if e.isEmpty { problem = "Nothing was changed."; return }
        busy = true; problem = ""
        Task {
            do {
                let a: Answer = try await model.post("meta/batch", e), n = a.changed ?? titles.count
                model.notice = n == 1 ? String(localized: "Saved to Plex.") : String(localized: "Saved to Plex for \(n) titles.")
                model.changes += 1; dismiss()
            } catch { problem = error.localizedDescription }
            busy = false
        }
    }
}
