import SwiftUI

/// "Ask for this" on a title: a request to the owner for another version, a better copy, missing episodes or
/// subtitles. The same box as the web and Android; it is offered only where requests are on.
struct AskFor: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    let title: String
    struct Center: Decodable { var requests: Bool? }
    struct Ask: Encodable { let kind, title, detail: String }
    struct Sent: Decodable { var approved: Bool? }
    @State private var name = ""
    @State private var detail = ""
    @State private var note = ""
    @State private var busy = false

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Ask for this").font(.title2.bold())
            TextField("Title", text: $name)
            TextField("A note", text: $detail, prompt: Text("Another version, a better copy, missing episodes, subtitles…"), axis: .vertical).lineLimit(2...5)
            if !note.isEmpty { Text(note).foregroundStyle(.red) }
            HStack {
                Button("Cancel") { dismiss() }.keyboardShortcut(.cancelAction)
                Spacer()
                Button("Send") { Task { await send() } }.keyboardShortcut(.defaultAction).disabled(busy)
            }
        }
        .textFieldStyle(.roundedBorder).padding(24).frame(width: 420)
        .onAppear { name = title }
    }

    private func send() async {
        let t = name.trimmingCharacters(in: .whitespaces)
        if t.isEmpty { note = "Say what you’d like."; return }
        busy = true; defer { busy = false }
        do {
            let r: Sent = try await model.post("requests", Ask(kind: "download", title: t, detail: detail.trimmingCharacters(in: .whitespaces)))
            model.notice = r.approved == true ? "Sent, and approved automatically." : "Sent. The answer shows under Requests."
            dismiss()
        } catch { note = error.localizedDescription }
    }

    /// Whether requests are on for this person (the server says).
    static func offered(_ model: Model) async -> Bool { ((try? await model.get("center") as Center)?.requests) == true }
}
