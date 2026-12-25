import SwiftUI

// Which way in: Frontarr is reached at its home address or at its away
// address, and both lead to the same server. A small sign says which one is in
// use, or that no server answers. While the app is in front, or plays music
// behind others, it looks every half minute: back to home when home answers
// again, over to away when home stops. What plays goes on (PlayOn).

enum Way: String {
    case home, away, none, kept
    /// The way in use. With one address only, that one's kind.
    static func of(address: String, home: String, away: String, noServer: Bool, onCopy: Bool = false) -> Way {
        if onCopy { return .kept }
        if noServer || address.isEmpty { return .none }
        if address == home { return .home }
        if address == away { return .away }
        return address.hasPrefix("https://") ? .away : .home
    }
    var word: LocalizedStringKey { switch self { case .home: "At home"; case .away: "Away"; case .none: "No server"; case .kept: "Offline" } }
    var tip: LocalizedStringKey {
        switch self {
        case .home: "Frontarr is reached at its home address."
        case .away: "Frontarr is reached at its away address. It goes back to home by itself."
        case .none: "Frontarr doesn’t answer right now. It is tried again by itself."
        case .kept: "Frontarr doesn’t answer right now, so this is what the Mac kept. It catches up by itself."
        }
    }
    /// How long until the next look: sooner while nothing answers.
    static func wait(noServer: Bool) -> Double { noServer ? 10 : 30 }
}

@MainActor final class WayWatch {
    static let shared = WayWatch()
    private var loop: Task<Void, Never>?
    func attach(_ m: Model) {
        guard loop == nil else { return }
        loop = Task { [weak m] in
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(Way.wait(noServer: m?.noServer == true)))
                guard let m else { return }
                if m.me?.signedIn == true, Live.shared.front || m.sound.playing { await m.lookAtWay() }
            }
        }
    }
}

/// The sign itself: a dot and a word, small and out of the way.
struct WaySign: View {
    @Environment(Model.self) private var model
    var narrow = false
    var body: some View {
        let w = Way.of(address: model.address, home: model.home, away: model.away, noServer: model.noServer, onCopy: model.onCopy)
        HStack(spacing: 6) {
            Circle().fill(w == .home ? Color.green : w == .away ? Color.orange : Color.red).frame(width: 7, height: 7).accessibilityHidden(true)
            if !narrow { Text(w.word).font(.caption).foregroundStyle(.secondary).lineLimit(1) }
        }
        .help(w.tip).accessibilityElement(children: .ignore).accessibilityLabel(Text(w.word)).accessibilityHint(Text(w.tip))
    }
}
