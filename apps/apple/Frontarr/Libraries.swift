import SwiftUI

/// Plex's libraries as a whole, for the owner: look for new files in all of
/// them, add one, and open each one's own settings.
struct LibrariesView: View {
    @Environment(Model.self) private var model
    struct Lib: Codable, Identifiable, Hashable { var id, title, type, kind: String; var folders: [String]; var busy: Bool; var doing: String; var progress: Int }
    static let kinds = [("movie", "Films"), ("show", "TV"), ("artist", "Music"), ("photo", "Photos"), ("video", "Other videos")]
    @State private var libs: [Lib]?
    @State private var problem = ""
    @State private var said = ""
    @State private var choosing = false
    @State private var adding = false
    @State private var managing: Lib?
    var body: some View {
        Form {
            if !problem.isEmpty { Text(problem).foregroundStyle(.red) }
            Section {
                HStack {
                    Button("Scan all libraries") { scanAll() }.mainButton()
                    Button("Choose libraries…") { choosing = true }
                    Button("Add a library…") { adding = true }
                }
                if !said.isEmpty { Text(said).foregroundStyle(.secondary) }
            }
            if let libs {
                Section("Libraries") {
                    ForEach(libs) { l in
                        HStack(alignment: .firstTextBaseline, spacing: 12) {
                            Text(L(Dictionary(uniqueKeysWithValues: Self.kinds)[l.kind] ?? l.kind)).font(.caption).foregroundStyle(.secondary).frame(width: 90, alignment: .leading)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(l.title).fontWeight(.semibold)
                                if l.busy { Text((l.doing.isEmpty ? "Working…" : l.doing) + (l.progress > 0 ? " \(l.progress)%" : "")).font(.caption).foregroundStyle(.secondary) }
                                Text(l.folders.isEmpty ? L("No folders") : l.folders.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary).textSelection(.enabled)
                            }
                            Spacer()
                            Button("Manage") { managing = l }.accessibilityLabel("Manage \(l.title)")
                        }
                    }
                }
            } else if problem.isEmpty { ProgressView() }
        }
        .formStyle(.grouped)
        .navigationTitle("Libraries")
        .task(id: model.changes) { while !Task.isCancelled { await load(); try? await Task.sleep(for: .seconds(libs?.contains(where: \.busy) == true ? 3 : 20)) } }
        .sheet(isPresented: $choosing) { RefreshLibraries().padding(20).frame(minWidth: 420) }
        .sheet(isPresented: $adding, onDismiss: { Task { await load() } }) { AddLibrary() }
        .sheet(item: $managing, onDismiss: { Task { await load(); await model.load() } }) { l in ManageLibrary(library: Library(id: l.id, kind: l.kind, title: l.title, type: l.type)) }
    }
    private func load() async {
        do { libs = try await model.get("libraries"); problem = "" }
        catch is CancellationError {} catch { if !Task.isCancelled { problem = error.localizedDescription } }
    }
    private func scanAll() {
        Task { if await model.attempt({ try await model.tell("libraries/scan", [String: String]()) }) { said = L("Plex is looking for new files in every library. New titles show up here when it’s done."); await load() } }
    }
}

/// A library's folders: one line each, the way the computer running Plex sees them.
struct FolderList: View {
    @Binding var folders: [String]
    @State private var browsing = false
    var body: some View {
        ForEach(folders.indices, id: \.self) { i in
            HStack {
                TextField("Folder", text: Binding(get: { i < folders.count ? folders[i] : "" }, set: { if i < folders.count { folders[i] = $0 } }), prompt: Text("/data/movies")).autocorrectionDisabled().accessibilityLabel("Folder \(i + 1)")
                Button("Remove") { folders.remove(at: i); if folders.isEmpty { folders = [""] } }.accessibilityLabel("Remove folder \(i + 1)")
            }
        }
        HStack { Button("Browse Plex’s folders…") { browsing = true }; Button("Add a folder") { folders.append("") } }
            .sheet(isPresented: $browsing) { FolderBrowser { p in if let i = folders.firstIndex(where: { $0.trimmingCharacters(in: .whitespaces).isEmpty }) { folders[i] = p } else { folders.append(p) } } }
        Text("Choose each folder from Plex, or type it the way the computer running Plex sees it, like /data/movies, or D:\\Movies on Windows.").font(.caption).foregroundStyle(.secondary)
    }
    static func clean(_ l: [String]) -> [String] { l.map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty } }
}

