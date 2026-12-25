import CommonCrypto
import CryptoKit
import LocalAuthentication
import SwiftUI

// The lock on an account: a PIN or password on top of the Plex sign-in, with
// Touch ID or Face ID as a quicker way in. Off unless someone turns it on.
// The server keeps the door and refuses everything while it's shut (lock.go);
// this asks for it and says when nobody is here any more.
//
// With the server out of reach, a locked app still opens its downloads, and
// nothing else, after a local unlock: Touch ID, or the PIN or password checked
// against a slow salted hash kept on this device since it was last accepted by
// the server, with the same growing waits. A device where it was never typed
// has no such hash and needs the server once. When the server is back it is
// asked to unlock with what was given, or the app asks again.

struct LockInfo: Decodable {
    struct When: Codable, Equatable { var open = true; var away = 15; var danger = true }
    struct Key: Decodable, Identifiable { var id, kind, name: String; var here: Bool? }
    var on = false
    var kind: String?
    var locked: Bool?
    var proved: Bool?
    var when: When?
    var keys: [Key]?
    var wait: Int?
    var set: Int?
}

@MainActor @Observable final class Lock {
    static let shared = Lock()
    @ObservationIgnored private weak var model: Model?
    private(set) var info: LockInfo?
    /// Nothing of Frontarr shows, only the way in.
    private(set) var shut = false
    /// The server refuses this sign-in. While something downloads, an app left alone shuts its screen first and the server's door when that's done.
    private(set) var serverShut = false
    /// Signing in to Plex again, to take a forgotten lock off.
    var forgetting = false
    var needsProof: Bool { info?.on == true && info?.when?.danger != false && Date.now.timeIntervalSince(provedAt) > 9 * 60 }
    private var provedAt = Date.distantPast

    @ObservationIgnored private var lastUse = Date.now
    @ObservationIgnored private var lastWatched = Date.distantPast
    @ObservationIgnored private var told = false
    @ObservationIgnored private var tellLater = false
    /// Shut by this app, which only an unlock undoes: the server may not have heard yet.
    @ObservationIgnored private var closedHere = false
    @ObservationIgnored private var openedHere = false
    /// What was given while the server was away, to unlock it with when it's back. In memory only.
    @ObservationIgnored private var spare: String?
    @ObservationIgnored private var context: LAContext?

