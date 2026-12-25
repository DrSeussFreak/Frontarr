import AVKit
import SwiftUI

// The fuller player: subtitles drawn here, so they can be styled and shifted;
// pictures while looking for a moment; lyrics, Instant Mix and even loudness.

struct StreamText: Codable, Hashable { var id: Int; var codec: String? }
struct Loudness: Codable, Hashable { var gain, albumGain: Double? }
private struct Words: Decodable { var text: String; var codec: String? }
private struct Mix: Decodable { var tracks: [Card]; var sonic: Bool? }

struct Cue: Equatable { var start, end: Double; var text: String }

enum Read {
    /// 01:02:03,456 or 02:03.45 as seconds.
    static func stamp(_ s: some StringProtocol) -> Double? {
        let p = s.trimmingCharacters(in: .whitespaces).replacingOccurrences(of: ",", with: ".").split(separator: ":").map { Double($0) }
        guard (2...3).contains(p.count), !p.contains(nil) else { return nil }
        return p.reduce(0) { $0 * 60 + $1! }
    }
    private static func clean(_ s: String) -> String {
        s.replacingOccurrences(of: #"\{\\[^}]*\}"#, with: "", options: .regularExpression).replacingOccurrences(of: #"</?[a-zA-Z][^>]*>"#, with: "", options: .regularExpression)
            .replacingOccurrences(of: "\\N", with: "\n").replacingOccurrences(of: "\\n", with: "\n").replacingOccurrences(of: "\\h", with: " ").trimmingCharacters(in: .whitespacesAndNewlines)
    }
    private static func lines(_ s: String) -> [String] { s.replacingOccurrences(of: "\u{FEFF}", with: "").replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n").components(separatedBy: "\n") }

    /// An SRT, WebVTT or ASS file.
    static func subtitles(_ text: String, _ codec: String) -> [Cue] {
        var out: [Cue] = []
        let all = lines(text)
        if ["ass", "ssa"].contains(codec) {
            var cols: [String] = []
            for l in all {
                if l.hasPrefix("Format:"), l.hasSuffix("Text") { cols = l.dropFirst(7).split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) } }
                guard l.hasPrefix("Dialogue:"), let a = cols.firstIndex(of: "Start"), let b = cols.firstIndex(of: "End") else { continue }
                let f = l.dropFirst(9).split(separator: ",", maxSplits: cols.count - 1, omittingEmptySubsequences: false)
                guard f.count == cols.count, let s = stamp(f[a]), let e = stamp(f[b]) else { continue }
                let w = clean(String(f[cols.count - 1])); if !w.isEmpty { out.append(Cue(start: s, end: e, text: w)) }
            }
        } else {
            for block in all.split(whereSeparator: { $0.isEmpty }) {
                guard let i = block.firstIndex(where: { $0.contains("-->") }) else { continue }
                let t = block[i].components(separatedBy: "-->")
                guard let s = stamp(t[0]), let e = stamp(t[1].trimmingCharacters(in: .whitespaces).split(separator: " ").first ?? "") else { continue }
                let w = clean(block[(i + 1)...].joined(separator: "\n")); if !w.isEmpty { out.append(Cue(start: s, end: e, text: w)) }
            }
        }
        return out.sorted { $0.start < $1.start }
    }
    /// LRC lyrics as (seconds, words); plain words come back with -1.
    static func lyrics(_ text: String) -> [(at: Double, words: String)] {
        var out: [(at: Double, words: String)] = []
        for l in lines(text) {
            var rest = l[...], at: [Double] = []
            while let m = rest.prefixMatch(of: #/\s*\[(\d+):(\d+(?:[.:]\d+)?)\]/#) { at.append(Double(m.1)! * 60 + (Double(m.2.replacingOccurrences(of: ":", with: ".")) ?? 0)); rest = rest[m.range.upperBound...] }
            if !at.isEmpty { at.forEach { out.append(($0, rest.trimmingCharacters(in: .whitespaces))) } }
            else if l.wholeMatch(of: #/\s*\[[a-zA-Z]+:.*\]\s*/#) == nil { out.append((-1, l.trimmingCharacters(in: .whitespaces))) }
        }
        return out.contains { $0.at >= 0 } ? out.filter { $0.at >= 0 }.sorted { $0.at < $1.at } : out
    }
    /// How far to turn a song down so every song sounds as loud as the next. Never up.
    static func evenVolume(_ l: Loudness?, _ mode: String) -> Float {
        guard let l, mode == "track" || mode == "album" else { return 1 }
        let album = l.albumGain ?? 0, db = mode == "album" && album != 0 ? album : l.gain ?? 0
        return db == 0 ? 1 : Float(min(1, max(0.05, pow(10, db / 20))))
    }
}

/// The film's subtitles, when they come as their own file of words.
@MainActor @Observable final class Subtitles {
    var showing = ""
    var delay = 0.0
    private(set) var on = false
    @ObservationIgnored private var cues: [Cue] = []
    @ObservationIgnored private var asked = 0
    func clear() { asked += 1; cues = []; showing = ""; on = false }
    func load(_ model: Model, key: String, _ t: StreamText) {
        clear(); on = true
        let mine = asked
        Task { await model.attempt {
            let w: Words = try await model.get("text/\(key)/\(t.id)")
            if mine == self.asked { self.cues = Read.subtitles(w.text, w.codec ?? "") }
        } }
    }
    func tick(_ now: Double) {
        guard on else { return }
        let t = now - delay, s = cues.filter { t >= $0.start && t < $0.end }.map(\.text).joined(separator: "\n")
        if s != showing { showing = s }
    }
}

extension Model {
    func subStyle(_ k: String, _ d: String) -> String { if case .object(let o)? = prefs["subs"], let t = o[k]?.text, !t.isEmpty { t } else { d } }
    func keepSubStyle(_ k: String, _ v: String) {
        var o: [String: JSON] = [:]
        if case .object(let was)? = prefs["subs"] { o = was }
        o[k] = .string(v); keep("subs", .object(o))
    }
    func instantMix(_ key: String) {
        Task { await attempt {
            let m: Mix = try await self.get("mix/" + key)
            self.sound.play(m.tracks)
            self.notice = m.sonic == true ? "Instant Mix: \(m.tracks.count) songs that sound alike." : "Instant Mix: \(m.tracks.count) songs, this artist and others at random. Plex hasn’t analysed how this music sounds."
        } }
    }
}

/// Lies over the picture inside the system player, so it is there in full screen too.
struct SubtitleLayer: View {
    let model: Model
    let subs: Subtitles
    var body: some View {
        GeometryReader { g in
            let back = model.subStyle("back", "shadow"), place = model.subStyle("place", "bottom")
            let size = min(64, max(15, g.size.height * 0.05)) * (Double(model.subStyle("size", "1")) ?? 1)
            Text(subs.showing).font(.system(size: size, weight: .semibold)).multilineTextAlignment(.center)
                .foregroundStyle(Color(hex: UInt(model.subStyle("colour", "#ffffff").dropFirst(), radix: 16) ?? 0xffffff))
                .shadow(color: back == "box" || back == "solid" ? .clear : .black, radius: back == "outline" ? 1 : 3)
                .shadow(color: back == "outline" ? .black : .clear, radius: 1).shadow(color: back == "outline" ? .black : .clear, radius: 1)
                .padding(.horizontal, 10).padding(.vertical, 4)
                .background(back == "solid" ? .black : back == "box" ? .black.opacity(0.65) : .clear, in: .rect(cornerRadius: 6))
                .opacity(subs.showing.isEmpty ? 0 : 1)
                .padding(.horizontal, g.size.width * 0.06).padding(.top, g.size.height * 0.06).padding(.bottom, g.size.height * (place == "low" ? 0.22 : 0.1))
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: place == "top" ? .top : .bottom)
        }.allowsHitTesting(false)
    }
}

struct SubtitleOptions: View {
    @Environment(Model.self) private var model
    @Bindable var subs: Subtitles
    let burnt: Bool
    private func pick(_ name: String, _ k: String, _ d: String, _ l: [(String, String)]) -> some View {
        Picker(name, selection: Binding(get: { model.subStyle(k, d) }, set: { model.keepSubStyle(k, $0) })) { ForEach(l, id: \.0) { Text($0.1).tag($0.0) } }
    }
    var body: some View {
        Form {
            if !subs.on { Text(burnt ? "Plex draws these subtitles into the picture, because they are pictures or are kept inside the film’s file. The choices below are for subtitles that come as their own text file." : "No subtitles are on.").foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true) }
            pick("Size", "size", "1", [("0.75", "Small"), ("1", "Medium"), ("1.3", "Large"), ("1.7", "Very large")])
            pick("Colour", "colour", "#ffffff", [("#ffffff", "White"), ("#ffe14d", "Yellow"), ("#7dffb0", "Green"), ("#8fd3ff", "Blue"), ("#d0d0d0", "Grey")])
            pick("Behind the words", "back", "shadow", [("shadow", "Shadow only"), ("outline", "Outline"), ("box", "Dark box"), ("solid", "Black box")])
            pick("Place", "place", "bottom", [("bottom", "Bottom"), ("low", "A little higher"), ("top", "Top")])
            Stepper(value: $subs.delay, in: -10...10, step: 0.25) { Text(subs.delay == 0 ? "Subtitles on time" : "Subtitles \(abs(subs.delay).formatted()) s \(subs.delay > 0 ? "later" : "earlier")") }
            if subs.delay != 0 { Button("Back on time") { subs.delay = 0 } }
        }.padding(18).frame(width: 340)
    }
}

