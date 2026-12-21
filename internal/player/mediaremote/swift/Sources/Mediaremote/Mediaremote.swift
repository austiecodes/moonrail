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
    private var closed = false

    init() {
        controller = MediaController(bundleIdentifiers: [netEaseBundleID])
        controller.onTrackInfoReceived = { [weak self] info, _ in
            self?.receive(info)
        }
        controller.onListenerTerminated = { [weak self] in
            self?.receive(nil)
        }
        controller.onDecodingError = { [weak self] _, _ in
            self?.receive(nil)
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
        try lock.withLock {
            if closed {
                throw NativeError.closed
            }
            return snapshot()
        }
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
        lock.withLock {
            if !closed {
                latest = Self.acceptedPlayback(info)
            }
        }
    }

    private func snapshot() -> Playback {
        guard var playback = latest else {
            return emptyPlayback()
        }

        let now = Date()
        if playback.playing {
            playback.position += .seconds(max(0, now.timeIntervalSince(playback.sampled)))
            if playback.duration > .zero {
                playback.position = min(playback.position, playback.duration)
            }
        }
        playback.sampled = now
        return playback
    }

    static func acceptedPlayback(_ info: TrackInfo?) -> Playback? {
        guard let info, info.bundleIdentifier == netEaseBundleID,
              let title = info.title, !title.isEmpty else {
            return nil
        }
        let sampled = info.timestampEpochMicros.map { Date(timeIntervalSince1970: $0 / 1_000_000) } ?? Date()
        return Playback(
            title: title,
            artist: info.artist ?? "",
            album: info.album ?? "",
            duration: .seconds(info.durationMicros.map { $0 / 1_000_000 } ?? 0),
            position: .seconds(info.elapsedTimeMicros.map { $0 / 1_000_000 } ?? 0),
            sampled: sampled,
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
