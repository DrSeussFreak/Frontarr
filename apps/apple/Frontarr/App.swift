import SwiftUI

@main struct FrontarrApp: App {
    @State private var model = Model.shared // Shortcuts use the same one
    @NSApplicationDelegateAdaptor private var delegate: MacDelegate
    var body: some Scene {
        Window("Frontarr", id: "main") { root.frame(minWidth: 760, minHeight: 520).task { await LocalServer.shared.start(for: model) } }
            .defaultSize(width: 1280, height: 820)
            .commands {
                KeyMenus()
                CommandGroup(after: .toolbar) { Button("Reload") { model.changes += 1 }.keyboardShortcut("r") }
                CommandMenu("Playing") {
                    Button(model.sound.playing ? "Pause" : "Play") { model.sound.toggle() }.disabled(model.sound.info == nil)
                    Button("Next") { model.sound.go(1) }.keyboardShortcut(.rightArrow).disabled(model.sound.info == nil)
                    Button("Previous") { model.sound.back() }.keyboardShortcut(.leftArrow).disabled(model.sound.info == nil)
                }
            }
        Settings { settings }
    }
    var root: some View { RootView().environment(model).tint(model.accent) }
    var settings: some View { SettingsWindow().environment(model).tint(model.accent) }
}

final class MacDelegate: NSObject, NSApplicationDelegate {
    func applicationDidFinishLaunching(_ n: Notification) { AtLogin.hideIfOpenedAtLogin() }
    func applicationWillTerminate(_ n: Notification) { MainActor.assumeIsolated { LocalServer.shared.stop() } }
    func applicationShouldTerminateAfterLastWindowClosed(_ s: NSApplication) -> Bool { false } // phones and TVs may be using the server
    func applicationShouldTerminate(_ s: NSApplication) -> NSApplication.TerminateReply {
        // Never in the way of logging out, restarting or shutting down.
        let why = NSAppleEventManager.shared().currentAppleEvent?.attributeDescriptor(forKeyword: AEKeyword(kAEQuitReason))
        guard why == nil, MainActor.assumeIsolated({ LocalServer.shared.running }) else { return .terminateNow }
        let a = NSAlert()
        a.messageText = "Quit Frontarr?"
        a.informativeText = "Your phone, TV and browser use Frontarr on this Mac. They stop working until you open it again."
        a.addButton(withTitle: "Keep It Running")
        a.addButton(withTitle: "Quit")
        if a.runModal() == .alertSecondButtonReturn { return .terminateNow }
        s.hide(nil)
        return .terminateCancel
    }
}

/// The server lives inside the Mac app and stops with it. One that already
/// answers on this Mac is used instead.
@MainActor final class LocalServer {
    static let shared = LocalServer()
    private var process: Process?
    private let hold = Pipe()
    /// The window and a shortcut may both ask; it starts once.
    private var starting: Task<Void, Never>?
    func start(for model: Model) async {
        if starting == nil { starting = Task { await begin(model); starting = nil } }
        await starting?.value
    }
    private func begin(_ model: Model) async {
        if ProcessInfo.processInfo.environment["FRONTARR_ADDRESS"] != nil || !model.onThisMac { return await model.load() }
        if !(await up(model)) {
            let p = Process()
            p.executableURL = Bundle.main.bundleURL.appendingPathComponent("Contents/MacOS/frontarr-server")
            p.environment = ProcessInfo.processInfo.environment.merging(["LISTEN": ":8788", "EXIT_WITH_PARENT": "1"]) { $1 }
            p.standardInput = hold
            do { try p.run() } catch { model.problem = "The Frontarr server didn’t start: \(error.localizedDescription)"; return }
            process = p
            for _ in 0..<60 { if await up(model) { break }; try? await Task.sleep(for: .milliseconds(250)) }
        }
        await model.load()
    }
    private func up(_ m: Model) async -> Bool {
        guard let u = m.url("/healthz") else { return false }
        return ((try? await URLSession.shared.data(for: URLRequest(url: u, timeoutInterval: 2)))?.1 as? HTTPURLResponse)?.statusCode == 200
    }
    var running: Bool { process?.isRunning == true }
    func stop() { process?.terminate() }
}