/// Walks the folders the computer running Plex can see and hands back the one chosen. It only reads.
struct FolderBrowser: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    let use: (String) -> Void
    struct Page: Codable { struct Folder: Codable, Hashable { var path, title: String }; var path, up: String; var folders: [Folder] }
    @State private var page: Page?
    @State private var problem = ""
    @State private var asked = 0
    var body: some View {
        Sheet(title: "Plex’s folders", close: "Cancel") {
            VStack(alignment: .leading, spacing: 10) {
                Text(page.map { $0.path.isEmpty ? L("Drives and starting places") : $0.path } ?? L("Asking Plex…")).font(.headline).textSelection(.enabled)
                HStack {
                    Button("Up one folder") { go(page?.up ?? "") }.disabled(page?.path.isEmpty != false)
                    Button("Use this folder") { if let p = page?.path { use(p); dismiss() } }.mainButton().disabled(page?.path.isEmpty != false)
                }
                if !problem.isEmpty { Text(problem).foregroundStyle(.red) }
                List(page?.folders ?? [], id: \.self) { f in
                    Button { go(f.path) } label: { Label(f.title, systemImage: "folder").frame(maxWidth: .infinity, alignment: .leading).contentShape(.rect) }.buttonStyle(.plain)
                }
                .overlay { if let p = page, p.folders.isEmpty, problem.isEmpty { Text("No folders in here.").foregroundStyle(.secondary) } }
            }.padding()
        }
        .task { go("") }
    }
    private func go(_ path: String) {
        asked += 1; let mine = asked; problem = ""
        Task {
            do { let p: Page = try await model.get("libraries/browse", ["path": path]); if mine == asked { page = p } }
            catch { if mine == asked { problem = error.localizedDescription } }
        }
    }
}

struct AddLibrary: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    static let languages = [("en-US", "English (US)"), ("en-GB", "English (UK)"), ("en-AU", "English (Australia)"), ("en-CA", "English (Canada)"), ("de-DE", "German"), ("fr-FR", "French"), ("fr-CA", "French (Canada)"), ("es-ES", "Spanish"), ("es-MX", "Spanish (Mexico)"), ("it-IT", "Italian"), ("nl-NL", "Dutch"), ("pt-BR", "Portuguese (Brazil)"), ("pt-PT", "Portuguese"), ("sv-SE", "Swedish"), ("da-DK", "Danish"), ("nb-NO", "Norwegian"), ("fi-FI", "Finnish"), ("pl-PL", "Polish"), ("cs-CZ", "Czech"), ("hu-HU", "Hungarian"), ("ru-RU", "Russian"), ("tr-TR", "Turkish"), ("ja-JP", "Japanese"), ("ko-KR", "Korean"), ("zh-CN", "Chinese")]
    struct Ask: Encodable { var name, kind, language: String; var folders: [String] }
    @State private var name = ""
    @State private var kind = "movie"
    @State private var language = { let mine = Locale.current.identifier.replacingOccurrences(of: "_", with: "-"); return AddLibrary.languages.contains { $0.0 == mine } ? mine : "en-US" }()
    @State private var folders = [""]
    @State private var problem = ""
    @State private var busy = false
    var body: some View {
        Sheet(title: "Add a library", close: "Cancel") {
            Form {
                if !problem.isEmpty { Text(problem).foregroundStyle(.red) }
                Section {
                    TextField("Name", text: $name, prompt: Text("Name, like Kids films"))
                    Picker("Kind", selection: $kind) { ForEach(LibrariesView.kinds, id: \.0) { Text(L($0.1)).tag($0.0) } }
                    if !["photo", "video"].contains(kind) { Picker("Language for titles and descriptions", selection: $language) { ForEach(Self.languages, id: \.0) { Text(L($0.1)).tag($0.0) } } }
                }
                Section("Folders") { FolderList(folders: $folders) }
                Section {
                    Button("Add library") { add() }.mainButton().disabled(busy || name.trimmingCharacters(in: .whitespaces).isEmpty || FolderList.clean(folders).isEmpty)
                } footer: { Text("Plex makes the library and looks through its folders. It shows in the menu once Plex is done.") }
            }.formStyle(.grouped)
        }
    }
    private func add() {
        busy = true; problem = ""
        Task {
            do { try await model.tell("libraries", Ask(name: name, kind: kind, language: language, folders: FolderList.clean(folders))); model.notice = "“\(name.trimmingCharacters(in: .whitespaces))” was added to Plex. It shows in the menu once Plex has looked through it."; dismiss() }
            catch { problem = error.localizedDescription }
            busy = false
        }
    }
}

