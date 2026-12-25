import SwiftUI

/// Scan Plex libraries: tick one or more (remembered on this device), then Plex looks for new files in each.
struct RefreshLibraries: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    struct Lib: Decodable, Identifiable { let id, title: String; let busy: Bool?; let doing: String? }
    struct Ask: Encodable { let ids: [String]; let full: Bool }
    struct Started: Decodable { let started: Int? }
    @AppStorage("refreshPicks") private var kept = ""
    @State private var libs: [Lib]?
    @State private var picked: Set<String> = []
    @State private var full = false
    @State private var confirming = false
    @State private var busy = false
    @State private var note = ""

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Scan Plex libraries").font(.title2.bold())
            Text("Plex looks through its folders for new, moved and removed files. To only read what Plex already has, use “Refresh Frontarr”.").font(.caption).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            if let libs {
                HStack { Button("All") { picked = Set(libs.map(\.id)) }; Button("None") { picked = [] } }
                ForEach(libs) { l in
                    Toggle(isOn: Binding(get: { picked.contains(l.id) }, set: { if $0 { picked.insert(l.id) } else { picked.remove(l.id) } })) {
                        HStack(spacing: 4) { Text(l.title); if l.busy == true { Text("· " + (l.doing ?? "working…")).foregroundStyle(.secondary) } }
                    }
                }
                Toggle(isOn: $full) {
                    VStack(alignment: .leading) {
                        Text("Also download posters and details again")
                        Text("Slow: can take hours. Leave it off to only find new, moved or removed files.").font(.caption).foregroundStyle(.secondary)
                    }
                }
            } else if note.isEmpty { ProgressView() }
            if !note.isEmpty { Text(note).foregroundStyle(.red) }
            HStack {
                Button("Close") { dismiss() }
                Spacer()
                Button(label) { if full { confirming = true } else { Task { await go() } } }
                    .keyboardShortcut(.defaultAction).disabled(picked.isEmpty || busy)
            }
        }
        .toggleStyle(.checkbox)
        .padding(24).frame(minWidth: 380)
        .task {
            do {
                let l: [Lib] = try await model.get("libraries")
                let had = kept.split(separator: ",").map(String.init)
                picked = Set(had.isEmpty ? l.map(\.id) : had.filter { id in l.contains { $0.id == id } })
                libs = l
            } catch { note = error.localizedDescription }
        }
        .confirmationDialog("Download posters, descriptions and ratings again for \(names.joined(separator: ", "))? This can take hours for a large library.", isPresented: $confirming) {
            Button("Refresh") { Task { await go() } }
        }
    }

    private var chosen: [String] { (libs ?? []).map(\.id).filter(picked.contains) }
    private var names: [String] { (libs ?? []).filter { picked.contains($0.id) }.map(\.title) }
    private var label: String {
        let n = chosen.count
        return n == 0 ? "Refresh" : n == libs?.count ? "Refresh all \(n)" : n == 1 ? "Refresh 1 library" : "Refresh \(n) libraries"
    }

    private func go() async {
        busy = true; defer { busy = false }
        do {
            let _: Started = try await model.post("libraries/scan", Ask(ids: chosen, full: full))
            kept = chosen.joined(separator: ",")
            model.notice = (full ? "Plex is refreshing " : "Plex is looking for new files in ") + names.joined(separator: ", ") + ". New titles show up when it’s done."
            dismiss()
        } catch { note = error.localizedDescription }
    }
}
