# Moonrail

<img src="assets/AppIcon.png" width="104" alt="Moonrail">

Moonrail shows synchronized lyrics for Music and Spotify on macOS 13 or later.
The macOS menu bar and floating window share one playback clock. The app
uses [MyGo](https://github.com/egoist/mygo) for native views and
[purego](https://github.com/ebitengine/purego) to call system frameworks.
The bundle has one Go executable. It needs no Swift helper, AppleScript,
web view, or additional runtime.

## Build and run

Use Go 1.27.4 and Swift 6.2 or later on macOS. CI uses Xcode 26.2.
The MyGo CLI and library share the version in `go.mod`.
Run these commands from the repository root.

```sh
export CGO_ENABLED=0
go test ./...
go vet ./...
mygo_version=$(go list -m -f '{{.Version}}' github.com/egoist/mygo)
go run "github.com/egoist/mygo/cmd/mygo@$mygo_version" build -skip-dmg
open "build/darwin-$(go env GOARCH)/Moonrail.app"
```

Use the app bundle for playback. It includes the Automation usage description.
When macOS asks, allow Moonrail to control Music or Spotify. You can review the
permission in **System Settings → Privacy & Security → Automation**.
Click the Moonrail icon in the Dock or the menu bar to open the controls.
You can also click the track title or the current line in the menu bar.
macOS sets the color of the menu bar icon to match the background.

Moonrail uses software rendering by default to reduce memory use. If you
keep **Full lyrics** open, Metal can reduce CPU use while the list scrolls.
To try Metal, quit Moonrail and start the app with the following command.

```sh
MYGO_GPU=1 "build/darwin-$(go env GOARCH)/Moonrail.app/Contents/MacOS/Moonrail"
```

If you edit `assets/logo.svg` or `assets/AppIcon.svg`, run
`rsvg-convert assets/AppIcon.svg -o assets/AppIcon.png` before you build
the app. The menu bar uses `assets/logo-template.svg`.

## Try both displays

Click **Preview** for a silent, looping sample. Click **End preview** to
follow the player again. To start directly with a local file and skip
player and network access, run the following command.

```sh
CGO_ENABLED=0 go run . -preview testdata/preview.lrcx
```

- **Menu bar lyrics** shows the current line. Use **Lyrics width** in
  **Display** to set the text area from 100 to 300 points. The default is
  220 points, plus the fixed icon. Long lines scroll at up to 60 frames per
  second. Hover to read the entire line. When lyrics are missing, the
  menu bar shows the song title. Turn the switch off to show only the
  Moonrail icon.
- **Show in Dock** is on by default. Turn it off to hide Moonrail from
  the Dock and the app switcher. The menu bar icon stays available.
- **Floating lyrics** shows the current line above other windows while
  music plays. The second line shows the first translation or the next
  lyric. Drag the caption to move it. Use **Recenter** to put it at the
  bottom of the current display. Enable **Click through floating lyrics**
  to work in the window underneath. Disable it to drag again.
  Moonrail releases the window when you turn off floating lyrics or
  after the window stays hidden for 30 seconds.
- **Full lyrics** follows the current line. Double-click a line to seek
  in the player or the preview. The player buttons in the header skip
  tracks and pause or resume playback.
- **Earlier** and **Later** change the lyric timing by 0.1 seconds.
  Click the timing value to reset it. A track change also resets it.

## Lyrics and privacy

Moonrail reads UTF-8 LRC and LRCX files with line timestamps. It checks
`~/Music/Moonrail/Title - Artist.lrcx` first and then the same name with
`.lrc`. If neither file exists, it checks `~/Music/LyricsX/` in the same
order. It trims spaces and replaces slashes with colons in file names.
Moonrail leaves both libraries unchanged.

**Search LRCLIB online** is on by default. If no local file exists, Moonrail
sends the title, artist, and available album and duration to
[LRCLIB](https://lrclib.net/docs). If the first request finds no timed
lyrics, it searches by title and artist and checks the duration. It keeps
the response in memory. Turn the switch off for local lookup only.

Use **Open LRC…** or drop a file on the menu bar to override the current
track. Without a track, the file opens in preview mode. **Reload** restores
automatic lookup. If no match is available, the **Display** tab shows the
reason. To log playback state and lookup results, launch the executable
inside the bundle with `-verbose`.

## Upgrading from LyricsX

Quit the previous app before you open Moonrail. Moonrail uses the bundle ID
`me.austie.moonrail`. macOS may ask for Automation access again.

Moonrail saves preferences in `~/Library/Application Support/Moonrail/settings.json`.
If this file does not exist, Moonrail reads the Go prototype's settings from
`~/Library/Application Support/LyricsX Go/settings.json`. Changes go only to
the Moonrail file.

## Scope and credits

Moonrail is a standalone Go app. It supports line synchronization with
Music, Spotify, local files, and LRCLIB. The earlier Swift app is in the
[LyricsX repository](https://github.com/austiecodes/LyricsX). Its word-level
karaoke, additional providers and players, automatic translation, widgets,
and login helper are outside the current scope of Moonrail.

The project builds on [LyricsX](https://github.com/ddddxxx/LyricsX) and
the [MxIris fork](https://github.com/MxIris-LyricsX-Project/LyricsX).
[Vinyl](https://github.com/VariableThe/Vinyl) and
[Floating Lyrics](https://github.com/malemalice/floating-lyrics) informed
the scrolling menu bar and two-line floating display.

See the [Mozilla Public License 2.0](LICENSE). Lyrics belong to their owners.
