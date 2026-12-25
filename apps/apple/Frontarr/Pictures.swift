import SwiftUI
import ImageIO
import CryptoKit

/// Pictures that stay: kept in memory (ready to draw) and on this Mac's disk,
/// so a poster seen once shows at once, also after a restart and without a
/// connection. They're kept by server and picture path, not by address, so
/// moving between home and away loads nothing again. A few load at a time,
/// and one scrolled past before its turn isn't loaded at all.
@MainActor final class Pictures {
    static let shared = Pictures()
    static let limitKey = "pictureLimitGB"
    private let memory = NSCache<NSString, NSImage>()
    private let session: URLSession
    private var running = 0
    private var saved = 0
    let dir: URL

    init() {
        memory.countLimit = 1500
        memory.totalCostLimit = 400 << 20
        let c = URLSessionConfiguration.default
        c.urlCache = nil // kept here instead, by path
        session = URLSession(configuration: c)
        dir = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask)[0].appending(path: "Frontarr/Pictures", directoryHint: .isDirectory)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
    }

    /// How much this Mac keeps, in GB (Settings, 1 GB to start).
    static var limitGB: Double {
        get { let v = UserDefaults.standard.double(forKey: limitKey); return v > 0 ? v : 1 }
        set { UserDefaults.standard.set(newValue, forKey: limitKey) }
    }

    func key(server: String, kind: String, path: String) -> String { server + "|" + kind + "|" + path }
    func ready(_ key: String) -> NSImage? { memory.object(forKey: key as NSString) }

    private func file(_ key: String) -> URL {
        let h = SHA256.hash(data: Data(key.utf8)).map { String(format: "%02x", $0) }.joined()
        return dir.appending(path: String(h.prefix(2))).appending(path: h)
    }

    func load(_ url: URL, key: String, pixels: CGFloat) async -> NSImage? {
        if let i = ready(key) { return i }
        let f = file(key)
        // From disk first, off the main thread.
        if let i = await Task.detached(priority: .userInitiated, operation: { () -> NSImage? in
            guard let d = try? Data(contentsOf: f) else { return nil }
            try? FileManager.default.setAttributes([.modificationDate: Date.now], ofItemAtPath: f.path) // oldest out first
            return Pictures.decode(d, pixels)
        }).value {
            keep(i, key, cost: cost(i))
            return i
        }
        // Then from the server: four at a time, so a fast scroll doesn't
        // flood the proxy; one scrolled past gives up its turn.
        while running >= 4 {
            try? await Task.sleep(for: .milliseconds(40))
            if Task.isCancelled { return nil }
        }
        if let i = ready(key) { return i }
        running += 1
        defer { running -= 1 }
        // A quick first try, then longer ones while the poster is still on
        // screen: the proxy sometimes drops a request (HTTP 522), and a
        // poster mustn't stay blank because of it.
        let waits: [Double] = [2, 5, 15, 30, 60]
        for attempt in 0... {
            if Task.isCancelled { return nil }
            var r = URLRequest(url: url)
            r.timeoutInterval = attempt == 0 ? 6 : 15
            if let (data, resp) = try? await session.data(for: r), (resp as? HTTPURLResponse)?.statusCode == 200, !data.isEmpty,
               let i = await Task.detached(operation: { Pictures.decode(data, pixels) }).value {
                keep(i, key, cost: cost(i))
                Task.detached(priority: .utility) {
                    try? FileManager.default.createDirectory(at: f.deletingLastPathComponent(), withIntermediateDirectories: true)
                    try? data.write(to: f, options: .atomic)
                }
                saved += 1
                if saved % 100 == 1 { trim() }
                return i
            }
            // Give the place up while waiting, so others can load.
            running -= 1
            try? await Task.sleep(for: .seconds(waits[min(attempt, waits.count - 1)]))
            while running >= 4 && !Task.isCancelled { try? await Task.sleep(for: .milliseconds(40)) }
            running += 1
        }
        return nil
    }

    private func cost(_ i: NSImage) -> Int { Int(i.size.width * i.size.height * 4) }
    private func keep(_ i: NSImage, _ key: String, cost: Int) { memory.setObject(i, forKey: key as NSString, cost: cost) }

    /// Shrunk to the size it's drawn at, so memory holds many.
    nonisolated static func decode(_ data: Data, _ pixels: CGFloat) -> NSImage? {
        guard let src = CGImageSourceCreateWithData(data as CFData, nil) else { return nil }
        let opts: [CFString: Any] = [kCGImageSourceCreateThumbnailFromImageAlways: true, kCGImageSourceCreateThumbnailWithTransform: true,
                                     kCGImageSourceShouldCacheImmediately: true, kCGImageSourceThumbnailMaxPixelSize: max(pixels, 64)]
        guard let cg = CGImageSourceCreateThumbnailAtIndex(src, 0, opts as CFDictionary) else { return nil }
        return NSImage(cgImage: cg, size: NSSize(width: cg.width, height: cg.height))
    }

    /// Takes the oldest off the disk once it holds more than the limit.
    func trim() {
        let dir = dir, limit = Int64(Self.limitGB * 1_000_000_000)
        Task.detached(priority: .background) {
            let keys: [URLResourceKey] = [.fileSizeKey, .contentModificationDateKey, .isRegularFileKey]
            guard let e = FileManager.default.enumerator(at: dir, includingPropertiesForKeys: keys) else { return }
            var files: [(URL, Int64, Date)] = []
            var total: Int64 = 0
            while let u = e.nextObject() as? URL {
                guard let v = try? u.resourceValues(forKeys: Set(keys)), v.isRegularFile == true else { continue }
                let s = Int64(v.fileSize ?? 0)
                total += s
                files.append((u, s, v.contentModificationDate ?? .distantPast))
            }
            guard total > limit else { return }
            for (u, s, _) in files.sorted(by: { $0.2 < $1.2 }) {
                try? FileManager.default.removeItem(at: u)
                total -= s
                if total <= limit * 9 / 10 { break }
            }
        }
    }

    func clear() {
        memory.removeAllObjects()
        try? FileManager.default.removeItem(at: dir)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
    }

    nonisolated func used() -> Int64 {
        let keys: [URLResourceKey] = [.fileSizeKey]
        var total: Int64 = 0
        if let e = FileManager.default.enumerator(at: dir, includingPropertiesForKeys: keys) {
            while let u = e.nextObject() as? URL { total += Int64((try? u.resourceValues(forKeys: Set(keys)).fileSize) ?? 0) }
        }
        return total
    }
}