    /// What this device remembers of the lock, one per person, for when the server can't be reached.
    struct Kept: Codable {
        var kind = "pin", when = LockInfo.When()
        var set = 0
        var salt: Data?, hash: Data?
        var key: Data?, keyID: String?
        var fails = 0, wait = Date.distantPast
        var shut = true
        var seen = Date.distantPast
    }
    private struct File: Codable { var who = ""; var people: [String: Kept] = [:] }
    @ObservationIgnored private var file = File()
    private static let place = URL.applicationSupportDirectory.appending(path: "Frontarr/lock.json")
    private func save() {
        try? FileManager.default.createDirectory(at: Self.place.deletingLastPathComponent(), withIntermediateDirectories: true)
        guard let d = try? JSONEncoder().encode(file) else { return }
        try? d.write(to: Self.place, options: .atomic)
        try? FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: Self.place.path)
    }
    var kept: Kept? { get { file.people[file.who] } set { file.people[file.who] = newValue; save() } }
    var name: String { file.who }
    var word: String { (info?.kind ?? kept?.kind) == "password" ? "password" : "PIN" }
    var offline: Bool { model?.problem != nil || model?.onCopy == true }

    func attach(_ m: Model) {
        model = m
        if let d = try? Data(contentsOf: Self.place), let f = try? JSONDecoder().decode(File.self, from: d) { file = f }
        if let k = kept { closedHere = k.shut; shut = k.shut || k.when.open || k.when.away > 0 && Date.now.timeIntervalSince(k.seen) > Double(k.when.away * 60) }
        NSEvent.addLocalMonitorForEvents(matching: [.keyDown, .leftMouseDown, .rightMouseDown, .scrollWheel, .mouseMoved]) { e in MainActor.assumeIsolated { Lock.shared.used() }; return e }
        NotificationCenter.default.addObserver(forName: NSApplication.didBecomeActiveNotification, object: nil, queue: .main) { _ in MainActor.assumeIsolated { Lock.shared.look() } }
        Task { while !Task.isCancelled { try? await Task.sleep(for: .seconds(10)); look() } }
    }

    // ---- when it shuts ----

    /// Somebody is here, or something plays.
    func used(watching: Bool = false) {
        // Coming back after the time was up isn't being here all along.
        look()
        guard !shut else { return }
        lastUse = .now
        if watching { lastWatched = .now }
        if let k = kept, Date.now.timeIntervalSince(k.seen) > 20 { kept?.seen = .now }
    }
    private func look() {
        if model?.sound.playing == true { lastUse = .now }
        if tellLater, !downloading { tellLater = false; tell() }
        guard !shut, let away = kept?.when.away, away > 0, Date.now.timeIntervalSince(lastUse) > Double(away * 60) else { return }
        close()
    }
    private var downloading: Bool { Downloads.shared.items.values.contains { !$0.done && !$0.failed } }
    /// Shuts it now.
    func close() {
        guard kept != nil else { return }
        shut = true; closedHere = true; openedHere = false; spare = nil; context = nil; provedAt = .distantPast
        kept?.shut = true
        if downloading { tellLater = true } else { tell() }
    }
    private struct Now: Encodable { var opened = false }
    private struct Shut: Decodable { var locked: Bool? }
    private func tell() { serverShut = true; Task { try? await model?.tell("lock/now", Now()) } }
    /// The server said it's locked.
    func refused() {
        guard !serverShut || !shut else { return }
        serverShut = true
        if !shut { shut = true; kept?.shut = true; Task { if let model { await read(model.me) } } }
    }
    /// Once each time the app starts: the lock may be one that asks then.
    func appOpened() async {
        guard !told, let model else { return }
        do { let _: Shut = try await model.post("lock/now", Now(opened: true)); told = true } catch let f as Failure { told = f.signedOut || !f.localizedDescription.contains("reach") }
        catch { }
    }
    /// Reads the lock of whoever is signed in; nothing at all happens without one.
    func read(_ me: Me?) async {
        guard let model, me?.signedIn == true, let name = me?.name else { info = nil; shut = false; serverShut = false; return }
        if name != file.who { file.who = name; save(); closedHere = false; openedHere = false; spare = nil; context = nil; provedAt = .distantPast }
        let i: LockInfo
        do { i = try await model.get("lock") } catch {
            // An older server has no locks. Any other trouble leaves things as they are.
            if me?.locked == true { shut = true; serverShut = true }
            else if error.localizedDescription.contains("404") { info = nil; shut = false; serverShut = false }
            return
        }
        info = i
        guard i.on else { shut = false; closedHere = false; serverShut = false; tellLater = false; if file.people[name] != nil { file.people[name] = nil; save() }; return }
        var k = file.people[name] ?? Kept()
        k.kind = i.kind ?? "pin"
        k.when = i.when ?? k.when
        if k.set != i.set { k.set = i.set ?? 0; k.salt = nil; k.hash = nil } // it was changed: the old one is no use here
        if let id = k.keyID, !(i.keys ?? []).contains(where: { $0.id == id }) { k.key = nil; k.keyID = nil }
        kept = k
        if i.proved == true, provedAt == .distantPast { provedAt = .now }
        if i.locked != true { serverShut = false; if !closedHere { open(proved: false) }; return }
        serverShut = true; closedHere = false
        if openedHere, await again(spare: spare) { return }
        shut = true
    }
    /// The server is back after an unlock without it: give it the same.
    private func again(spare: String?) async -> Bool {
        if let s = spare { return (try? await unlock(s)) != nil }
        if let c = context { return (try? await signIn(with: c)) != nil }
        return false
    }
    /// A film from this device is playing after an unlock without the server: leave it alone.
    var keepOffline: Bool { openedHere && Date.now.timeIntervalSince(lastWatched) < 30 }

    // ---- opening ----

    private func open(proved: Bool) {
        shut = false; closedHere = false; lastUse = .now
        if proved { provedAt = .now }
        kept?.shut = false; kept?.seen = .now
    }
    private struct Secret: Encodable { var secret: String }
    /// With the PIN or password: the server's word, or this device's when the server can't be reached.
    func enter(_ s: String) async throws {
        if offline { try await enterHere(s) } else { try await unlock(s); await model?.load() }
    }
    private func unlock(_ s: String) async throws {
        guard let model else { return }
        try await model.tell("lock/unlock", Secret(secret: s))
        await keep(s)
        serverShut = false; tellLater = false; openedHere = false; spare = nil; context = nil
        open(proved: true)
    }
    private static func slow(_ s: String, _ salt: Data) async -> Data {
        await Task.detached {
            var out = Data(count: 32)
            _ = out.withUnsafeMutableBytes { o in salt.withUnsafeBytes { p in
                CCKeyDerivationPBKDF(CCPBKDFAlgorithm(kCCPBKDF2), s, s.utf8.count, p.bindMemory(to: UInt8.self).baseAddress, salt.count, CCPseudoRandomAlgorithm(kCCPRFHmacAlgSHA256), 600_000, o.bindMemory(to: UInt8.self).baseAddress, 32)
            } }
            return out
        }.value
    }
    private func keep(_ s: String) async {
        let salt = Data((0..<16).map { _ in UInt8.random(in: 0...255) }), hash = await Self.slow(s, salt)
        kept?.salt = salt; kept?.hash = hash; kept?.fails = 0; kept?.wait = .distantPast
    }
    private func enterHere(_ s: String) async throws {
        guard var k = kept, let salt = k.salt, let hash = k.hash else { throw Failure("Your \(word) hasn’t been typed on this device yet, so it can’t be checked without the server. Unlock once while connected.") }
        let left = Int(k.wait.timeIntervalSinceNow.rounded(.up))
        // A clock set far back can't make the wait longer than it ever is.
        if left > 0 && left <= 3600 { throw Failure("Too many wrong tries. Wait \(left < 90 ? "\(left) seconds" : "\((left + 59) / 60) minutes").") }
        k.fails += 1
        if k.fails >= 5 { k.wait = .now.addingTimeInterval(min(30 * pow(2, Double(min(k.fails - 5, 10))), 3600)) }
        kept = k // counted before it's looked at, so quitting doesn't undo it
        guard await Self.slow(s, salt) == hash else { throw Failure("That \(word) isn’t right.") }
        kept?.fails = 0; kept?.wait = .distantPast
        openedHere = true; spare = s
        open(proved: false)
    }

    // ---- Touch ID and Face ID ----

    static var finger: String {
        let c = LAContext()
        guard SecureEnclave.isAvailable, c.canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: nil) else { return "" }
        return c.biometryType == .faceID ? "Face ID" : "Touch ID"
    }
    /// Touch ID is set up here for this person.
    var canFinger: Bool { kept?.key != nil && !Self.finger.isEmpty }
    private struct Challenge: Decodable { var challenge: String }
    private struct NewKey: Encodable { var current, name: String; var `public`: Data }
    private struct Signed: Encodable { var id: String; var signature: Data }
    private struct Made: Decodable { var id: String }

    /// Makes a key in the Secure Enclave that only works after a finger or face it knows now, and gives the server its public half.
    func addFinger(_ current: String) async throws {
        guard let model else { return }
        guard let a = SecAccessControlCreateWithFlags(nil, kSecAttrAccessibleWhenUnlockedThisDeviceOnly, [.privateKeyUsage, .biometryCurrentSet], nil) else { throw Failure("This device can’t make a key for \(Self.finger).") }
        let k = try SecureEnclave.P256.Signing.PrivateKey(accessControl: a)
        let on = Host.current().localizedName ?? "this Mac"
        let m: Made = try await model.post("lock/key", NewKey(current: current, name: "\(Self.finger) on \(on)", public: k.publicKey.derRepresentation))
        kept?.key = k.dataRepresentation; kept?.keyID = m.id
        await keep(current)
        await read(model.me)
    }
    private func finger(_ why: String) -> LAContext { let c = LAContext(); c.localizedReason = why; c.localizedFallbackTitle = ""; return c }
    func useFinger() async throws {
        let c = finger("unlock Frontarr")
        if offline {
            guard let d = kept?.key else { throw Failure("Use your \(word).") }
            let n = Data((0..<32).map { _ in UInt8.random(in: 0...255) })
            let ok = try await Self.sign(n, d, c) { $0.isValidSignature($1, for: n) }.ok
            guard ok else { throw Failure("Use your \(word).") }
            openedHere = true; context = c
            open(proved: false)
        } else { try await signIn(with: c); await model?.load() }
    }
    private static func sign(_ n: Data, _ key: Data, _ c: LAContext, _ check: @escaping @Sendable (P256.Signing.PublicKey, P256.Signing.ECDSASignature) -> Bool = { _, _ in true }) async throws -> (der: Data, ok: Bool) {
        try await Task.detached {
            do {
                let k = try SecureEnclave.P256.Signing.PrivateKey(dataRepresentation: key, authenticationContext: c), s = try k.signature(for: n)
                return (s.derRepresentation, check(k.publicKey, s))
            } catch let e as LAError where [.userCancel, .appCancel, .systemCancel].contains(e.code) { throw CancellationError() }
            catch { throw Failure("That didn’t work. Fingers or faces on this device may have changed since it was set up: use your PIN or password, then set it up again.") }
        }.value
    }
    private func signIn(with c: LAContext) async throws {
        guard let model, let d = kept?.key, let id = kept?.keyID else { throw Failure("Use your \(word).") }
        let ch: Challenge = try await model.post("lock/challenge", [String: String]())
        try await model.tell("lock/sign", Signed(id: id, signature: try await Self.sign(Data("frontarr-unlock:\(ch.challenge)".utf8), d, c).der))
        serverShut = false; tellLater = false; openedHere = false; spare = nil; context = nil
        open(proved: true)
    }

    // ---- once more, before settings, deleting and managing libraries ----

    @ObservationIgnored private var asking: Task<Void, Error>?
    func beforeRisk() async throws { if needsProof { try await again() } }
    func again() async throws {
        if let t = asking { return try await t.value }
        let t = Task { @MainActor in
            if canFinger, (try? await signIn(with: finger("go on in Frontarr"))) != nil { return }
            var note = ""
            while true {
                guard let s = await Self.type("Is it you?", "Your \(word) is asked for before settings, deleting and managing libraries.\(note)", word) else { throw Failure("Not without your \(word).") }
                do { try await unlock(s); return } catch { note = "\n\n" + error.localizedDescription }
            }
        }
        asking = t
        defer { asking = nil }
        try await t.value
    }
    /// A plain system question, which shows on top of whatever window or sheet asked for it.
    private static func type(_ title: String, _ text: String, _ word: String) async -> String? {
        let a = NSAlert(), f = NSSecureTextField(frame: NSRect(x: 0, y: 0, width: 220, height: 24))
        a.messageText = title; a.informativeText = text
        f.placeholderString = word == "PIN" ? "PIN" : "Password"
        a.accessoryView = f
        a.addButton(withTitle: "Go On"); a.addButton(withTitle: "Cancel")
        a.window.initialFirstResponder = f
        return a.runModal() == .alertFirstButtonReturn ? f.stringValue : nil
    }

    // ---- its settings ----

    private struct New: Encodable { var kind, secret, current: String }
    private struct Current: Encodable { var current: String }
    private struct Times: Encodable { var open: Bool; var away: Int; var danger, all: Bool }
    private struct ID: Encodable { var id: String }
    func set(_ kind: String, _ secret: String, _ current: String) async throws {
        guard let model else { return }
        try await model.tell("lock/set", New(kind: kind, secret: secret, current: current))
        await read(model.me)
        await keep(secret)
        provedAt = .now
    }
    func off(_ current: String) async throws { guard let model else { return }; try await model.tell("lock/off", Current(current: current)); await read(model.me) }
    func times(_ w: LockInfo.When, all: Bool) async throws { guard let model else { return }; try await model.tell("lock/when", Times(open: w.open, away: w.away, danger: w.danger, all: all)); await read(model.me) }
    func remove(_ id: String) async throws { guard let model else { return }; try await model.tell("lock/key/remove", ID(id: id)); await read(model.me) }
}

