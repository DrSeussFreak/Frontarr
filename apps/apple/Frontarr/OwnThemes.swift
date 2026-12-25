import SwiftUI

/// Themes somebody made. They're kept with the settings ("themes"), as the web
/// page writes them, so what this app doesn't use (CSS, corners) stays as it is.
enum OwnThemes {
    static var deviceIsLight: Bool { UserDefaults.standard.string(forKey: "AppleInterfaceStyle") != "Dark" }
    static func design(_ f: String?) -> Font.Design? { switch f { case "rounded": .rounded; case "serif": .serif; case "mono": .monospaced; default: nil } }
    static let colors = [("bg", "Background"), ("side", "Sidebar"), ("panel", "Cards"), ("text", "Text"), ("dim", "Dim text"), ("button", "Buttons (web)"), ("accent", "Highlight"), ("line", "Borders")]
    static let fonts = [("", "The usual"), ("rounded", "Rounded"), ("serif", "Serif"), ("mono", "Fixed width")]

    static func light(_ c: UInt) -> Double {
        func f(_ n: UInt) -> Double { let x = Double(n & 255) / 255; return x <= 0.03928 ? x / 12.92 : pow((x + 0.055) / 1.055, 2.4) }
        return 0.2126 * f(c >> 16) + 0.7152 * f(c >> 8) + 0.0722 * f(c)
    }
    static func contrast(_ a: UInt, _ b: UInt) -> Double { let x = light(a), y = light(b); return (max(x, y) + 0.05) / (min(x, y) + 0.05) }
    static func hex(_ v: JSON?) -> UInt? { guard let s = v?.text, s.count == 7, s.hasPrefix("#") else { return nil }; return UInt(s.dropFirst(), radix: 16) }
    static func text(_ v: UInt) -> JSON { .string(String(format: "#%06x", v)) }
    /// What is hard to read, in words.
    static func problems(_ t: JSON) -> [String] {
        let names = Dictionary(uniqueKeysWithValues: colors)
        return [("text", 4.5, ["bg", "panel", "side"]), ("dim", 3, ["bg", "panel", "side"]), ("accent", 3, ["bg", "panel"])].compactMap { k, least, on in
            guard let c = hex(t[k]) else { return nil }
            let bad = on.filter { o in hex(t[o]).map { contrast(c, $0) < least } ?? false }.map { (names[$0] ?? $0).lowercased() }
            return bad.isEmpty ? nil : "\(names[k] ?? k) is hard to read on \(bad.formatted(.list(type: .and)))."
        }
    }
}

extension Model {
    var ownRaw: [JSON] { if case .array(let l)? = prefs["themes"] { l } else { [] } }
    var ownThemes: [Theme] { ownRaw.compactMap { $0.read(Theme.self) }.filter { $0.id.hasPrefix("own-") } }
    func find(_ id: String?) -> Theme? { guard let id else { return nil }; return id.hasPrefix("own-") ? ownThemes.first { $0.id == id } : themes.first { $0.id == id } }
    var follows: Bool { prefs["followDevice"]?.flag == true }
    /// With "Follow this Mac", the light theme takes over while the Mac is light.
    var usingLight: Bool { follows && deviceLight }
    func use(_ t: Theme) {
        if usingLight { keep("themeLight", .string(t.id)) } else { keep("theme", .string(t.id)); keep("accent", .string("")) }
    }
}