/// A picture from Frontarr, drawn from what this Mac keeps when it can.
struct KeptImage<Placeholder: View>: View {
    @Environment(Model.self) private var model
    let path: String?
    var kind = "poster"
    var fit = false
    /// Longest side to keep it at, in pixels.
    var pixels: CGFloat = 700
    @ViewBuilder var placeholder: () -> Placeholder
    @State private var image: NSImage?

    private var key: String { Pictures.shared.key(server: model.me?.server ?? "", kind: kind, path: path ?? "") }
    var body: some View {
        let k = key
        Group {
            // The old picture stays until the new one is ready: no flicker.
            if let i = Pictures.shared.ready(k) ?? image {
                Image(nsImage: i).resizable().aspectRatio(contentMode: fit ? .fit : .fill)
            } else {
                placeholder()
            }
        }
        .task(id: k) {
            guard let path, !path.isEmpty, let url = model.image(path, kind) else { image = nil; return }
            if let i = await Pictures.shared.load(url, key: k, pixels: pixels) { image = i }
        }
    }
}

/// Settings: how much room pictures take on this Mac, and Clear.
struct PictureSettings: View {
    @State private var limit = Pictures.limitGB
    @State private var used: Int64?
    var body: some View {
        Section {
            Picker("Keep pictures up to", selection: $limit) {
                ForEach([0.25, 0.5, 1, 2, 5], id: \.self) { Text($0 < 1 ? "\(Int($0 * 1000)) MB" : "\(Int($0)) GB").tag($0) }
            }.onChange(of: limit) { Pictures.limitGB = limit; Pictures.shared.trim() }
            LabeledContent("Kept now", value: used.map { ByteCountFormatter.string(fromByteCount: $0, countStyle: .file) } ?? "…")
            Button("Clear") { Pictures.shared.clear(); used = 0 }
        } header: { Text("Pictures") } footer: { Text("Posters seen once show at once, also after a restart and offline. The oldest go first when the room is full.") }
            .task { let p = Pictures.shared; used = await Task.detached { p.used() }.value }
    }
}
