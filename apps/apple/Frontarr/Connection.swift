import CoreLocation
import CoreWLAN
import Network
import SwiftUI

/// The optional "Home Wi-Fi" names. Only a hint for which address to try first:
/// an address still has to prove itself. The names stay on this Mac.
@MainActor @Observable final class HomeWiFi {
    static let shared = HomeWiFi()
    var names: [String] = UserDefaults.standard.stringArray(forKey: "homeWifi") ?? [] { didSet { UserDefaults.standard.set(names, forKey: "homeWifi") } }
    @ObservationIgnored private let location = CLLocationManager()
    enum Place { case home, elsewhere, unknown }
    /// The Wi-Fi in use. Nothing on a cable, with Wi-Fi off, or when macOS won't say.
    var current: String? { names.isEmpty ? nil : now }
    private var now: String? { CWWiFiClient.shared().interface()?.ssid() }
    /// A cable, or a VPN, may well lead home, whatever the Wi-Fi is called.
    var place: Place {
        guard let n = current else { return .unknown }
        if names.contains(n) { return .home }
        return throughOther ? .unknown : .elsewhere
    }
    private var throughOther: Bool { let p = watch.currentPath; return p.usesInterfaceType(.wiredEthernet) || p.usesInterfaceType(.other) }
    @ObservationIgnored private let watch = NWPathMonitor()
    @ObservationIgnored private var moved: Task<Void, Never>?
    private init() {
        // Came home, or left: look again once the new network has settled.
        watch.pathUpdateHandler = { p in
            guard p.status == .satisfied else { return }
            Task { @MainActor in HomeWiFi.shared.networkChanged() }
        }
        watch.start(queue: .global(qos: .utility))
    }
    private func networkChanged() {
        moved?.cancel()
        moved = Task {
            try? await Task.sleep(for: .milliseconds(2500))
            guard !Task.isCancelled, let m = Downloads.shared.model, m.me != nil else { return }
            if await m.choose() { m.changes += 1 }
        }
    }
    /// macOS only tells the name with Location Services allowed, so it is asked
    /// for here, when someone uses the field, and never before.
    func askForName() async -> String? {
        if location.authorizationStatus == .notDetermined {
            location.requestWhenInUseAuthorization()
            for _ in 0..<120 where location.authorizationStatus == .notDetermined { try? await Task.sleep(for: .milliseconds(500)) }
        }
        return now
    }
    static func list(_ typed: String) -> [String] {
        var out: [String] = []
        for n in typed.split(separator: ",").map({ $0.trimmingCharacters(in: .whitespaces) }) where !n.isEmpty && !out.contains(n) { out.append(n) }
        return out
    }
}

/// The Frontarr servers this Mac has used, so switching is one click. Each
/// keeps its own sign-in.
@MainActor @Observable final class Servers {
    static let shared = Servers()
    struct One: Codable, Identifiable, Hashable {
        var home, away: String
        var name: String?
        var id: String { home + "|" + away }
        func has(_ address: String) -> Bool { !address.isEmpty && (home == address || away == address) }
        var bases: [String] { [home, away].filter { !$0.isEmpty } }
        var title: String { name?.isEmpty == false ? name! : Self.short(bases.first ?? "") }
        @MainActor var where_: String { bases.map { $0 == Model.thisMac ? "in this Mac app" : Self.short($0) }.joined(separator: " · ") }
        static func short(_ a: String) -> String { a.replacingOccurrences(of: "https://", with: "").replacingOccurrences(of: "http://", with: "") }
        var signedIn: Bool { bases.contains { b in URL(string: b + "/").flatMap { HTTPCookieStorage.shared.cookies(for: $0) }?.contains { $0.name == "frontarr" } == true } }
    }
    private(set) var all: [One] = (UserDefaults.standard.data(forKey: "servers").flatMap { try? JSONDecoder().decode([One].self, from: $0) }) ?? [] {
        didSet { UserDefaults.standard.set(try? JSONEncoder().encode(all), forKey: "servers") }
    }
    /// The server in use, kept with its newest addresses and name.
    func note(_ home: String, _ away: String, _ name: String?) {
        let n = One(home: home, away: away, name: name)
        if let i = all.firstIndex(where: { $0.has(home) || $0.has(away) }) { if all[i] != n { all[i] = n } } else { all.append(n) }
    }
    func forget(_ s: One) { all.removeAll { $0.id == s.id } }
    /// Ends the sign-in at a server that isn't the one in use.
    func signOut(_ s: One) async {
        for b in s.bases {
            guard let u = URL(string: b + "/api/logout"), let top = URL(string: b + "/") else { continue }
            let mine = (HTTPCookieStorage.shared.cookies(for: top) ?? []).filter { $0.name == "frontarr" }
            guard !mine.isEmpty else { continue }
            var r = URLRequest(url: u, timeoutInterval: 6)
            r.httpMethod = "POST"; r.httpBody = Data("{}".utf8); r.setValue("application/json", forHTTPHeaderField: "Content-Type")
            _ = try? await URLSession.shared.data(for: r)
            mine.forEach(HTTPCookieStorage.shared.deleteCookie)
        }
        all = all + [] // the rows read the sign-in again
    }
}

