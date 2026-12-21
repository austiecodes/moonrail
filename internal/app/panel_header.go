package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/austiecodes/moonrail/internal/player"
)

func (a *app) header() {
	ui.Row().Style(row, s.Gap(12), s.Height(44)).Children(func() {
		ui.Image(logo).Style(s.Size(44), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(func() string {
				if title := a.state.Get().title; title != "" {
					return title
				}
				return name
			}).Style(s.FontWeight(s.Semibold), s.FontSize(18), s.MaxLines(1)).TooltipTruncated()
			ui.Text(func() string { return a.state.Get().subtitle() }).Style(muted, s.MaxLines(1)).TooltipTruncated()
		})
		ui.Show(func() bool {
			d := a.state.Get()
			return !d.preview && (d.title != "" || a.speakers.ready.Get())
		}, func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				a.transport("Previous track", "backward.end.fill", player.Previous)
				ui.Show(func() bool { return a.state.Get().playing }, func() {
					a.transport("Pause", "pause.fill", player.PlayPause)
				}, func() {
					a.transport("Play", "play.fill", player.PlayPause)
				})
				a.transport("Next track", "forward.end.fill", player.Next)
			})
		})
	})
}

func (a *app) transport(label, symbol string, action player.Command) {
	button := quietButton(label, func() { a.control(action, 0) }).Tooltip(label).Style(s.Size(32), s.Padding(0), s.Radius(16))
	color := s.Palette.Text
	if action == player.PlayPause {
		button.Style(s.Size(36), s.Radius(18), s.Background(s.Palette.Text), s.Hover(s.Background(s.Palette.TextMuted)), s.Pressed(s.Background(colors.Action)))
		color = s.Palette.Background
	}
	button.Children(func() { symbolIcon(symbol).Size(16).Color(color) })
}

func (d display) message() string {
	switch {
	case d.status != "":
		return d.status
	case d.title == "":
		return "No song playing"
	case d.line.Text == "":
		return "Waiting for the next line…"
	}
	return d.line.Text
}

func (a *app) nowPlaying() {
	ui.Column().Style(s.Height(160), s.NoShrink(true), s.Padding(14, 16, 10), s.Gap(4)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.Clip(r, 14, func() {
				p.Image(vinyl, r, ui.Cover)
			})
		}).Children(func() {
		ui.Row().Style(row, s.Height(16)).Children(func() {
			ui.Image(logo).Style(s.Size(16))
			ui.Text(func() string {
				d := a.state.Get()
				switch {
				case d.preview:
					return "Synced lyrics"
				case d.source != "":
					return d.source
				case d.title != "":
					return "Now playing"
				default:
					return "Waiting for music"
				}
			}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colors.LyricsAccent), s.MaxWidth(190), s.MaxLines(1)).TooltipTruncated()
		})
		ui.Spacer()
		ui.Text(func() string { return a.state.Get().message() }).Style(s.FontWeight(s.Semibold), s.FontSize(20), s.TextColor(colors.LyricsText), s.MaxLines(2)).TooltipTruncated()
		ui.Text(func() string {
			d := a.state.Get()
			if d.status != "" {
				return ""
			}
			if d.title == "" {
				if a.speakers.room.Get().ID != "" {
					return "Select music in the Sonos app."
				}
				return "Open an LRC file or try the preview."
			}
			return d.second
		}).Style(s.Height(18), s.FontSize(14), s.TextColor(colors.LyricsMuted), s.MaxLines(1)).TooltipTruncated()
		ui.Row().Style(row, s.Height(24), s.Padding(8, 0, 0), digits, s.TextColor(colors.LyricsText)).Children(func() {
			ui.Text(func() string { return clock(a.state.Get().position) })
			ui.ProgressBar(func() float64 {
				d := a.state.Get()
				if d.duration <= 0 {
					return 0
				}
				return float64(d.position) / float64(d.duration)
			}).Style(s.Grow(1), s.Height(3), s.Radius(2), s.Background(colors.ProgressTrack), s.TextColor(colors.LyricsAccent))
			ui.Text(func() string { return clock(a.state.Get().duration) })
		})
	})
}
