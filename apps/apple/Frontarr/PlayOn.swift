import AVFoundation

// Playing goes on when Frontarr's address changes: leaving home, coming back,
// or the server starting again. Both addresses lead to the same server, so the
// same stream is opened again at the other one, from the same second.

/// Looks after one player. Once a second it sees whether the address in use
/// has changed, or whether playing broke off, and has the stream opened again.
@MainActor final class PlayOn {
    enum Act {
        case move // the same stream, at the address in use now
        case again // asked for anew: the stream itself is gone
        case unreachable, unplayable
    }
    private weak var model: Model?
    private let player: AVPlayer
    /// Told when the connection is lost, and when it's back.
    var lost: (Bool) -> Void = { _ in }
    /// wanted: it was playing, not paused. False when the stream couldn’t be opened.
    var act: (Act, _ wanted: Bool) async -> Bool = { _, _ in true }
    private var address = "", pair: [String] = []
    private var on = false, began = false, broke = false, wanted = true, busy = false
    private var beat = 0, looking = false
    private var stuck = 0, steady = 0, tries = 0, last = -1.0, held = 0.0
    private var clock: Task<Void, Never>?
    private var note: NSObjectProtocol?

    init(_ player: AVPlayer) {
        self.player = player
        note = NotificationCenter.default.addObserver(forName: AVPlayerItem.failedToPlayToEndTimeNotification, object: nil, queue: .main) { [weak self] n in
            let item = n.object as? AVPlayerItem
            MainActor.assumeIsolated { if let self, item === self.player.currentItem { self.broke = true } }
        }
        clock = Task { [weak self] in
            while !Task.isCancelled { try? await Task.sleep(for: .seconds(1)); guard let self else { return }; self.tick() }
        }
    }
    /// A stream from the server was given to the player.
    func opened(_ m: Model) { model = m; address = m.address; pair = [m.home, m.away].filter { !$0.isEmpty }; on = true; began = false; broke = false; wanted = true; stuck = 0 }
    /// Nothing from the server is playing.
    func rest() { on = false; tries = 0; began = false }
    /// It has played, so trouble now is looked after here.
    var playing: Bool { on && began }
    func end() { rest(); clock?.cancel(); if let note { NotificationCenter.default.removeObserver(note) }; note = nil }

    private func tick() {
        guard on, !busy, let model, let item = player.currentItem else { return }
        if item.status == .readyToPlay, !broke { began = true; wanted = player.timeControlStatus != .paused }
        guard began else { return }
        // Away may only have been for a moment, while the server at home started again.
        beat += 1
        if beat % 60 == 0, !looking, wanted, model.address == model.away { looking = true; Task { if await model.choose() { model.changes += 1 }; looking = false } }
        let t = player.currentTime().seconds
        // Still filling is slow, not stuck.
        let have = item.loadedTimeRanges.map { $0.timeRangeValue.duration.seconds }.reduce(0, +), filling = have > held + 0.05
        held = have
        if player.timeControlStatus == .waitingToPlayAtSpecifiedRate, !filling, abs(t - last) < 0.05 { stuck += 1; steady = 0 } else { stuck = 0; if abs(t - last) >= 0.05 { steady += 1 } }
        if steady > 10 { tries = 0 }
        last = t
        if moved(model) || bad || stuck > 0 && stuck % 5 == 0 { run { await self.look(model) } }
    }
    private var bad: Bool { broke || player.currentItem?.status == .failed }
    /// To the same server's other address, never to another server.
    private func moved(_ m: Model) -> Bool { m.address != address && pair.contains(m.address) }
    private func run(_ f: @escaping () async -> Void) { busy = true; Task { await f(); busy = false } }
    private func move() async {
        guard let model else { return }
        let to = model.address
        // What it has goes on playing when the new way doesn't open; then it's looked at again.
        guard await act(.move, wanted) else { return }
        address = to; broke = false; stuck = 0; steady = 0
    }
    private func look(_ m: Model) async {
        let start = Date.now
        var gone = false
        while on {
            if await m.reach() {
                if !bad { wanted = player.timeControlStatus != .paused } // paused meanwhile
                if gone { lost(false) }
                // It answers and nothing broke: slow is not lost, so it gets longer.
                guard on, gone || bad || moved(m) || stuck >= 15 else { return }
                if !bad, !gone, stuck < 15 { return await move() } // only the address changed
                tries += 1
                switch tries {
                case 1: await move()
                case 2:
                    let at = m.address
                    if await act(.again, wanted) { return }
                    // The address went while asking: that says nothing about the film, so it's asked once more.
                    let there = await m.reach()
                    if !there || m.address != at { tries = 1; broke = true }
                default: on = false; _ = await act(.unplayable, wanted)
                }
                return
            }
            if !gone { gone = true; lost(true) }
            if Date.now.timeIntervalSince(start) > 120 { on = false; _ = await act(.unreachable, wanted); return }
            try? await Task.sleep(for: .seconds(2))
        }
    }
}
