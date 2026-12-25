import Foundation

// Tells the server what this device has downloaded, so the owner can see who
// has what, and deletes what the owner (or the person, from another device)
// removed. It checks when the app opens or comes back, when the connection
// comes back, every 15 minutes while it is open, and soon after any download
// starts, ends or is deleted. Offline, it simply tries later. On a Mac it
// carries on while Frontarr is hidden or has no window open, and it can open
// quietly at login (AtLogin), so removals happen there with nobody opening it.

@MainActor @Observable final class Tracked {
    static let shared = Tracked()
    /// Set when the owner has turned downloads off for this person.
    private(set) var stopped = ""
    /// Titles the owner removed from this device, to say so once on Downloads. Kept until seen.
    /// Kept for each person apart: what the owner took from one person's downloads is not told to the next.
    var removed: [String] = [] {
        didSet { if !whose.isEmpty { UserDefaults.standard.set(removed, forKey: Self.slot(whose)) } }
    }
    @ObservationIgnored private var whose = ""
    private static func slot(_ who: String) -> String { "ownerRemoved:" + downloadsTag(who) }
    /// Whose downloads show now (Downloads.person). A note from before notes had a person goes, once, with the downloads from then.
    func person(_ who: String) {
        whose = ""
        stopped = ""
        guard !who.isEmpty else { removed = []; return }
        let old = UserDefaults.standard.stringArray(forKey: "ownerRemoved") ?? []
        var mine = UserDefaults.standard.stringArray(forKey: Self.slot(who)) ?? []
        for t in old where !mine.contains(t) { mine.append(t) }
        whose = who
        removed = mine
        if !old.isEmpty { UserDefaults.standard.removeObject(forKey: "ownerRemoved") }
        if loop != nil { soon() }
    }

    @ObservationIgnored private var loop: Task<Void, Never>?
    @ObservationIgnored private var scheduler: NSBackgroundActivityScheduler?
    @ObservationIgnored private var soonTask: Task<Void, Never>?
    @ObservationIgnored private var checking = false

    private var device: String {
        if let id = UserDefaults.standard.string(forKey: "deviceId") { return id }
        let id = UUID().uuidString
        UserDefaults.standard.set(id, forKey: "deviceId")
        return id
    }
    private var deviceName: String {
        Host.current().localizedName ?? "Mac"
    }
    private var app: String {
        "mac"
    }

    /// Checks now and every 15 minutes while the app is open.
    func start() {
        guard loop == nil else { return }
        // macOS slows a hidden app's timers right down; this is its way to run now and then in the background.
        loop = Task { await check() }
        let s = NSBackgroundActivityScheduler(identifier: "com.drseussfreak.frontarr.checkin")
        s.repeats = true
        s.interval = 15 * 60
        s.tolerance = 5 * 60
        s.qualityOfService = .utility
        s.schedule { done in Task { @MainActor in await Tracked.shared.check(); done(.finished) } }
        scheduler = s
    }

    /// Checks in a moment, once, however many changes come together.
    func soon() {
        soonTask?.cancel()
        soonTask = Task { try? await Task.sleep(for: .seconds(2)); if !Task.isCancelled { await check() } }
    }

    private struct Item: Encodable { var key, title: String; var size: Double; var converted: Bool; var status: String; var started: Int }
    private struct Device: Encodable { var id, name, app: String }
    private struct Sync: Encodable { var device: Device; var full = true; var items: [Item] }
    private struct Answer: Decodable { var remove: [String]?; var allowed: Bool?; var message: String? }

    /// Sends the whole list; deletes what the server says to, then says so.
    func check() async {
        let dl = Downloads.shared
        // Only a known, signed-in person's own list is sent: never one person's downloads under another's sign-in.
        guard !checking, dl.settled, let model = dl.model, model.me?.signedIn == true, model.me?.locked != true else { return }
        let who = dl.person
        checking = true
        defer { checking = false }
        for _ in 0..<2 {
            let items = dl.items.values.map { d in
                Item(key: d.key, title: d.type == "episode" ? "\(d.show ?? "") · \(d.detail)" : d.title, size: d.done ? d.size : d.expect,
                     converted: d.asked == "smaller", status: d.failed ? "failed" : d.done ? "done" : "downloading", started: Int(d.added.timeIntervalSince1970))
            }
            guard let a: Answer = try? await model.post("offline/sync", Sync(device: Device(id: device, name: deviceName, app: app), items: items)) else { return }
            guard dl.settled, dl.person == who else { return } // someone else signed in while the server was asked
            stopped = a.allowed == false ? (a.message ?? "Downloads are turned off for you.") : ""
            let gone = (a.remove ?? []).filter { dl.has($0) }
            if gone.isEmpty { return }
            for t in gone.compactMap({ dl.items[$0]?.title }) where !removed.contains(t) { removed.append(t) } // once each
            for k in gone { dl.delete(k, quiet: true) }
            // and round again, to say they're gone
        }
    }
}