/// Frontarr's own two addresses, as text with Change, so a stray click changes nothing.
struct FrontarrAddresses: View {
    @Environment(Model.self) private var model
    @State private var changing = false
    @State private var back = false
    @State private var note = ""
    static var before: [String]? {
        get { UserDefaults.standard.stringArray(forKey: "addressesBefore") }
        set { UserDefaults.standard.set(newValue, forKey: "addressesBefore") }
    }
    var body: some View {
        Section {
            line("Home", model.home)
            line("Away", model.away)
            if !model.home.isEmpty && !model.away.isEmpty {
                Picker("Use", selection: Binding(get: { model.which }, set: { model.pick($0) })) { Text("Automatic").tag("auto"); Text("Home only").tag("home"); Text("Away only").tag("away") }
            }
            LabeledContent("Home Wi-Fi", value: HomeWiFi.shared.names.isEmpty ? "Not set" : HomeWiFi.shared.names.joined(separator: ", "))
            HStack {
                Button("Change…") { changing = true }
                if let b = Self.before, b.count == 2, b != [model.home, model.away] { Button("Put back…") { back = true } }
                Text(note).foregroundStyle(.secondary)
            }
        } header: { Text("Frontarr addresses") } footer: { Text("Where this Mac finds Frontarr. Home is used when it answers, away everywhere else. It switches by itself.") }
        .sheet(isPresented: $changing) { FrontarrAddressEditor { note = $0 } }
        .confirmationDialog("Put back the addresses from before the last change?", isPresented: $back) {
            Button("Put back") { Task {
                guard let b = Self.before, b.count == 2 else { return }
                let now = [model.home, model.away]
                Self.before = now
                if let p = await model.keepAddresses(b[0], b[1]) { Self.before = b; note = p } else { note = "Put back." }
            } }
        } message: { Text("Home: \(shown(Self.before?.first))\nAway: \(shown(Self.before?.last))") }
    }
    private func shown(_ s: String?) -> String { s?.isEmpty == false ? (s == Model.thisMac ? "The server in this Mac app" : s!) : "not set" }
    private func line(_ name: String, _ v: String) -> some View {
        LabeledContent(name) { HStack {
            if !v.isEmpty, v == model.address { Text("In use").font(.caption.bold()).padding(.horizontal, 7).padding(.vertical, 2).background(.tint.opacity(0.25), in: .capsule) }
            Text(v.isEmpty ? "Not set" : shown(v)).textSelection(.enabled)
        } }
    }
}