/// Look for a moment by its picture, then go there.
struct FindMoment: View {
    let v: VideoPlayerModel
    let previews: String
    @State private var at = 0.0
    @State private var picture: NSImage?
    var body: some View {
        VStack(spacing: 10) {
            ZStack { Color.black; if let picture { Image(nsImage: picture).resizable().scaledToFit() } }.frame(width: 320, height: 180).clipShape(.rect(cornerRadius: 8)).accessibilityHidden(true)
            Text(clock(at)).monospacedDigit()
            Slider(value: $at, in: 0...max(1, v.total)) { Text("Moment") }.labelsHidden()
            Button("Go here") { v.go(to: at) }.mainButton()
        }.padding(16).frame(width: 352).onAppear { at = v.now }
            .task(id: Int(at / 2)) {
                try? await Task.sleep(for: .milliseconds(60))
                guard !Task.isCancelled, let u = v.model.url(previews + String(Int(at / 2) * 2000)) else { return }
                var r = URLRequest(url: u)
                HTTPCookie.requestHeaderFields(with: v.model.cookies).forEach { r.setValue($1, forHTTPHeaderField: $0) }
                if let (d, _) = try? await URLSession.shared.data(for: r), !Task.isCancelled, let i = NSImage(data: d) { picture = i }
            }
    }
}

