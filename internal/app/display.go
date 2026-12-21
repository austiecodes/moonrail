package app

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/austiecodes/moonrail/internal/lyrics"
)

type display struct {
	title, artist, player, source, status string
	preview, playing                      bool
	position, duration, offset            time.Duration
	line                                  lyrics.Line
	index                                 int
	second                                string
}

type frame struct {
	display
	elapsed, length time.Duration
}

func (a *app) frame(now time.Time) (frame, time.Duration) {
	p := a.track
	pos := p.At(now)
	if a.preview {
		pos = now.Sub(p.Sampled) % p.Duration
	}
	cue := a.doc.CueAt(pos+a.offset, p.Duration+a.offset)
	d := frame{display: display{
		title: p.Title, artist: p.Artist, player: p.Player, source: a.doc.Source, status: a.status,
		playing: p.Playing, preview: a.preview, line: cue.Line, index: cue.Index, offset: a.offset,
		position: pos.Truncate(time.Second), duration: p.Duration,
		second: cue.Translation,
	}, elapsed: cue.Elapsed, length: cue.Length}
	if d.second == "" {
		d.second = cue.Next
	}
	if !p.Playing || p.Duration > 0 && pos >= p.Duration {
		return d, 0
	}
	next := cue.Length - cue.Elapsed
	if a.preview {
		if next <= 0 {
			next = p.Duration - pos
		}
		next = min(next, time.Second-pos%time.Second, p.Duration-pos)
	}
	return d, max(0, next)
}

func (a *app) refresh() {
	if a.timer != nil {
		a.timer.Stop()
		a.timer = nil
	}
	now := time.Now()
	d, next := a.frame(now)
	if wait := a.menu.update(a.tray, d, a.menuBar.Peek(), int(a.menuWidth.Peek())); wait > 0 && (next == 0 || wait < next) {
		next = wait
	}
	if next > 0 {
		var timer *time.Timer
		timer = time.AfterFunc(time.Until(now.Add(next)), func() {
			mygo.RunOnMain(func() {
				if a.timer == timer {
					a.refresh()
				}
			})
		})
		a.timer = timer
	}
	a.state.Set(d.display)
	a.updateOverlay(d.display, now)
}

func (a *app) updateOverlay(d display, now time.Time) {
	switch {
	case !a.desktop.Peek():
		if a.overlay != nil {
			a.overlay.Destroy()
		}
	case !d.playing || d.line.Text == "":
		if a.overlay == nil {
			return
		}
		if a.overlayHiddenAt.IsZero() {
			a.overlayHiddenAt = now
			a.overlay.Hide()
		} else if now.Sub(a.overlayHiddenAt) >= overlayIdle {
			a.overlay.Destroy()
		}
	default:
		a.overlayHiddenAt = time.Time{}
		if a.overlay == nil {
			a.createOverlay()
		}
		if !a.overlay.IsVisible() {
			a.overlay.ShowInactive()
		}
	}
}
func (a *app) ready() {
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{ID: "lyrics", ToolTip: name})
	if err != nil {
		log.Fatal(err)
	}
	a.menu.button = findStatusButton()
	if err := a.menu.setIcon(a.tray, menuLogo); err != nil {
		log.Fatal(err)
	}
	a.tray.SetAccessibilityLabel(name)
	a.tray.OnClick(a.togglePanel)
	a.tray.OnRightClick(a.togglePanel)
	a.tray.SetFileDropEnabled(true)
	a.tray.OnFileDrop(func(files []string) {
		if len(files) > 0 {
			a.open(files[0], false)
		}
	})
}
func clock(t time.Duration) string {
	return fmt.Sprintf("%d:%02d", int(t.Minutes()), int(t.Seconds())%60)
}

func (d display) subtitle() string {
	if d.title == "" {
		if d.player != "" {
			return d.player
		}
		return "Play music on this Mac or select a Sonos room."
	}
	if d.preview {
		return name + " · Local preview"
	}
	parts := []string{d.player}
	if d.artist != "" {
		parts = append(parts, d.artist)
	}
	if !d.playing {
		parts = append(parts, "Paused")
	}
	return strings.Join(parts, " · ")
}