/// Nothing changes until Save, which first tries each address and says next to it what's wrong.
struct FrontarrAddressEditor: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    let saved: (String) -> Void
    @State private var home = ""
    @State private var away = ""
    @State private var wifi = ""
    @State private var tried: [String: (ok: Bool, why: String)] = [:]
    @State private var problem = ""
    @State private var wifiNote = ""
    @State private var busy = false
    /// The addresses the last try was about; typing again needs another try.
    @State private var triedFor = ""
    private var failed: Bool { tried.values.contains { !$0.ok } }
    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Frontarr addresses").font(.title2.bold())
            Text("One of the two is enough. Nothing changes until you save.").foregroundStyle(.secondary)
            field("Home address", $home, "192.168.1.20 or http://192.168.1.20:8788", tried["home"])
            field("Away address", $away, "frontarr.example.com or https://frontarr.example.com", tried["away"])
            VStack(alignment: .leading, spacing: 4) {
                Text("Home Wi-Fi (optional)").bold()
                HStack {
                    TextField("Home Wi-Fi", text: $wifi, prompt: Text("")).labelsHidden().textFieldStyle(.roundedBorder).autocorrectionDisabled()
                    Button("Use the one I’m on now") { Task { await useCurrent() } }
                }
                Text("The name of your Wi-Fi at home; several with commas between. On it, home is tried first and for longer. On another Wi-Fi, away is used at once. The name stays on this Mac.").font(.caption).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                if !wifiNote.isEmpty { Text(wifiNote).font(.callout).foregroundStyle(.orange).fixedSize(horizontal: false, vertical: true) }
            }
            if !problem.isEmpty { Text(problem).foregroundStyle(.orange).fixedSize(horizontal: false, vertical: true) }
            HStack {
                if busy { ProgressView().controlSize(.small); Text("Trying…").foregroundStyle(.secondary) }
                Spacer()
                Button("Cancel", role: .cancel) { dismiss() }.keyboardShortcut(.cancelAction)
                if failed && triedFor == home + "|" + away { Button("Save anyway") { run { await store() } }.disabled(busy) }
                Button("Save") { run { await test() } }.keyboardShortcut(.defaultAction).disabled(busy)
            }
        }.padding(20).frame(width: 500)
        .onAppear { home = model.home == Model.thisMac ? "" : model.home; away = model.away; wifi = HomeWiFi.shared.names.joined(separator: ", ") }
        .onChange(of: home + "|" + away) { if home + "|" + away != triedFor { tried = [:]; problem = "" } }
    }
    private func field(_ name: String, _ t: Binding<String>, _ eg: String, _ r: (ok: Bool, why: String)?) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(name).bold()
            TextField(name, text: t, prompt: Text("")).labelsHidden().textFieldStyle(.roundedBorder).autocorrectionDisabled().disabled(busy)
            Text("For example " + eg).font(.caption).foregroundStyle(.secondary)
            if let r { Label(r.why, systemImage: r.ok ? "checkmark.circle" : "exclamationmark.triangle").font(.callout).foregroundStyle(r.ok ? .green : .orange).fixedSize(horizontal: false, vertical: true) }
        }
    }
    /// Fills in http://, Frontarr's port and https://; drops spaces and a last slash.
    static func clean(_ typed: String, away: Bool) -> String {
        var a = typed.filter { !$0.isWhitespace }
        while a.hasSuffix("/") { a.removeLast() }
        guard !a.isEmpty, !a.contains("://") else { return a }
        a = (away ? "https://" : "http://") + a
        if !away, URLComponents(string: a)?.port == nil { a += ":8788" }
        return a
    }
    private func run(_ f: @escaping () async -> Void) { busy = true; problem = ""; Task { await f(); busy = false } }
    private func useCurrent() async {
        wifiNote = ""
        guard let n = await HomeWiFi.shared.askForName(), !n.isEmpty else {
            wifiNote = "macOS didn’t tell the Wi-Fi’s name. It only does with Location Services allowed for Frontarr (System Settings › Privacy & Security), and on a cable there is no name. You can type it instead."
            return
        }
        if !HomeWiFi.list(wifi).contains(n) { wifi = (HomeWiFi.list(wifi) + [n]).joined(separator: ", ") }
    }
    private func test() async {
        home = Self.clean(home, away: false); away = Self.clean(away, away: true)
        triedFor = home + "|" + away; tried = [:]
        guard !home.isEmpty || !away.isEmpty else { problem = "Give at least one address."; return }
        if !away.isEmpty && !away.hasPrefix("https://") { tried["away"] = (false, "The away address has to start with https://, so nobody on the way can read your sign-in."); problem = "Not saved."; triedFor = ""; return }
        async let h = home.isEmpty ? nil : model.tryOut(home)
        async let a = away.isEmpty ? nil : model.tryOut(away)
        let (rh, ra) = await (h, a)
        if let rh { tried["home"] = rh }
        if let ra { tried["away"] = ra }
        if failed { problem = "Not saved yet: one address doesn’t work from this Mac right now. If you’re sure it’s right, for example an away address that only works away from home, save it anyway." } else { await store() }
    }
    private func store() async {
        let before = [model.home, model.away]
        // Kept first: the window draws itself again as soon as the addresses change, and Put back has to be there then.
        let older = FrontarrAddresses.before
        if before != [home, away] { FrontarrAddresses.before = before }
        if let p = await model.keepAddresses(home, away) { FrontarrAddresses.before = older; problem = p; return }
        HomeWiFi.shared.names = HomeWiFi.list(wifi)
        saved("Saved."); dismiss()
    }
}

