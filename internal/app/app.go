package app

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/austiecodes/moonrail/internal/lyrics"
	"github.com/austiecodes/moonrail/internal/player"
)

const name = "Moonrail"

const (
	previewTail = 4 * time.Second
)

func Run(sampleLyrics string) error {
	preview := flag.String("preview", "", "loop a local LRC or LRCX file without a player")
	verbose := flag.Bool("verbose", false, "log player and lyrics status without track names")
	checkRooms := flag.Bool("sonos-check", false, "check Sonos discovery and read room status without changing playback")
	flag.Parse()
	if *checkRooms {
		return checkSonos()
	}
	if _, set := os.LookupEnv("MYGO_GPU"); !set {
		if err := os.Setenv("MYGO_GPU", "0"); err != nil {
			return err
		}
	}
	mygo.App.SetName(name)
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	mygo.App.SetPath(mygo.PathUserData, filepath.Join(config, name))
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	a := newApp(config, filepath.Join(home, "Music"), sampleLyrics)
	a.verbose = *verbose
	a.applyDock()
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(func() {
		a.ready()
		mygo.App.OnActivate(func(bool) { a.showPanel() })
		if *preview != "" && a.open(*preview, true) {
			return
		}
		a.followPlayer()
	})
	mygo.App.OnSecondInstance(func(args []string, cwd string) {
		fs := flag.NewFlagSet(name, flag.ContinueOnError)
		path := fs.String("preview", "", "preview a local file")
		if fs.Parse(args) == nil && *path != "" {
			if !filepath.IsAbs(*path) {
				*path = filepath.Join(cwd, *path)
			}
			a.open(*path, true)
		} else {
			a.showPanel()
		}
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.close() })
	return mygo.App.Run()
}

type app struct {
	tray                     *mygo.Tray
	menu                     menuLyrics
	panel, overlay           *mygo.Window
	overlayHiddenAt          time.Time
	desktop, menuBar, online *ui.Signal[bool]
	showInDock               *ui.Signal[bool]
	clickThrough, secondLine *ui.Signal[bool]
	fontSize                 *ui.Signal[int]
	menuWidth                *ui.Signal[float64]
	settingsPath             string
	position                 *mygo.Point
	saveTimer                *time.Timer
	library                  *lyrics.Library
	track                    player.Playback
	commands                 chan command
	doc                      lyrics.Document
	sampleLyrics             string
	status                   string
	preview, manual          bool
	verbose                  bool
	offset                   time.Duration
	state                    *ui.Signal[display]
	timer                    *time.Timer
	stopPlayer, stopLookup   context.CancelFunc
	speakers                 speakers
}

type command struct {
	playerName string
	action     player.Command
	position   time.Duration
	volume     *int
	mute       *bool
}

func (a *app) control(action player.Command, position time.Duration) {
	if a.preview {
		if action == player.Seek {
			a.track.Sampled = time.Now().Add(-position)
			a.refresh()
		}
		return
	}
	select {
	case a.commands <- command{playerName: a.track.Player, action: action, position: position}:
	default:
	}
}

func (a *app) seek(line lyrics.Line) {
	pos := max(0, line.At-a.doc.Offset-a.offset)
	if a.track.Duration > 0 {
		pos = min(pos, max(0, a.track.Duration-time.Millisecond))
	}
	a.control(player.Seek, pos)
}

func (a *app) close() {
	a.speakers.stopScan()
	a.stopPlayer()
	a.stopLookup()
	player.Close()
	if a.saveTimer != nil {
		a.saveTimer.Stop()
		a.saveTimer = nil
		a.writeSettings()
	}
	if a.timer != nil {
		a.timer.Stop()
		a.timer = nil
	}
	a.tray.Destroy()
}

