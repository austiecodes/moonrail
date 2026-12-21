package app

import (
	"encoding/json/v2"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/austiecodes/moonrail/internal/lyrics"
)

type preferences struct {
	Desktop, MenuBar, Online bool
	ShowInDock               bool
	ClickThrough, SecondLine bool
	FontSize                 int
	MenuBarWidth             int
	Position                 *mygo.Point `json:",omitempty"`
}

const saveDelay = 300 * time.Millisecond

func readPreferences(paths ...string) preferences {
	defaults := preferences{Desktop: true, MenuBar: true, Online: true, ShowInDock: true, SecondLine: true, FontSize: 28, MenuBarWidth: defaultMenuWidth}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		prefs := defaults
		if err == nil {
			err = json.Unmarshal(data, &prefs, json.MatchCaseInsensitiveNames(true))
		}
		if err == nil {
			return prefs
		}
		log.Print(err)
		defaults.Online = false
		break
	}
	return defaults
}

func newApp(config, music, sampleLyrics string) *app {
	settingsPath := filepath.Join(config, name, "settings.json")
	prefs := readPreferences(settingsPath, filepath.Join(config, "LyricsX Go", "settings.json"))
	return &app{
		speakers:     newSpeakers(),
		sampleLyrics: sampleLyrics,
		settingsPath: settingsPath,
		position:     prefs.Position,
		library:      lyrics.NewLibrary(filepath.Join(music, name), filepath.Join(music, "LyricsX")),
		desktop:      ui.NewSignal(prefs.Desktop),
		menuBar:      ui.NewSignal(prefs.MenuBar),
		menuWidth:    ui.NewSignal(float64(min(maxMenuWidth, max(minMenuWidth, prefs.MenuBarWidth)))),
		online:       ui.NewSignal(prefs.Online),
		showInDock:   ui.NewSignal(prefs.ShowInDock),
		clickThrough: ui.NewSignal(prefs.ClickThrough),
		secondLine:   ui.NewSignal(prefs.SecondLine),
		fontSize:     ui.NewSignal(min(max(prefs.FontSize, minFont), maxFont)),
		state:        ui.NewSignal(display{}),
		stopPlayer:   func() {},
		stopLookup:   func() {},
	}
}

func (a *app) applyDock() {
	if a.showInDock.Peek() {
		mygo.App.Dock.Show()
	} else {
		mygo.App.Dock.Hide()
	}
}

func (a *app) save() {
	a.writeSettings()
	a.refresh()
}

func (a *app) rememberPosition(bounds mygo.Rectangle) {
	point := mygo.Point{X: bounds.X, Y: bounds.Y}
	if a.position != nil && *a.position == point {
		return
	}
	a.position = &point
	a.scheduleSave()
}

func (a *app) scheduleSave() {
	if a.saveTimer != nil {
		a.saveTimer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(saveDelay, func() {
		mygo.RunOnMain(func() {
			if a.saveTimer == timer {
				a.saveTimer = nil
				a.writeSettings()
			}
		})
	})
	a.saveTimer = timer
}

func (a *app) writeSettings() {
	data, err := json.Marshal(preferences{
		Desktop:      a.desktop.Peek(),
		MenuBar:      a.menuBar.Peek(),
		MenuBarWidth: int(a.menuWidth.Peek()),
		Online:       a.online.Peek(),
		ShowInDock:   a.showInDock.Peek(),
		ClickThrough: a.clickThrough.Peek(),
		SecondLine:   a.secondLine.Peek(),
		FontSize:     a.fontSize.Peek(),
		Position:     a.position,
	})
	if err == nil {
		err = os.MkdirAll(filepath.Dir(a.settingsPath), 0700)
	}
	if err == nil {
		err = os.WriteFile(a.settingsPath+".tmp", data, 0600)
		if err == nil {
			err = os.Rename(a.settingsPath+".tmp", a.settingsPath)
		}
	}
	if err != nil {
		log.Printf("Cannot save settings: %v", err)
	}
}
