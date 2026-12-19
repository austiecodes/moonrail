package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	d, next := a.frame(time.Now())
	if wait := a.menu.update(a.tray, d, a.menuBar.Peek()); wait > 0 && (next == 0 || wait < next) {
		next = wait
	}
	if next > 0 {
		var timer *time.Timer
		timer = time.AfterFunc(next, func() {
			mygo.RunOnMain(func() {
				if a.timer == timer {
					a.refresh()
				}
			})
		})
		a.timer = timer
	}
	a.state.Set(d.display)
	visible := a.desktop.Peek() && d.playing && d.line.Text != ""
	if visible != a.overlay.IsVisible() {
		if visible {
			a.overlay.ShowInactive()
		} else {
			a.overlay.Hide()
		}
	}
}

const (
	minFont       = 18
	maxFont       = 38
	overlayHeight = 172
)

func overlayBounds(area mygo.Rectangle) mygo.Rectangle {
	width := max(1, min(880, area.Width-32))
	height := min(overlayHeight, area.Height)
	return mygo.Rectangle{
		X: area.X + (area.Width-width)/2, Y: area.Y + max(0, area.Height-height-32),
		Width: width, Height: height,
	}
}

func (a *app) resetPosition() {
	area := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
	a.overlay.SetBounds(overlayBounds(area))
	a.rememberPosition()
}

func (a *app) preferredBounds() mygo.Rectangle {
	if a.position == nil {
		return overlayBounds(mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea)
	}
	point := *a.position
	area := mygo.Screen.DisplayNearestPoint(point).WorkArea
	r := overlayBounds(area)
	if point.X >= area.X && point.Y >= area.Y && point.X <= area.X+area.Width-r.Width && point.Y <= area.Y+area.Height-r.Height {
		r.X, r.Y = point.X, point.Y
	}
	return r
}

func (a *app) ready() {
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{ID: "lyrics", Title: "♫", ToolTip: name})
	if err != nil {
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
	r := a.preferredBounds()
	a.overlay = mygo.NewWindow(mygo.WindowOptions{
		Title: name, Width: r.Width, Height: r.Height, Position: &mygo.Point{X: r.X, Y: r.Y},
		Panel: true, Hidden: true, Frameless: true, Transparent: true, DisableResize: true,
		DisableShadow: true, DisableFocus: true, IgnoreMouseEvents: a.clickThrough.Peek(),
		Content: ui.View(a.caption),
	})
	a.overlay.OnMove(a.rememberPosition)
	a.stopDisplays = mygo.Screen.OnDisplaysChanged(func() {
		a.overlay.SetBounds(a.preferredBounds())
	})
}

func (a *app) caption() {
	ui.Current().Root().Style(s.Background(s.Transparent))
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.End)).Children(func() {
		ui.Row().DragWindow().OnWindowDoubleClick(a.resetPosition).Style(
			s.MaxWidth(s.Fill), s.Align(s.Center), s.Gap(16), s.Padding(14, 20),
			s.Background(s.RGBA(12, 24, 34, 0.91)), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.1)),
		).Children(func() {
			ui.Box().Style(s.Width(20), s.Height(22), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) { waveform(p, r, mint) })
			ui.Column().Style(s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(func() string { return a.state.Get().line.Text }).Style(s.MaxLines(2),
					s.TextColor(s.Hex("#f8fcff")), s.Dynamic(func() s.Attr { return s.FontSize(float32(a.fontSize.Get())) }), s.FontWeight(s.Semibold))
				ui.Show(func() bool { return a.secondLine.Get() && a.state.Get().second != "" }, func() {
					ui.Text(func() string { return a.state.Get().second }).Style(s.MaxLines(1), s.Dynamic(func() s.Attr {
						color := s.Hex("#becbd4")
						if a.state.Get().line.Translation != "" {
							color = mint
						}
						return s.Of(s.TextColor(color), s.FontSize(float32(a.fontSize.Get())*0.64))
					}))
				})
			})
		})
	})
}

func clock(t time.Duration) string {
	return fmt.Sprintf("%d:%02d", int(t.Minutes()), int(t.Seconds())%60)
}

func (d display) subtitle() string {
	if d.title == "" {
		return "Play a song in Music or Spotify."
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
