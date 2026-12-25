import SwiftUI
import AppKit

/// Listens for the shortcut keys while Frontarr's own window is in front.
@MainActor @Observable final class Keyboard {
    static let shared = Keyboard()
    /// The video that is open.
    @ObservationIgnored weak var video: VideoPlayerModel?
    @ObservationIgnored private weak var model: Model?
    @ObservationIgnored private var watcher: Any?
    @ObservationIgnored private var gAt = 0.0
    var help = false
    /// A page asked for by a key; the window opens it.
    private(set) var place: String?
    private(set) var asked = 0
    /// The search page puts the cursor in its box when this goes up.
    private(set) var searches = 0
    @ObservationIgnored var wantsSearch = false

    var own: [String: String] {
        var o: [String: String] = [:]
        for n in KeyTable.Name.allCases { o[n.rawValue] = model?.prefs["keys"]?[n.rawValue]?.text }
        return o
    }
    var open: Bool { model?.me?.signedIn == true && !Lock.shared.shut && !(model?.device.pick == true && model?.opened != true) }
    func go(_ p: String) { place = p; asked += 1 }
    func search() { wantsSearch = true; searches += 1; go("search") }

    func start(_ m: Model) {
        model = m
        guard watcher == nil else { return }
        watcher = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { e in MainActor.assumeIsolated { Keyboard.shared.take(e) } ? nil : e }
    }
    /// True when the key was a shortcut and has been done.
    private func take(_ e: NSEvent) -> Bool {
        let g = e.timestamp - gAt < 1.5; gAt = 0
        guard open, let w = e.window, w.identifier?.rawValue.hasPrefix("main") == true, w.attachedSheet == nil, !(w.firstResponder is NSText),
              e.modifierFlags.intersection([.command, .control, .option]).isEmpty else { return false }
        // With full keyboard access, space and the arrows belong to the button in focus.
        if let v = video, !v.ended, !NSApp.isFullKeyboardAccessEnabled {
            switch e.keyCode {
            case 49: if !e.isARepeat { press(.play) }; return true
            case 123: press(.back); return true
            case 124: press(.forward); return true
            default: break
            }
        }
        guard let what = KeyTable.decide(e.characters ?? "", own: own, playing: video?.ended == false, afterG: g) else { return false }
        switch what {
        case .wait: gAt = e.timestamp
        case .go(let p): go(p)
        case .press(let n): if !e.isARepeat || n == .back || n == .forward { press(n) }
        }
        return true
    }
    func press(_ n: KeyTable.Name) {
        let v = video?.ended == false ? video : nil
        switch n {
        case .search: search()
        case .help: help = true
        case .play: if let v { v.player.rate > 0 ? v.player.pause() : v.player.play() } else { model?.sound.toggle() }
        case .back: if let v { v.go(to: max(0, v.now - 10)) }
        case .forward: if let v { v.go(to: v.now + 30) }
        case .mute: v?.player.isMuted.toggle()
        case .next: if let v { if let c = v.next { v.start(c) } } else { model?.sound.go(1) }
        case .previous: if let v { v.go(to: 0) } else { model?.sound.back() }
        case .fullscreen: NSApp.keyWindow?.toggleFullScreen(nil)
        }
    }
}

/// The Go menu, and the list of keys under Help.
struct KeyMenus: Commands {
    private var keys: Keyboard { .shared }
    var body: some Commands {
        CommandMenu("Go") {
            Button("Search") { keys.search() }.keyboardShortcut("f")
            Divider()
            Button("Home") { keys.go("home") }.keyboardShortcut("1")
            Button("Live TV") { keys.go("live") }.keyboardShortcut("2")
            Button("Recordings") { keys.go("dvr") }.keyboardShortcut("3")
            Button("Watchlist") { keys.go("watchlist") }.keyboardShortcut("4")
        }
        CommandGroup(after: .help) { Button("Keyboard shortcuts") { keys.help = true }.keyboardShortcut("/") }
    }
}

struct KeysHelp: View {
    @Environment(\.dismiss) private var dismiss
    var body: some View {
        let t = KeyTable.keys(Keyboard.shared.own)
        VStack(alignment: .leading, spacing: 12) {
            Text("Keyboard shortcuts").font(.title2.bold())
            HStack(alignment: .top, spacing: 36) {
                part("Everywhere", [([t[.search]!, "⌘F"], "Search")] + KeyTable.places.map { (["G " + $0.key.uppercased()], $0.name) } + [([t[.help]!, "⌘/"], "Show this list")])
                part("While a video plays", [(["Space", t[.play]!], "Play or pause"), (["←", t[.back]!], "Back 10 seconds"), (["→", t[.forward]!], "Forward 30 seconds"), ([t[.mute]!], "Sound off and on"),
                    ([t[.next]!], "Next episode"), ([t[.previous]!], "Start again"), ([t[.fullscreen]!], "Full screen"), (["Esc"], "Close")])
            }
            Text("The letters can be changed on the website: Customize, Keyboard shortcuts. They follow you to every device.").foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            HStack { Spacer(); Button("Close") { dismiss() }.keyboardShortcut(.cancelAction) }
        }.padding(22).frame(width: 620)
    }
    private func part(_ name: LocalizedStringKey, _ rows: [([String], String)]) -> some View {
        VStack(alignment: .leading, spacing: 7) {
            Text(name).font(.headline)
            ForEach(rows, id: \.1) { r in
                HStack(spacing: 6) {
                    HStack(spacing: 5) { ForEach(r.0, id: \.self) { k in Text(verbatim: k.count == 1 ? k.uppercased() : k).font(.callout.monospaced()).padding(.horizontal, 7).padding(.vertical, 2).background(.quaternary, in: .rect(cornerRadius: 5)) } }.frame(width: 104, alignment: .leading)
                    Text(LocalizedStringKey(r.1))
                }.accessibilityElement(children: .combine)
            }
        }
    }
}

/// Puts the cursor in the search box when a key asked for Search.
struct FocusSearch: ViewModifier {
    @FocusState private var on: Bool
    func body(content: Content) -> some View {
        content.searchFocused($on)
            .onChange(of: Keyboard.shared.searches) { take() }
            .onAppear { take() }
    }
    private func take() { guard Keyboard.shared.wantsSearch else { return }; Keyboard.shared.wantsSearch = false; Task { try? await Task.sleep(for: .milliseconds(150)); on = true } }
}

/// On the window: starts listening, opens the page a key asked for, and shows the list of keys.
struct KeyPages: ViewModifier {
    @Environment(Model.self) private var model
    let show: (String) -> Void
    init(_ show: @escaping (String) -> Void) { self.show = show }
    func body(content: Content) -> some View {
        content
            .sheet(isPresented: Binding(get: { Keyboard.shared.help }, set: { Keyboard.shared.help = $0 })) { KeysHelp() }
            .onAppear { Keyboard.shared.start(model) }
            .onChange(of: Keyboard.shared.asked) {
                guard Keyboard.shared.open, let p = Keyboard.shared.place else { return }
                if model.places.contains(where: { $0.id == p }) { show(p) } else { model.notice = "That page isn’t in your menu." }
            }
    }
}
