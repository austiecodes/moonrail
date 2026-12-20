package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/austiecodes/moonrail/internal/lyrics"
	"github.com/austiecodes/moonrail/internal/player"
)

const (
	panelWidth  = 400
	panelHeight = 648
	step        = 100 * time.Millisecond
)

func (a *app) togglePanel() {
	if a.panel != nil {
		a.panel.Close()
		return
	}
	a.showPanel()
}

func (a *app) showPanel() {
	if a.panel != nil {
		return
	}
	a.panel = mygo.NewFlyout(mygo.FlyoutOptions{
		Tray: a.tray, Placement: mygo.PlacementBottom, Gap: 4,
		Focusable: true, Shadow: true, CornerRadius: 14,
		Width: panelWidth, Height: panelHeight, Content: ui.View(a.controls),
	})
	a.panel.OnClosed(func() { a.panel = nil })
}

func (a *app) controls() {
	tab := ui.NewSignal(0)
	ctx := ui.Current()
	ctx.SetThemes(colors.Light, colors.Dark)
	ctx.Root().Style(s.Background(s.Palette.Background), s.TextColor(s.Palette.Text))
	ui.Shortcut(ui.Cmd, ui.KeyQ, mygo.App.Quit)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		a.header()
		a.nowPlaying()
		ui.Segmented(tab, "Display", "Full lyrics").FillEqually().Label("View").Style(s.Background(s.Palette.Surface), s.BorderWidth(0), s.Radius(9), s.Padding(3))
		ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return tab.Get() == 0 }, a.settings, a.fullLyrics)
		})
		rule()
		a.footer()
	})
}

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
			return !d.preview && d.title != ""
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

func (a *app) settings() {
	a.timing()
	ui.Spacer()
	rule()
	ui.Spacer()
	setting("menubar.rectangle", "Menu bar lyrics", a.menuBar, a.save)
	setting("dock.rectangle", "Show in Dock", a.showInDock, func() {
		a.applyDock()
		a.writeSettings()
	})
	setting("rectangle.on.rectangle", "Floating lyrics", a.desktop, a.save)
	setting("text.alignleft", "Translation or next line", a.secondLine, a.save)
	setting("cursorarrow", "Click through floating lyrics", a.clickThrough, func() {
		if a.overlay != nil {
			a.overlay.SetIgnoreMouseEvents(a.clickThrough.Peek())
		}
		a.save()
	})
	a.textSize()
	ui.Spacer()
	rule()
	ui.Spacer()
	setting("globe", "Search LRCLIB online", a.online, func() {
		if !a.manual {
			a.lookup()
		}
		a.save()
	})
	ui.Text("Sends track details only if local lyrics are missing.").Style(muted, s.Padding(0, 0, 0, 24))
}

func label(icon, title string) {
	symbolIcon(icon).Size(16).Color(s.Palette.TextMuted)
	ui.Text(title).Style(s.Grow(1), s.FontSize(14))
}

func setting(icon, title string, value *ui.Signal[bool], changed func()) {
	ui.Row().Style(row, s.Height(32)).Children(func() {
		label(icon, title)
		ui.Switch(value, "").Label(title).OnChange(changed)
	})
}

func stepper(content func()) {
	ui.Row().Style(s.Align(s.Center), s.Background(s.Palette.Surface), s.Radius(8)).Children(content)
}

func (a *app) timing() {
	unavailable := func() bool { return a.state.Get().source == "" }
	ui.Row().Style(row, s.Height(32)).Children(func() {
		label("timer", "Timing")
		stepper(func() {
			quietButton("Earlier", func() { a.offset += step; a.refresh() }).Disabled(unavailable).Children(func() { ui.Text("Earlier") })
			quietButton("Reset timing", func() { a.offset = 0; a.refresh() }).Disabled(unavailable).Tooltip("Reset timing").Style(s.Width(72), s.TextColor(colors.Action)).Children(func() {
				ui.Text(func() string { return fmt.Sprintf("%+.1f s", a.state.Get().offset.Seconds()) }).Style(digits)
			})
			quietButton("Later", func() { a.offset -= step; a.refresh() }).Disabled(unavailable).Children(func() { ui.Text("Later") })
		})
	})
}

