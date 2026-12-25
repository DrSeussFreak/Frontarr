import SwiftUI
import UserNotifications

// News from the server as system notifications: a new episode of a show you
// watch, a film from your watchlist that has arrived, and for the owner,
// recordings that finished or failed. Looked for every two minutes while the
// app is open (on the Mac it keeps running with no window).

@MainActor final class Notifier {
    static let shared = Notifier()
    private var task: Task<Void, Never>?
    struct Feed: Decodable { struct Item: Decodable { var id: Int; var title, text: String; var key: String? }; var last: Int; var items: [Item] }

    func start(_ model: Model) {
        guard task == nil else { return }
        UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound]) { _, _ in }
        task = Task { [weak model] in
            while !Task.isCancelled {
                if let model { await self.look(model) }
                try? await Task.sleep(for: .seconds(120))
            }
        }
    }

    private func look(_ model: Model) async {
        guard model.me?.signedIn == true else { return }
        let k = "notifyLast/" + model.address + "/" + (model.me?.name ?? "")
        let since = UserDefaults.standard.integer(forKey: k)
        guard let f: Feed = try? await model.get("notifications", ["since": String(since)]) else { return }
        for i in f.items.suffix(5) {
            let c = UNMutableNotificationContent()
            c.title = i.title
            c.body = i.text
            c.sound = .default
            if let key = i.key { c.userInfo = ["key": key] }
            try? await UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: "frontarr-\(i.id)", content: c, trigger: nil))
        }
        if f.items.count > 5 {
            let c = UNMutableNotificationContent()
            c.title = "Frontarr"
            c.body = "And \(f.items.count - 5) more new things."
            try? await UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: "frontarr-more-\(f.last)", content: c, trigger: nil))
        }
        UserDefaults.standard.set(f.last, forKey: k)
    }
}