/// from: the playlist or collection it's played from, so what comes next is worked out there.
struct PlayRequest: Identifiable { let id = UUID(); var key: String; var at = 0.0; var queue: [Card] = []; var live: Channel?; var from = 0 }
struct PlayAction {
    var f: (PlayRequest) -> Void = { _ in }
    @MainActor func card(_ c: Card, over: Bool = false, from: Int = 0) { f(.init(key: c.key, at: over ? 0 : (c.offset ?? 0) / 1000, from: from)) }
    /// Plays a list in order, film or music.
    @MainActor func all(_ cards: [Card], _ m: Model) {
        if cards.first?.type == "track" { return m.sound.play(cards) }
        let l = cards.filter { ["movie", "episode"].contains($0.type) }
        guard let one = l.first else { m.notice = "There’s nothing to play here. Open a title to play it."; return }
        f(.init(key: one.key, at: (one.offset ?? 0) / 1000, queue: Array(l.dropFirst())))
    }
}
extension EnvironmentValues { @Entry var play = PlayAction() }

struct RootView: View {
    @Environment(Model.self) private var model
    @State private var place = "home"
    @State private var path = NavigationPath()
    @State private var who = false
    @State private var columns = NavigationSplitViewVisibility.automatic
    @State private var refreshing = false
    @State private var freshening = false // the Refresh Frontarr box is open
    @State private var playing: PlayRequest?
    @State private var showQueue = false
    @State private var editingSide = false
    @AppStorage("sideNarrow") private var sideNarrow = false
    private var lock: Lock { .shared }
    /// Past the address, the sign-in, the lock and who is watching.
    private var inside: Bool { !model.address.isEmpty && !model.moving && !lock.forgetting && !lock.shut && model.problem == nil && model.me?.signedIn == true && !model.adding && (!model.device.pick || model.opened) }
    var body: some View {
        @Bindable var model = model
        Group {
            if model.address.isEmpty || model.moving { AddressView() }
            else if lock.forgetting { SignInView(reset: true) }
            else if lock.shut, model.problem != nil || model.me?.signedIn == true, model.problem != nil || !model.adding && (!model.device.pick || model.opened) { LockPage() }
            // No server answers, and this Mac kept a copy to read: that shows instead.
            else if model.problem != nil, model.noServer, model.keptReady { ProgressView().task { model.enterCopy() } }
            else if let p = model.problem, !Downloads.shared.items.isEmpty { OfflineView(problem: p) }
            else if let p = model.problem { ContentUnavailableView { Label("Can’t connect", systemImage: "wifi.exclamationmark") } description: { Text(p) } actions: { Button("Try again") { Task { await model.load() } }.mainButton(); Button("Change addresses") { model.moving = true } } }
            else if let me = model.me {
                if !me.signedIn { SignInView() }
                else if model.adding { SignInView(adding: true) }
                else if model.device.pick && !model.opened { WhoPage() }
                else { tabs }
            }
            else { ProgressView() }
        }
        .environment(\.play, PlayAction { begin($0) })
        .foregroundStyle(Color(hex: model.theme.text.value))
        .scrollContentBackground(.hidden)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color(hex: model.theme.bg.value).ignoresSafeArea())
        .preferredColorScheme(model.theme.group == "Light" ? .light : .dark)
        .fontDesign(OwnThemes.design(model.theme.font))
        .onReceive(DistributedNotificationCenter.default().publisher(for: .init("AppleInterfaceThemeChangedNotification")).receive(on: RunLoop.main)) { _ in model.deviceLight = OwnThemes.deviceIsLight }
        .containerBackground(Color(hex: model.theme.bg.value), for: .window)
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in Task { await model.refreshPrefs() }; Tracked.shared.soon() }
        .alert(model.notice ?? "", isPresented: Binding(get: { model.notice != nil && !model.settingsFront }, set: { if !$0 { model.notice = nil } })) { Button("OK") {} }
        .accessibilityHidden(playing != nil)
        .toolbar(playing != nil ? .hidden : .automatic, for: .windowToolbar)
        .overlay { if let p = playing { video(p) } }
        // What's new: once after an update, only when someone is in, and never over a film.
        .overlay { if WhatsNewState.shared.due, inside, playing == nil { WhatsNewOver() } }
        .sheet(isPresented: $showQueue) { QueueView() }
        .onAppear { Together.shared.open = { model.sound.pause(); playing = $0 } }
        .task(id: doorOpen) { answer() }
        .modifier(KeyPages { playing = nil; path = NavigationPath(); place = $0 })
        .onChange(of: lock.shut) { Live.shared.sync(); if lock.shut { playing = nil; showQueue = false; who = false; refreshing = false; freshening = false; model.sound.stop() } }
    }
    /// Something asked for by Siri or Shortcuts waits until someone is in.
    private var doorOpen: String { Door.shared.what == nil || lock.shut || model.me?.signedIn != true || model.device.pick && !model.opened ? "" : "\(Door.shared.count)" }
    /// On the Chromecast when one is in use; live TV stays on this screen.
    private func begin(_ p: PlayRequest) { model.sound.pause(); if Cast.shared.on, p.live == nil { Cast.shared.start(p) } else { playing = p } }
    private func answer() {
        guard !doorOpen.isEmpty, let w = Door.shared.take() else { return }
        switch w {
        case .play(let p): begin(p)
        case .title(let c): playing = nil; path.append(c)
        case .page(let p): playing = nil; path = NavigationPath(); if model.allPlaces.contains(where: { $0.id == p }) { place = p } else { model.notice = "That page isn’t in your menu." }
        case .search(let q): playing = nil; path = NavigationPath(); Door.shared.words = q; place = "search"
        }
    }
    func video(_ p: PlayRequest) -> some View { VideoPage(v: VideoPlayerModel(model, key: p.key, queue: p.queue, live: p.live, from: p.from), at: p.at) { if playing?.id == p.id { playing = nil } }.id(p.id) }

    @State private var miniHeight: CGFloat = 0
    @ViewBuilder var tabs: some View {
        NavigationSplitView(columnVisibility: $columns) {
            Group {
                if editingSide { SideEditor(done: { editingSide = false }) }
                else {
                    // Home and Search, then the groups (MenuGroups): each has a heading that folds what is under it.
                    let lay = model.sideMenu, by = Dictionary(model.places.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
                    List(selection: Binding(get: { place }, set: { if let v = $0 { if place != v { path = NavigationPath() }; place = v } })) {
                        ForEach(lay.top.compactMap { by[$0] }) { sideRow($0) }
                        ForEach(lay.groups) { g in
                          if g.single { Section { ForEach(g.items.compactMap { by[$0] }) { sideRow($0) } } } else {
                            Section(isExpanded: Binding(get: { !g.shut }, set: { open in if open == g.shut { model.fold(g.id) } })) {
                                ForEach(g.items.compactMap { by[$0] }) { sideRow($0) }
                            } header: {
                                // A folded group still says the page you are on is in it.
                                if sideNarrow { Divider().help(g.title).accessibilityLabel(Text(LocalizedStringKey(g.title))) }
                                else { Text(LocalizedStringKey(g.title)).foregroundStyle(g.shut && g.items.contains(place ?? "") ? AnyShapeStyle(model.accent) : AnyShapeStyle(.secondary)) }
                            }
                          }
                        }
                        Section {
                            Button { editingSide = true } label: { Label(sideNarrow ? "" : "Edit menu", systemImage: "slider.horizontal.3") }.buttonStyle(.plain).selectionDisabled().help("Move, hide and rename what’s in the menu").accessibilityLabel("Edit menu")
                            Button { freshening = true } label: { Label(sideNarrow ? "" : "Refresh Frontarr", systemImage: "arrow.clockwise") }.buttonStyle(.plain).selectionDisabled().help("Reads Plex again. Nothing is scanned.").accessibilityLabel("Refresh Frontarr")
                            if model.me?.owner == true { Button { refreshing = true } label: { Label(sideNarrow ? "" : "Scan Plex libraries", systemImage: "arrow.triangle.2.circlepath") }.buttonStyle(.plain).selectionDisabled().help("Plex looks for new files in the libraries you choose").accessibilityLabel("Scan Plex libraries") }
                        }
                    }.listStyle(.sidebar)
                }
            }.scrollContentBackground(.hidden).background(Color(hex: (model.theme.side ?? model.theme.panel).value).ignoresSafeArea()).navigationSplitViewColumnWidth(min: sideNarrow && !editingSide ? 56 : 170, ideal: editingSide ? 320 : sideNarrow ? 60 : 210)
                .safeAreaInset(edge: .bottom) {
                    VStack(alignment: .leading, spacing: 0) {
                        // A second way out of Edit menu, in the part of the sidebar that never scrolls.
                        if editingSide {
                            Button { editingSide = false } label: { Label("Done editing the menu", systemImage: "checkmark.circle.fill").fontWeight(.semibold) }
                                .buttonStyle(.plain).padding([.horizontal, .top], 10).help("Stop editing the menu").accessibilityLabel("Done editing the menu")
                        }
                        // Settings is always the last thing in the menu, whatever is scrolled.
                        if !editingSide {
                            Button { if place != "settings" { path = NavigationPath() }; place = "settings" } label: { Label(sideNarrow ? "" : "Settings", systemImage: "gearshape").fontWeight(place == "settings" ? .semibold : .regular).foregroundStyle(place == "settings" ? AnyShapeStyle(model.accent) : AnyShapeStyle(.primary)).frame(maxWidth: .infinity, alignment: .leading).contentShape(Rectangle()) }
                                .buttonStyle(.plain).padding([.horizontal, .top], 10).help("Settings").accessibilityLabel("Settings").accessibilityAddTraits(place == "settings" ? .isSelected : [])
                        }
                        // Which way in: home, away, or no server (Way).
                        WaySign(narrow: sideNarrow && !editingSide).padding([.horizontal, .top], 10).padding(.leading, sideNarrow && !editingSide ? 6 : 2)
                        Button { who = true } label: { HStack(spacing: 8) { Face(name: model.me?.name ?? "", thumb: model.device.accounts.first { $0.on == true }?.thumb, size: 22); Text(model.me?.name.map(model.person) ?? "Accounts").lineLimit(1) }.contentShape(Rectangle()) }.buttonStyle(.plain).padding(10).help("Accounts: switch, add or sign out")
                    }.frame(maxWidth: .infinity, alignment: .leading)
                        // The bar for what's playing lies over the window's bottom edge, so these stay above it.
                        .padding(.bottom, miniHeight)
                        // The menu scrolls behind these, so it must not show through.
                        .background(Color(hex: (model.theme.side ?? model.theme.panel).value))
                        .overlay(alignment: .top) { Divider() }
                }
        } detail: {
            if let p = model.allPlaces.first(where: { $0.id == place }) ?? model.places.first {
                page(p).safeAreaInset(edge: .top, spacing: 0) {
                    // On the Mac's own copy: said quietly, above every page.
                    if model.onCopy { VStack(spacing: 2) { Text("Offline. This is what this Mac kept, as it was \((model.keptAsOf ?? .now).formatted(date: .abbreviated, time: .shortened)).").font(.caption).foregroundStyle(.secondary).frame(maxWidth: .infinity, alignment: .leading).padding(.horizontal, 16).padding(.top, 5).padding(.bottom, model.keptWaiting > 0 ? 0 : 5)
                        // What was changed here meanwhile is kept, and goes to the server when it answers.
                        if model.keptWaiting > 0 { Text(model.keptWaiting == 1 ? "One change waits for the server." : "\(model.keptWaiting) changes wait for the server.").font(.caption).foregroundStyle(.secondary).frame(maxWidth: .infinity, alignment: .leading).padding(.horizontal, 16).padding(.bottom, 5) } } }
                }
            }
        }
        // Always in sight: who is signed in, which server, switching and signing out.
        .toolbar { ToolbarItem(placement: columns == .detailOnly ? .navigation : .primaryAction) { AccountMenu(who: $who) }; ToolbarItem(placement: .primaryAction) { CastButton() } }
        .sheet(isPresented: $who) { WhoIsWatching() }
        .sheet(isPresented: $refreshing) { RefreshLibraries() }
        .sheet(isPresented: $freshening) { RefreshFrontarr() }
        .safeAreaInset(edge: .bottom, spacing: 0) { VStack(spacing: 0) { mini }.onGeometryChange(for: CGFloat.self) { $0.size.height } action: { miniHeight = $0 } }
    }
    @ViewBuilder private func sideRow(_ p: Model.Place) -> some View {
        if sideNarrow { Image(systemName: p.icon).help(p.title).accessibilityLabel(p.title).tag(p.id) } else { Label(p.title, systemImage: p.icon).tag(p.id) }
    }
    @ViewBuilder var mini: some View { if Cast.shared.on { CastBar() }; if model.sound.info != nil { MiniPlayer { showQueue = true } } }
    func page(_ p: Model.Place) -> some View {
        NavigationStack(path: $path) {
            PlaceView(place: p).themed()
                .navigationDestination(for: Card.self) { DetailView(key: $0.key, name: $0.title).themed() }
                .navigationDestination(for: ListInfo.self) { ListView(id: $0.id, name: $0.name).themed() }
                .navigationDestination(for: ShelfBook.self) { BookView(id: $0.id, name: $0.title).themed() }
                .navigationDestination(for: ShelfSeries.self) { ShelfSeriesView(series: $0).themed() }
        }.id(p.id)
    }
}

