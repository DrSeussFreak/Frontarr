import SwiftUI

/// Whether the card is due, decided once as the app opens (before a new
/// install saves its first setting), and remembered on this Mac when closed.
@MainActor @Observable final class WhatsNewState {
    static let shared = WhatsNewState()
    private(set) var due = false
    private init() {
        let d = UserDefaults.standard
        // Releases before the card never saved what was seen, but everyone who used one has an address saved.
        switch WhatsNew.after(seen: d.string(forKey: "whatsNewSeen"), usedBefore: d.object(forKey: "address") != nil) {
        case .show: due = true
        case .fresh: d.set(WhatsNew.version, forKey: "whatsNewSeen")
        case .quiet: break
        }
    }
    func close() { due = false; UserDefaults.standard.set(WhatsNew.version, forKey: "whatsNewSeen") }
}

struct WhatsNewCard: View {
    @Environment(Model.self) private var model
    var done: () -> Void
    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("What’s new in \(WhatsNew.version)").font(.title2.bold()).accessibilityAddTraits(.isHeader)
            ForEach(WhatsNew.items, id: \.self) { item in
                HStack(alignment: .firstTextBaseline, spacing: 9) {
                    Circle().fill(model.accent).frame(width: 6, height: 6).accessibilityHidden(true)
                    Text(LocalizedStringKey(item)).fixedSize(horizontal: false, vertical: true)
                }
            }
            HStack { Spacer(); Button("OK", action: done).keyboardShortcut(.defaultAction).mainButton() }
        }
        .padding(22).frame(width: 460)
        .foregroundStyle(Color(hex: model.theme.text.value))
        .background(Color(hex: model.theme.panel.value))
    }
}

/// Over the app, once after an update.
struct WhatsNewOver: View {
    var body: some View {
        ZStack {
            Color.black.opacity(0.45).ignoresSafeArea().accessibilityHidden(true)
            WhatsNewCard { WhatsNewState.shared.close() }.clipShape(RoundedRectangle(cornerRadius: 16)).shadow(radius: 20)
        }
        .accessibilityElement(children: .contain).accessibilityAddTraits(.isModal).accessibilityLabel("What’s new")
        .onExitCommand { WhatsNewState.shared.close() }
    }
}

/// In Settings, to read it again.
struct WhatsNewRow: View {
    @State private var open = false
    var body: some View {
        Button("What’s new…") { open = true }
            .sheet(isPresented: $open) { WhatsNewCard { open = false } }
    }
}