/// Settings and the like: shown once the PIN was given a short while ago, when the lock asks for that.
struct Proved<Page: View>: View {
    @ViewBuilder var page: Page
    @State private var fine = false
    var body: some View {
        if fine || !Lock.shared.needsProof { page.onAppear { fine = true } }
        else {
            ContentUnavailableView { Label("Is it you?", systemImage: "lock") } description: { Text("Your \(Lock.shared.word) is asked for before settings and managing libraries.") } actions: { Button("Unlock") { ask() }.mainButton() }
                .task { ask() }
        }
    }
    private func ask() { Task { if (try? await Lock.shared.beforeRisk()) != nil { fine = true } } }
}

struct LockPage: View {
    @Environment(Model.self) private var model
    private let lock = Lock.shared
    @State private var secret = ""
    @State private var note = ""
    @State private var busy = false
    @FocusState private var typing: Bool
    var body: some View {
        VStack(spacing: 16) {
            Image(systemName: "lock.fill").font(.system(size: 40)).foregroundStyle(.secondary).accessibilityHidden(true)
            Text(model.person(model.me?.name ?? lock.name)).font(.largeTitle.bold())
            Text(lock.offline ? (model.keptReady ? "Frontarr is locked, and its server can’t be reached. Unlocking shows what this Mac kept." : "Frontarr is locked, and its server can’t be reached. Unlocking shows what is downloaded here.") : "Frontarr is locked.").foregroundStyle(.secondary)
            SecureField(lock.word == "PIN" ? "PIN" : "Password", text: $secret).textFieldStyle(.roundedBorder).multilineTextAlignment(.center).frame(width: 220).focused($typing).onSubmit(go)
            if !note.isEmpty { Text(note).foregroundStyle(.red).frame(maxWidth: 420) }
            HStack {
                Button("Unlock", action: go).mainButton().disabled(secret.isEmpty || busy)
                if lock.canFinger { Button("Use \(Lock.finger)", systemImage: "touchid", action: finger).disabled(busy) }
            }
            if lock.offline { Button("Try connecting") { Task { await model.load() } }.buttonStyle(.borderless) }
            else {
                Button("Forgot it?") { lock.forgetting = true }.buttonStyle(.borderless)
                if model.device.accounts.contains(where: { $0.on != true }) { Text("Or switch to").foregroundStyle(.secondary).padding(.top, 10); WhoGrid(home: false, others: true) { _ in } }
                HStack { Button("Add account") { model.adding = true }; Button("Sign out \(model.me?.name.map(model.person) ?? "")") { Task { await model.signOut() } } }.padding(.top, 10)
            }
        }
        .multilineTextAlignment(.center).padding(30).frame(maxWidth: .infinity, maxHeight: .infinity)
        .task { typing = true; if lock.canFinger { finger() } }
    }
    private func go() { guard !busy, !secret.isEmpty else { return }; run { try await lock.enter(secret) } }
    private func finger() { run { try await lock.useFinger() } }
    private func run(_ f: @escaping () async throws -> Void) {
        busy = true; note = ""
        Task { do { try await f() } catch is CancellationError {} catch { note = error.localizedDescription }; secret = ""; busy = false; typing = true }
    }
}

