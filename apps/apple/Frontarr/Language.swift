import SwiftUI

/// The language of Frontarr's own words. The screens are written in English;
/// SwiftUI looks each sentence up in the dictionary for the language in use
/// (made from web/lang when the app is built, see apps/mac/lang.py). Names of
/// films and shows are never changed. "auto" follows the Mac.
struct LanguagePicker: View {
    @AppStorage("lang") private var lang = "auto"
    @State private var changed = false
    var body: some View {
        Picker("Language", selection: Binding(get: { lang }, set: { v in
            lang = v
            // The system reads this when the app opens.
            if v == "auto" { UserDefaults.standard.removeObject(forKey: "AppleLanguages") } else { UserDefaults.standard.set([v], forKey: "AppleLanguages") }
            changed = true
        })) {
            Text("Same as this Mac").tag("auto")
            Text(verbatim: "English").tag("en")
            Text(verbatim: "Español").tag("es")
        }
        if changed { Text("Close Frontarr and open it again to see the change.").foregroundStyle(.secondary) }
    }
}