/// Every Frontarr server this Mac has used: switch, sign out of one, or remove it.
struct FrontarrServers: View {
    @Environment(Model.self) private var model
    @State private var busy = false
    var body: some View {
        Section {
            ForEach(Servers.shared.all) { s in
                let on = s.has(model.address)
                HStack {
                    VStack(alignment: .leading, spacing: 2) { Text(s.title); Text(s.where_).font(.caption).foregroundStyle(.secondary) }
                    Spacer()
                    if on { Text("In use").font(.caption.bold()).padding(.horizontal, 7).padding(.vertical, 2).background(.tint.opacity(0.25), in: .capsule) }
                    else { Button("Switch") { go(s) } }
                    if on { Button("Sign out") { Task { await model.signOut() } } }
                    else if s.signedIn { Button("Sign out") { Task { await Servers.shared.signOut(s) } } }
                    if !on { Button("Remove") { Task { await Servers.shared.signOut(s); Servers.shared.forget(s) } } }
                }.disabled(busy)
            }
            Button("Add a server…") { model.moving = true; NSApp.windows.first { $0.identifier?.rawValue.hasPrefix("main") == true }?.makeKeyAndOrderFront(nil) }
        } header: { Text("Frontarr servers") } footer: { Text("Each server keeps its own sign-in. Removing one signs this Mac out of it; nothing on the server changes.") }
    }
    private func go(_ s: Servers.One) {
        busy = true
        Task { if let p = await model.connect(s.home, s.away) { model.notice = p } else { model.changes += 1 }; busy = false }
    }
}

/// The Settings window (Cmd-comma): everything in one place, in tabs.
struct SettingsWindow: View {
    @Environment(Model.self) private var model
    @Environment(\.controlActiveState) private var active
    var body: some View {
        @Bindable var model = model
        Group {
            if model.me?.signedIn == true, !Lock.shared.shut {
                Proved {
                    TabView {
                        Tab("General", systemImage: "gearshape") { SettingsView(part: .general) }
                        Tab("Home", systemImage: "house") { SettingsView(part: .home) }
                        Tab("Connection", systemImage: "network") { SettingsView(part: .connection) }
                        if model.me?.owner == true { Tab("Webhooks", systemImage: "bell") { SettingsView(part: .webhooks) } }
                        Tab("Account", systemImage: "person.crop.circle") { SettingsView(part: .account) }
                    }
                }
            } else {
                // Not signed in, or the server is out of reach: the addresses can still be put right.
                Form { FrontarrAddresses(); FrontarrServers() }.formStyle(.grouped)
            }
        }
        .frame(minWidth: 620, idealWidth: 680, minHeight: 480, idealHeight: 600)
        .preferredColorScheme(model.theme.group == "Light" ? .light : .dark)
        .onChange(of: active, initial: true) { model.settingsFront = active == .key }
        .onDisappear { model.settingsFront = false }
        .alert(model.notice ?? "", isPresented: Binding(get: { model.notice != nil && model.settingsFront }, set: { if !$0 { model.notice = nil } })) { Button("OK") {} }
    }
}

/// Always in sight in the toolbar: who is signed in, which server, and the way to the rest.
struct AccountMenu: View {
    @Environment(Model.self) private var model
    @Environment(\.openSettings) private var openSettings
    @Binding var who: Bool
    var body: some View {
        let name = model.me?.name.map(model.person) ?? ""
        let near = model.address == model.home
        Menu {
            Section("\(name) · \(model.me?.server ?? "")") {
                Text(model.onThisMac ? "Frontarr in this Mac app" : "Frontarr at \(Servers.One.short(model.address)) (\(near ? "home" : "away"))")
            }
            Button("Accounts…") { who = true }
            Button("Settings…") { openSettings() }.keyboardShortcut(",")
            Section("Frontarr server") {
                ForEach(Servers.shared.all.filter { !$0.has(model.address) }) { s in
                    Button("Switch to \(s.title)") { Task { if let p = await model.connect(s.home, s.away) { model.notice = p } else { model.changes += 1 } } }
                }
                Button("Add a server…") { model.moving = true }
            }
            Button("Sign out \(name)") { Task { await model.signOut() } }
        } label: {
            HStack(spacing: 6) { Face(name: model.me?.name ?? "", thumb: model.device.accounts.first { $0.on == true }?.thumb, size: 22); Text(name).lineLimit(1) }
        }
        .help("Account, server and settings")
        .accessibilityLabel("Account: \(name)")
    }
}