struct LockSettings: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(Model.self) private var model
    private let lock = Lock.shared
    private enum Doing: String, Identifiable { case set, off, finger; var id: String { rawValue } }
    @State private var doing: Doing?
    @State private var when = LockInfo.When()
    @State private var all = false
    @State private var note = ""
    private let here = "this Mac"
    var body: some View {
        let on = lock.info?.on == true, who = model.me?.name.map(model.person) ?? "you"
        VStack(alignment: .leading, spacing: 14) {
            Text("Lock").font(.title2.bold())
            if let d = doing { LockForm(what: d.rawValue) { doing = nil; note = ""; when = lock.info?.when ?? when } }
            else if !on {
                Text("Off. Turned on, Frontarr asks for a PIN\(Lock.finger.isEmpty ? " or a password" : ", a password or \(Lock.finger)") before anyone can use it as \(who), on every device.")
                Text("If you forget it, signing in to Plex again takes it off, so it’s only as safe as your Plex sign-in.").foregroundStyle(.secondary)
                HStack { Button("Turn on…") { doing = .set }.mainButton(); Button("Close") { dismiss() }.keyboardShortcut(.cancelAction) }
            } else {
                HStack { Text("On, with a \(lock.word)."); Spacer(); Button("Lock now") { dismiss(); lock.close() }; Button("Change…") { doing = .set }; Button("Turn off…") { doing = .off } }
                Divider()
                Text("When it asks on \(here)").font(.headline)
                Toggle("When Frontarr opens", isOn: $when.open)
                Picker("After being away for", selection: $when.away) { ForEach(Array(Set([0, 1, 5, 15, 30, 60, 240, when.away])).sorted(), id: \.self) { Text($0 == 0 ? "Never" : $0 == 1 ? "1 minute" : $0 < 60 ? "\($0) minutes" : $0 == 60 ? "1 hour" : "\($0 / 60) hours").tag($0) } }.fixedSize()
                Toggle("Before settings, deleting and managing libraries", isOn: $when.danger)
                Text("It always asks when someone switches to \(who), so nobody else here can.").font(.caption).foregroundStyle(.secondary)
                Toggle("Use these on all my devices", isOn: $all)
                Button("Save when it asks") { run { try await lock.times(when, all: all); note = "Saved." } }
                Divider()
                if !Lock.finger.isEmpty && !lock.canFinger { Button("Unlock with \(Lock.finger) on \(here)…") { doing = .finger } }
                ForEach(lock.info?.keys ?? []) { k in HStack { Label(k.name, systemImage: k.kind == "passkey" ? "person.badge.key" : "touchid"); Spacer(); Button("Remove") { run { try await lock.remove(k.id) } }.buttonStyle(.borderless) } }
                Text("Your \(lock.word) always works as well. Your finger and face never leave the device. Without a connection, Frontarr opens what is downloaded here after the same question.").font(.caption).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                Button("Close") { dismiss() }.keyboardShortcut(.cancelAction)
            }
            if !note.isEmpty { Text(note).foregroundStyle(note == "Saved." ? Color.secondary : .red) }
        }
        .padding(26).frame(minWidth: 380, idealWidth: 500, maxWidth: 560)
        .task { await lock.read(model.me); when = lock.info?.when ?? when }
    }
    private func run(_ f: @escaping () async throws -> Void) { note = ""; Task { do { try await f() } catch { note = error.localizedDescription } } }
}

