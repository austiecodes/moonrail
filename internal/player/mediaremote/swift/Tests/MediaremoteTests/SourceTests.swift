import Foundation
import MediaRemoteAdapter
@testable import Mediaremote
import XCTest

final class SourceTests: XCTestCase {
    func testOnlyNetEaseIsAcceptedFromMediaRemote() throws {
        func playback(_ source: String?) throws -> Playback? {
            var payload = ["title": "Test track"]
            payload["bundleIdentifier"] = source
            let info = try JSONDecoder().decode(TrackInfo.self, from: JSONEncoder().encode(payload))
            return NativePlayer.acceptedPlayback(info)
        }

        XCTAssertEqual(try playback("com.netease.163music")?.title, "Test track")
        for id in ["com.google.Chrome", "com.apple.Safari", "org.mozilla.firefox", "com.netease.163music.helper", "com.spotify.client", "com.apple.Music", ""] {
            XCTAssertNil(try playback(id))
        }
        XCTAssertNil(try playback(nil))
        XCTAssertNil(NativePlayer.acceptedPlayback(nil))
    }
}
