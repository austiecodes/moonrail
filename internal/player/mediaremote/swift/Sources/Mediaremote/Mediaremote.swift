import Foundation
import MediaRemoteAdapter

private let netEaseBundleID = "com.netease.163music"

func makePlayer() throws -> any Player {
    NativePlayer()
}

final class NativePlayer: Player {
    private let controller: MediaController
    private let lock = NSLock()
    private var latest: Playback?
    private var updateInFlight = false
    private var closed = false

    init() {
        controller = MediaController(bundleIdentifiers: [netEaseBundleID])
        controller.onTrackInfoReceived = { [weak self] info, _ in
            self?.receive(info)
        }
        controller.startListening()
    }

    func close() throws {
        lock.lock()
        closed = true
        lock.unlock()
        controller.stopListening()
    }

    func current() async throws -> Playback {
        lock.lock()
        if closed {
            lock.unlock()
            throw NativeError.closed
        }
        let latest = latest
        lock.unlock()
        if let playback = snapshot(latest) {
            return playback
        }

        lock.lock()
        let shouldUpdate = !updateInFlight && !closed
        if shouldUpdate {
            updateInFlight = true
        }
        lock.unlock()
        if shouldUpdate {
            controller.updatePlayerState(userInfo: ["request": "current"])
        }
        for _ in 0..<15 {
            try await Task.sleep(nanoseconds: 100_000_000)
            if let playback = snapshot() {
                return playback
            }
        }
        return emptyPlayback()
    }

    func control(command: Command, position: Duration) throws {
        lock.lock()
        let isClosed = closed
        lock.unlock()
        if isClosed {
            throw NativeError.closed
        }
        switch command {
        case .previous:
            controller.previousTrack()
        case .playPause:
            controller.togglePlayPause()
        case .next:
            controller.nextTrack()
        case .seek:
            controller.setTime(seconds: durationSeconds(position))
        }
    }

    private func receive(_ info: TrackInfo?) {
        let playback = info.map(makePlayback) ?? emptyPlayback()
        lock.lock()
        updateInFlight = false
        if closed {
            lock.unlock()
            return
        }
        latest = playback
        lock.unlock()
    }

    private func snapshot(_ playback: Playback? = nil) -> Playback? {
        lock.lock()
        guard var playback = playback ?? latest else {
            lock.unlock()
            return nil
        }
        lock.unlock()

        let now = Date()
        if playback.playing {
            playback.position += .seconds(now.timeIntervalSince(playback.sampled))
            if playback.duration > .zero {
                playback.position = min(playback.position, playback.duration)
            }
        }
        playback.sampled = now
        return playback
    }

    private func makePlayback(_ info: TrackInfo) -> Playback {
        let now = Date()
        return Playback(
            title: info.title ?? "",
            artist: info.artist ?? "",
            album: info.album ?? "",
            duration: .seconds(info.durationMicros.map { $0 / 1_000_000 } ?? 0),
            position: .seconds(info.elapsedTimeMicros.map { $0 / 1_000_000 } ?? 0),
            sampled: now,
            playing: info.isPlaying ?? false
        )
    }

    private func emptyPlayback() -> Playback {
        Playback(title: "", artist: "", album: "", duration: .zero, position: .zero, sampled: Date(), playing: false)
    }

    private func durationSeconds(_ duration: Duration) -> Double {
        let components = duration.components
        return Double(components.seconds) + Double(components.attoseconds) / 1_000_000_000_000_000_000
    }
}