/// Under the theme list: change or make an own theme, and follow this Mac.
struct OwnThemeRows: View {
    @Environment(Model.self) private var model
    @State private var editing: Editing?
    struct Editing: Identifiable { let id: String; var theme: JSON; let fresh: Bool }
    var body: some View {
        let now = model.theme, mine = model.ownRaw.first { $0["id"]?.text == now.id }
        HStack {
            if let mine { Button("Change “\(now.name)”…") { editing = .init(id: now.id, theme: mine, fresh: false) } }
            Button("Make my own from “\(now.name)”…") {
                var t = mine ?? JSON.of(now)
                let id = "own-" + UUID().uuidString.lowercased().filter { $0 != "-" }.prefix(12)
                t["id"] = .string(id)
                t["name"] = .string(String((now.name + (mine == nil ? ", my way" : " copy")).prefix(40)))
                if mine == nil { t["accent"] = OwnThemes.text(OwnThemes.hex(model.prefs["accent"]) ?? now.accent.value) }
                if OwnThemes.hex(t["side"]) == nil { t["side"] = OwnThemes.text(now.panel.value) }
                if OwnThemes.hex(t["button"]) == nil { t["button"] = OwnThemes.text(now.panel.value) }
                editing = .init(id: id, theme: t, fresh: true)
            }.disabled(model.ownRaw.count >= 30)
        }
        .sheet(item: $editing, onDismiss: { model.draft = nil }) { OwnThemeEditor(theme: $0.theme, fresh: $0.fresh) }
        Toggle("Follow this Mac’s light or dark", isOn: Binding(get: { model.follows }, set: { model.keep("followDevice", .bool($0)) }))
        if model.follows {
            Picker("While it’s light", selection: Binding(get: { (model.find(model.prefs["themeLight"]?.text) ?? model.find("paper") ?? Model.plum).id }, set: { model.keep("themeLight", .string($0)) })) {
                ForEach((model.ownThemes + model.themes).filter { $0.group == "Light" }) { Text($0.name).tag($0.id) }
            }
        }
    }
}

/// Every colour of one theme. The app behind it changes at once.
struct OwnThemeEditor: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    @State var theme: JSON
    let fresh: Bool
    @State private var deleting = false
    private func color(_ k: String) -> Binding<Color> {
        Binding(get: { Color(hex: OwnThemes.hex(theme[k]) ?? 0) }, set: { c in
            guard let s = NSColor(c).usingColorSpace(.sRGB) else { return }
            let part = { (v: CGFloat) in UInt((min(max(v, 0), 1) * 255).rounded()) }
            theme[k] = OwnThemes.text(part(s.redComponent) << 16 | part(s.greenComponent) << 8 | part(s.blueComponent))
            theme["group"] = .string(OwnThemes.light(OwnThemes.hex(theme["bg"]) ?? 0) > 0.18 ? "Light" : "Dark")
            show()
        })
    }
    private func show() { model.draft = theme.read(Model.Theme.self) }
    var body: some View {
        let bad = OwnThemes.problems(theme)
        VStack(spacing: 0) {
        Form {
            TextField("Name", text: Binding(get: { theme["name"]?.text ?? "" }, set: { theme["name"] = .string(String($0.prefix(40))) }))
            Section("Colours") { ForEach(OwnThemes.colors, id: \.0) { k, label in ColorPicker(label, selection: color(k), supportsOpacity: false) } }
            Section {
                Picker("Letters", selection: Binding(get: { theme["font"]?.text ?? "" }, set: { theme["font"] = $0.isEmpty ? nil : .string($0); show() })) { ForEach(OwnThemes.fonts, id: \.0) { Text($0.1).tag($0.0) } }
            } footer: { Text("Corners, space between posters and CSS are changed on the web page, under Customize.").font(.caption).foregroundStyle(.secondary) }
            ForEach(bad, id: \.self) { Label($0, systemImage: "exclamationmark.triangle").foregroundStyle(.orange) }
        }
        .formStyle(.grouped)
            HStack { // below the form, not over it: there, assistive tools hit the form instead
                if !fresh { Button("Delete…", role: .destructive) { deleting = true } }
                Spacer()
                Button("Cancel", role: .cancel) { dismiss() }.keyboardShortcut(.cancelAction)
                Button("Save") { save() }.keyboardShortcut(.defaultAction).disabled((theme["name"]?.text ?? "").trimmingCharacters(in: .whitespaces).isEmpty)
            }.padding()
        }
        .frame(width: 420, height: 640).onAppear(perform: show)
        .confirmationDialog("Delete “\(theme["name"]?.text ?? "")”?", isPresented: $deleting) { Button("Delete", role: .destructive) { remove() } }
    }
    private func save() {
        var l = model.ownRaw
        if let i = l.firstIndex(where: { $0["id"] == theme["id"] }) { l[i] = theme } else { l.append(theme) }
        model.keep("themes", .array(l))
        if let t = theme.read(Model.Theme.self), !model.usingLight || t.group == "Light" { model.use(t) }
        dismiss()
    }
    private func remove() {
        let id = theme["id"]
        model.keep("themes", .array(model.ownRaw.filter { $0["id"] != id }))
        if model.prefs["theme"] == id { model.keep("theme", .string("plum")) }
        if model.prefs["themeLight"] == id { model.keep("themeLight", nil) }
        dismiss()
    }
}