/// A page in the colours of the chosen theme, its title bar included.
private struct Themed: ViewModifier {
    @Environment(Model.self) private var model
    func body(content: Content) -> some View {
        let bg = Color(hex: model.theme.bg.value)
        content.scrollContentBackground(.hidden).frame(maxWidth: .infinity, maxHeight: .infinity).background(bg.ignoresSafeArea())
            .toolbarBackground(bg, for: .windowToolbar)
    }
}
extension View { func themed() -> some View { modifier(Themed()) } }

struct PlaceView: View {
    let place: Model.Place
    var body: some View {
        Group {
            switch place.id {
            case "home": HomeView()
            case "search": SearchView()
            case "live": GuideView()
            case "dvr": RecordingsView()
            case "watchlist", "smart", "fixed", "collection": ListsView(kind: place.id)
            case "arr": Proved { ArrView() }
            case "apps": ArrListsView()
            case "checkup": CheckupView()
            case "activity": Proved { ActivityView() }
            case "libraries": Proved { LibrariesView() }
            case "hooks": Proved { Form { WebhookSettings() }.formStyle(.grouped).navigationTitle("Webhooks") }
            case "year": YearView()
            case "reports": ReportsView()
            case "together": TogetherPage()
            case "remote": RemotePage()
            case "foryou": ForYouView()
            case "bt/history", "bt/calendar", "bt/year": BTPageView(start: "/" + place.id.dropFirst(3))
            case "downloads": DownloadsPage()
            case let s where s.hasPrefix("abs"): ShelfView(library: String(s.dropFirst(3)))
            case "settings": Proved { SettingsView() }
            default: if let n = place.list { ListView(id: n, name: place.title) } else if let l = place.library { if l.type == "photo" { PhotoLibraryView(library: l) } else { LibraryView(library: l) } }
            }
        }.navigationTitle(place.title)
    }
}