struct MusicOptions: View {
    @Environment(Model.self) private var model
    @Binding var lyrics: Bool
    private func pick(_ name: String, _ k: String, _ d: String, _ l: [(String, String)], then: @escaping () -> Void = {}) -> some View {
        Picker(name, selection: Binding(get: { model.prefs[k]?.text ?? d }, set: { model.keep(k, .string($0)); then() })) { ForEach(l, id: \.0) { Text($0.1).tag($0.0) } }.fixedSize()
    }
    var body: some View {
        HStack {
            Toggle("Lyrics", isOn: $lyrics).toggleStyle(.button)
            Button("Instant Mix") { if model.sound.queue.indices.contains(model.sound.index) { model.instantMix(model.sound.queue[model.sound.index].key) } }
        }
        HStack {
            pick("Quality", "musicQuality", "", [("", "Original"), ("320", "320 kbps"), ("192", "192 kbps"), ("128", "128 kbps"), ("96", "96 kbps")]) { model.sound.reload() }
            pick("Loudness", "evenMusic", "off", [("off", "As recorded"), ("track", "Even, by song"), ("album", "Even, by album")]) { model.sound.level() }
        }
    }
}

struct LyricsView: View {
    @Environment(Model.self) private var model
    let key: String
    let lyrics: StreamText?
    @State private var lines: [(at: Double, words: String)] = []
    @State private var note = "Getting the lyrics…"
    var body: some View {
        let on = lines.lastIndex { $0.at >= 0 && $0.at <= model.sound.time + 0.3 }
        VStack(alignment: .leading, spacing: 6) {
            if !note.isEmpty { Text(note).foregroundStyle(.secondary) }
            ForEach(lines.indices, id: \.self) { i in
                let l = lines[i], words = Text(l.words.isEmpty ? "♪" : l.words).fontWeight(i == on ? .bold : .regular).foregroundStyle(i == on || l.at < 0 ? .primary : .secondary)
                if l.at >= 0 { Button { model.sound.seek(l.at) } label: { words.frame(maxWidth: .infinity, alignment: .leading).contentShape(.rect) }.buttonStyle(.plain) } else { words }
            }
        }
        .task(id: key) {
            lines = []
            guard let lyrics else { note = "Plex has no lyrics for this song. Plex finds lyrics with a Plex Pass, or reads a .lrc or .txt file kept next to the song."; return }
            note = "Getting the lyrics…"
            do {
                let w: Words = try await model.get("text/\(key)/\(lyrics.id)")
                lines = Read.lyrics(w.text)
                note = lines.isEmpty ? "The lyrics file is empty." : lines[0].at < 0 ? "These lyrics have no timing, so they don’t follow the song." : ""
            } catch { if !Task.isCancelled { note = error.localizedDescription } }
        }
    }
}