/// Turn on or change the lock, turn it off, or set Touch ID up: each takes the PIN or password there is now.
private struct LockForm: View {
    let what: String
    let done: () -> Void
    private let lock = Lock.shared
    @State private var kind = Lock.shared.info?.kind ?? "pin"
    @State private var now = ""
    @State private var one = ""
    @State private var two = ""
    @State private var note = ""
    @State private var busy = false
    var body: some View {
        let on = lock.info?.on == true
        VStack(alignment: .leading, spacing: 10) {
            Text(what == "off" ? "Turn the lock off?" : what == "finger" ? "Set up \(Lock.finger)" : on ? "Change the lock" : "Turn the lock on").font(.headline)
            if on { SecureField("Your \(lock.word) now", text: $now) }
            if what == "set" {
                Picker("Kind", selection: $kind) { Text("PIN").tag("pin"); Text("Password").tag("password") }.pickerStyle(.segmented).labelsHidden()
                SecureField(kind == "pin" ? "New PIN" : "New password", text: $one)
                SecureField("The same again", text: $two)
                Text(kind == "pin" ? "4 digits or more. Longer is harder to guess." : "6 characters or more.").font(.caption).foregroundStyle(.secondary)
                if !on { Text("Your other devices ask for it from now on too. Frontarr apps have to be up to date for that; an older one can only sign out.").font(.caption).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true) }
            }
            if !note.isEmpty { Text(note).foregroundStyle(.red) }
            HStack { Button("Go on", action: go).mainButton().keyboardShortcut(.defaultAction).disabled(busy); Button("Back", action: done).keyboardShortcut(.cancelAction) }
        }.textFieldStyle(.roundedBorder).frame(maxWidth: 320, alignment: .leading)
    }
    private func go() {
        if what == "set" && one != two { note = "Those two aren’t the same."; return }
        busy = true; note = ""
        Task {
            do {
                switch what { case "off": try await lock.off(now); case "finger": try await lock.addFinger(now); default: try await lock.set(kind, one, now) }
                done()
            } catch { note = error.localizedDescription }
            busy = false
        }
    }
}