func (a *app) textSize() {
	ui.Row().Style(row, s.Height(36)).Children(func() {
		label("textformat.size", "Text size")
		quietButton("Recenter", a.resetPosition).Tooltip("Reset the floating window position").Style(s.TextColor(colors.Action)).Children(func() { ui.Text("Recenter") })
		stepper(func() {
			quietButton("Smaller text", func() { a.fontSize.Set(max(minFont, a.fontSize.Peek()-2)); a.save() }).
				Disabled(func() bool { return a.fontSize.Get() <= minFont }).Style(s.Width(32)).Children(func() { symbolIcon("minus").Size(12) })
			ui.Text(func() string { return fmt.Sprintf("%d pt", a.fontSize.Get()) }).Style(digits, s.Width(44), s.TextAlign(s.Center))
			quietButton("Larger text", func() { a.fontSize.Set(min(maxFont, a.fontSize.Peek()+2)); a.save() }).
				Disabled(func() bool { return a.fontSize.Get() >= maxFont }).Style(s.Width(32)).Children(func() { symbolIcon("plus").Size(12) })
		})
	})
}

func (a *app) footer() {
	action := func(icon, title string, fn func()) ui.Element {
		return quietButton(title, fn).Style(s.Padding(0, 6)).Children(func() {
			symbolIcon(icon).Size(14).Color(s.Palette.TextMuted)
			ui.Text(title)
		})
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
		action("folder", "Open LRC…", a.choose)
		ui.Show(func() bool { return a.state.Get().preview }, func() {
			action("stop.circle", "End preview", a.followPlayer)
		}, func() {
			action("arrow.clockwise", "Reload", func() { a.lookup(); a.refresh() }).Disabled(func() bool { return a.state.Get().title == "" })
			action("play.circle", "Preview", a.demo)
		})
		ui.Spacer()
		quietButton("Quit", mygo.App.Quit).Tooltip("Quit " + name).Style(s.Width(32)).Children(func() { symbolIcon("power").Color(s.Palette.TextMuted).Size(16) })
	})
}

func (a *app) fullLyrics() {
	ui.Show(func() bool { return a.state.Get().source != "" }, func() {
		items := func() []lyrics.Line {
			a.state.Get()
			return a.doc.Lines
		}
		active := ui.NewMemo(func() int { return a.state.Get().index })
		list := ui.List(items, func(l lyrics.Line) time.Duration { return l.At }, func(line lyrics.Line, r ui.ListRow) {
			ui.Row().Style(row, s.Padding(10, 8), s.Radius(9), s.Dynamic(func() s.Attr {
				if r.Index() == active.Get() {
					return s.Of(s.TextColor(colors.Action), s.Background(colors.CurrentLine), s.FontWeight(s.Semibold))
				}
				return s.TextColor(s.Palette.TextMuted)
			})).Children(func() {
				ui.Text(clock(line.At)).Style(digits, s.Width(38))
				ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(4)).Children(func() {
					if line.Text == "" {
						ui.Icon(logoTemplate).Style(s.Size(18), s.AlignSelf(s.Start))
					} else {
						ui.Text(line.Text).Style(s.FontSize(17))
					}
					if line.Translation != "" {
						ui.Text(line.Translation).Style(muted, s.FontWeight(s.Regular))
					}
				})
			})
		}).Select(ui.NewSignal(time.Duration(-1))).Style(s.Grow(1), s.MinHeight(0)).OnActivate(a.seek)
		ui.Watch(active.Get, func(index, previous int) {
			list.ScrollTo(max(0, index), s.Center, ui.Animation{Duration: 150 * time.Millisecond})
		})
		ui.Text("Double-click a line to jump to it.").Style(muted, s.TextAlign(s.Center), s.Padding(8, 0, 0))
	}, func() {
		ui.Spacer()
		ui.Text(func() string { return a.state.Get().message() }).Style(muted, s.TextAlign(s.Center))
		ui.Spacer()
	})
}
