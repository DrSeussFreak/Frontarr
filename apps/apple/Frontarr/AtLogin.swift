import SwiftUI
import ServiceManagement

// Frontarr can open by itself when you log in to this Mac, with no window, so
// it keeps checking in: downloads the owner removes are deleted here even if
// nobody opens it. Click Frontarr in the Dock to see it.

enum AtLogin {
    static var on: Bool { SMAppService.mainApp.status == .enabled }
    /// macOS wants the person to allow it in System Settings first.
    static var waiting: Bool { SMAppService.mainApp.status == .requiresApproval }
    static func set(_ on: Bool) throws {
        if on { try SMAppService.mainApp.register() } else { try SMAppService.mainApp.unregister() }
    }

    /// Opened by macOS at login: stay out of sight, but keep running.
    @MainActor static func hideIfOpenedAtLogin() {
        guard let e = NSAppleEventManager.shared().currentAppleEvent, e.eventID == kAEOpenApplication,
              e.paramDescriptor(forKeyword: keyAEPropData)?.enumCodeValue == keyAELaunchedAsLogInItem else { return }
        NSApp.hide(nil)
        // The window appears a moment after launch; hide again once it has.
        Task { @MainActor in try? await Task.sleep(for: .seconds(1)); NSApp.hide(nil) }
    }
}

/// The setting, on the Settings page.
struct OpenAtLogin: View {
    @State private var on = AtLogin.on
    @State private var waiting = AtLogin.waiting
    @State private var problem: String?
    var body: some View {
        Toggle(isOn: Binding(get: { on || waiting }, set: { want in
            do { try AtLogin.set(want); problem = nil } catch { problem = "macOS didn’t allow it: \(error.localizedDescription)" }
            on = AtLogin.on; waiting = AtLogin.waiting
        })) {
            Text("Open at login, quietly")
            Text("Frontarr opens with no window when you log in, so downloads the owner removes are deleted on this Mac even if nobody opens it.")
        }
        if waiting {
            HStack {
                Text("Allow Frontarr in System Settings › General › Login Items first.").foregroundStyle(.secondary)
                Button("Open Login Items") { SMAppService.openSystemSettingsLoginItems() }
            }
        }
        if let p = problem { Text(p).foregroundStyle(.red) }
    }
}