func (a *app) followPlayer() {
	a.speakers.pending = nil
	a.stopPlayer()
	a.stopLookup()
	a.preview, a.manual = false, false
	a.track, a.doc, a.offset = player.Playback{}, lyrics.Document{}, 0
	a.status = ""
	a.refresh()
	ctx, cancel := context.WithCancel(context.Background())
	a.stopPlayer = cancel
	commands := make(chan command, 8)
	a.commands = commands
	if room := a.speakers.room.Peek(); room.ID != "" {
		a.speakers.ready.Set(false)
		go a.followRoom(ctx, room, commands)
		return
	}
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for ctx.Err() == nil {
			p, err := player.Current()
			mygo.RunOnMain(func() {
				if ctx.Err() == nil {
					a.receive(p, err)
				}
			})
			select {
			case <-ctx.Done():
				return
			case c := <-commands:
				if ctx.Err() == nil && c.playerName == p.Player {
					if err := player.Control(c.playerName, c.action, c.position); err != nil {
						mygo.RunOnMain(func() {
							if ctx.Err() == nil {
								showError("Playback control failed", err)
							}
						})
					}
				}
			case <-ticker.C:
			}
		}
	}()
}

func (a *app) receive(p player.Playback, err error) {
	changed := p.Track != a.track.Track || p.Player != a.track.Player
	if a.verbose {
		if err != nil && err.Error() != a.status {
			log.Print(err)
		} else if changed || p.Playing != a.track.Playing {
			log.Printf("Player %q, playing %t, track duration %s", p.Player, p.Playing, p.Duration)
		}
	}
	a.track = p
	if changed {
		a.offset = 0
		a.lookup()
	}
	if p.Title == "" {
		a.status = ""
		if err != nil {
			a.status = err.Error()
		}
	}
	a.refresh()
}

func (a *app) lookup() {
	a.stopLookup()
	a.manual = false
	a.doc, a.status = lyrics.Document{}, ""
	if a.track.Title == "" || a.preview {
		return
	}
	a.status = "Looking for lyrics…"
	ctx, cancel := context.WithCancel(context.Background())
	a.stopLookup = cancel
	track, online := a.track.Track, a.online.Peek()
	go func() {
		doc, err := a.library.Find(ctx, track, online)
		mygo.RunOnMain(func() { a.finishLookup(ctx, doc, err) })
	}()
}

func (a *app) finishLookup(ctx context.Context, doc lyrics.Document, err error) {
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		a.status = err.Error()
	} else {
		a.doc, a.status = doc, ""
	}
	if a.verbose {
		log.Printf("Loaded %d lines, online %t, error %v", len(doc.Lines), doc.Source == "LRCLIB", err)
	}
	a.refresh()
}

func (a *app) choose() {
	track := a.track.Track
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title: "Open lyrics", Filters: []mygo.FileFilter{{Name: "Timed lyrics", Extensions: []string{"lrc", "lrcx"}}},
	})
	if err != nil {
		showError("Cannot open lyrics", err)
	} else if len(paths) > 0 && a.track.Track == track {
		a.open(paths[0], false)
	}
}

func (a *app) demo() {
	sheet, err := lyrics.Parse(strings.NewReader(a.sampleLyrics))
	if err != nil {
		showError("Cannot start preview", err)
		return
	}
	a.useLyrics(lyrics.Document{Sheet: sheet, Source: "Night train"}, true)
}

func (a *app) open(path string, preview bool) bool {
	doc, err := lyrics.Open(path)
	if err != nil {
		showError("Cannot open lyrics", err)
		return false
	}
	a.useLyrics(doc, preview || a.track.Title == "" || a.preview)
	return true
}

func (a *app) useLyrics(doc lyrics.Document, preview bool) {
	a.stopLookup()
	if preview {
		a.stopPlayer()
		a.speakers.ready.Set(false)
		a.preview = true
		length := doc.Lines[len(doc.Lines)-1].At - doc.Offset + previewTail
		a.track = player.Playback{
			Track:  player.Track{Title: doc.Source, Duration: max(length, previewTail)},
			Player: "Preview", Playing: true, Sampled: time.Now(),
		}
	}
	a.doc, a.manual, a.offset, a.status = doc, true, 0, ""
	a.refresh()
}

func showError(message string, err error) {
	_, _ = mygo.Dialog.Message(mygo.MessageOptions{Type: mygo.MessageError, Message: message, Detail: err.Error()})
}