/// The folders and the delete button of one library, inside Manage library.
struct LibraryFoldersPart: View {
    @Environment(Model.self) private var model
    @Environment(\.dismiss) private var dismiss
    let id, title: String
    let start: [String]
    var saved: () -> Void = {}
    struct Folders: Encodable { var `do` = "folders"; var folders: [String] }
    struct Confirm: Encodable { var confirm: String }
    @State private var folders: [String] = []
    @State private var said = ""
    @State private var problem = ""
    @State private var deleting = false
    @State private var typed = ""
    var body: some View {
        Section {
            FolderList(folders: $folders)
            HStack { Button("Save folders") { save() }.disabled(FolderList.clean(folders).isEmpty || FolderList.clean(folders) == start); if !said.isEmpty { Text(said).foregroundStyle(.secondary) } }
            if !problem.isEmpty { Text(problem).foregroundStyle(.red) }
        } header: { Text("Folders") } footer: { Text("Plex looks for titles in these folders.") }
        .onAppear { if folders.isEmpty { folders = start.isEmpty ? [""] : start } }
        Section {
            Button("Delete library…", role: .destructive) { typed = ""; deleting = true }
        } header: { Text("Delete library") } footer: { Text("Plex forgets everything in “\(title)”: titles, watch history, ratings and collections. Your files stay on disk.") }
        .alert("Delete “\(title)”?", isPresented: $deleting) {
            TextField(title, text: $typed).autocorrectionDisabled()
            Button("Delete library", role: .destructive) { drop() }.disabled(typed.trimmingCharacters(in: .whitespaces) != title.trimmingCharacters(in: .whitespaces))
            Button("Cancel", role: .cancel) {}
        } message: { Text("Plex forgets everything in this library: titles, watch history, ratings and collections. This can’t be undone. Your files stay on disk.\n\nTo go ahead, type the library’s name: \(title)") }
    }
    private func save() {
        problem = ""; said = ""
        Task {
            do { try await model.tell("library/\(id)", Folders(folders: FolderList.clean(folders))); said = L("Folders saved. Plex looks through them now."); saved() }
            catch { problem = error.localizedDescription }
        }
    }
    private func drop() {
        guard typed.trimmingCharacters(in: .whitespaces) == title.trimmingCharacters(in: .whitespaces) else { problem = "The name didn’t match, so nothing was deleted."; return }
        Task {
            do {
                try await model.delete("library/\(id)", saying: Confirm(confirm: typed))
                model.notice = "“\(title)” was deleted from Plex."; await model.load(); model.changes += 1; dismiss()
            } catch { problem = error.localizedDescription }
        }
    }
}