struct AddressView: View {
    @Environment(Model.self) private var model
    @State private var home = ""
    @State private var away = ""
    @State private var busy = false
    var body: some View {
        Form {
            Section { Text("Frontarr").font(.largeTitle.bold()); Text("Where is your Frontarr server? The home address is used whenever it answers, the away address everywhere else. One of them is enough.") }
            Section {
                field("Home address", $home, "192.168.1.20:8788")
                field("Away address", $away, "https://frontarr.example.com")
                Button("Connect") { go(full(home, "http://"), full(away, "https://")) }.disabled(home.isEmpty && away.isEmpty || busy)
                if model.moving && !model.address.isEmpty {
                    Button("Cancel", role: .cancel) { model.moving = false; if model.me == nil { Task { await model.load() } } }.keyboardShortcut(.cancelAction).disabled(busy)
                }
            }
            Section("No server yet?") {
                Text("Frontarr’s server is best run in Docker on a computer that is always on, so every device can reach it. This app also has one inside: it only runs while the app is open.").foregroundStyle(.secondary)
                Button("Use the server in this Mac app") { go(Model.thisMac, "") }.disabled(busy)
            }
        }.formStyle(.grouped)
            .onAppear { if home.isEmpty && away.isEmpty { home = model.home == Model.thisMac ? "" : model.home.replacingOccurrences(of: "http://", with: ""); away = model.away } }
    }
    func field(_ name: String, _ t: Binding<String>, _ hint: String) -> some View {
        LabeledContent(name) { TextField(name, text: t, prompt: Text(hint)).labelsHidden().textFieldStyle(.roundedBorder).autocorrectionDisabled().frame(maxWidth: 380) }
    }
    func full(_ t: String, _ way: String) -> String {
        var a = t.trimmingCharacters(in: .whitespaces)
        while a.hasSuffix("/") { a.removeLast() }
        return a.isEmpty || a.contains("://") ? a : way + a
    }
    func go(_ h: String, _ a: String) {
        if !a.isEmpty && !a.hasPrefix("https://") { model.notice = "The away address has to start with https://, so nobody on the way can read your sign-in."; return }
        busy = true
        Task { if let p = await model.connect(h, a) { model.notice = p } else { model.moving = false }; busy = false }
    }
}

struct SignInView: View {
    @Environment(Model.self) private var model
    @Environment(\.openURL) private var openURL
    @State private var code: String?
    @State private var choose: [Choice] = []
    @State private var work: Task<Void, Never>?
    struct Choice: Codable, Identifiable { var id, name: String }
    private struct Ask: Encodable { var code: Bool; var reset = false }
    private struct Started: Decodable { var id: String; var code, url: String? }
    private struct Check: Encodable { var id, server: String }
    private struct Answer: Decodable { var done, waiting: Bool?; var choose: [Choice]? }
    /// Another account for this device, with someone signed in already.
    var adding = false
    /// The lock was forgotten: this sign-in takes it off.
    var reset = false
    @State private var id = ""
    var body: some View {
        VStack(spacing: 18) {
            Text("Frontarr").font(.largeTitle.bold())
            if !choose.isEmpty {
                Text("Which server should Frontarr use?")
                ForEach(choose) { c in Button(c.name) { poll(c.id) }.buttonStyle(.bordered) }
            } else if let code {
                Text("On any device, open plex.tv/link and enter this code:")
                Text(code).font(.system(size: 48, weight: .bold, design: .monospaced)).textSelection(.enabled)
                Button("Open plex.tv/link") { openURL(URL(string: "https://plex.tv/link")!) }
                ProgressView("Waiting for Plex…")
            } else {
                if reset { Text("Sign in to Plex again as \(model.me?.name.map(model.person) ?? "yourself") and the lock comes off. You can put a new one on afterwards; nothing else changes. Enter the code where that account is signed in to Plex.\n\nA child, or anyone without a Plex sign-in of their own: the owner of the server can sign in instead.").foregroundStyle(.secondary).frame(maxWidth: 460) }
                else if adding { Text("Sign in with the Plex account to add. Enter the code where that person is signed in to Plex.").foregroundStyle(.secondary) }
                else if !model.device.accounts.isEmpty {
                    // Others who use this Mac can step in without signing in again.
                    Text("Choose an account, or add one.").foregroundStyle(.secondary)
                    WhoGrid(home: false) { _ in }
                } else { Text(model.me?.setUp == true ? "Use your own Plex account." : "Start with the account that owns your Plex server.").foregroundStyle(.secondary) }
                Button("Sign in with Plex", action: begin).mainButton().controlSize(.large)
            }
            if reset { Button("Cancel") { work?.cancel(); Lock.shared.forgetting = false } }
            else if adding { Button("Cancel") { work?.cancel(); model.adding = false } }
            else { VStack(spacing: 6) {
                Text("Frontarr address: \(model.address)").font(.callout).foregroundStyle(.secondary).textSelection(.enabled)
                Button("Change addresses") { work?.cancel(); model.moving = true }.buttonStyle(.borderless)
            }.padding(.top, 24) }
        }.multilineTextAlignment(.center).padding(30).frame(maxWidth: .infinity, maxHeight: .infinity).onDisappear { work?.cancel() }
    }
    func begin() { Task { await model.attempt { let s: Started = try await model.post("login/start", Ask(code: true, reset: reset)); id = s.id; code = s.code; poll("") } } }
    func poll(_ server: String) {
        work?.cancel()
        choose = []
        work = Task {
            let ok = await model.attempt {
                while !Task.isCancelled {
                    let a: Answer = try await model.post("login/check", Check(id: id, server: server))
                    if a.done == true { model.opened = true; await model.load(); model.adding = false; Lock.shared.forgetting = false; model.changes += 1; return }
                    if let c = a.choose { choose = c; return }
                    try await Task.sleep(for: .seconds(2))
                }
            }
            if !ok { code = nil }
        }
    }
}
