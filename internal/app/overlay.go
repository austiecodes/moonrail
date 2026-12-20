package app

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	minFont         = 18
	maxFont         = 38
	overlayHeight   = 172
	overlayIdle     = 30 * time.Second
	overlayMaxWidth = 880
	overlayInset    = 32
)

func overlayBounds(area mygo.Rectangle) mygo.Rectangle {
	width := max(1, min(overlayMaxWidth, area.Width-overlayInset))
	height := min(overlayHeight, area.Height)
	return mygo.Rectangle{
		X: area.X + (area.Width-width)/2, Y: area.Y + max(0, area.Height-height-overlayInset),
		Width: width, Height: height,
	}
}

func (a *app) resetPosition() {
	area := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
	r := overlayBounds(area)
	if a.overlay != nil {
		a.overlay.SetBounds(r)
		r = a.overlay.Bounds()
	}
	a.rememberPosition(r)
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
func (a *app) createOverlay() {
	r := a.preferredBounds()
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: name, Width: r.Width, Height: r.Height, Position: &mygo.Point{X: r.X, Y: r.Y},
		Panel: true, Hidden: true, Frameless: true, Transparent: true, DisableResize: true,
		DisableShadow: true, DisableFocus: true, IgnoreMouseEvents: a.clickThrough.Peek(),
		Content: ui.View(a.caption),
	})
	a.overlay = w
	w.OnMove(func() { a.rememberPosition(w.Bounds()) })
	stopDisplays := mygo.Screen.OnDisplaysChanged(func() {
		w.SetBounds(a.preferredBounds())
	})
	w.OnClosed(func() {
		stopDisplays()
		a.overlay = nil
		a.overlayHiddenAt = time.Time{}
	})
}

func (a *app) caption() {
	ui.Current().Root().Style(s.Background(s.Transparent))
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.End)).Children(func() {
		ui.Row().DragWindow().OnWindowDoubleClick(a.resetPosition).Style(
			s.MaxWidth(s.Fill), s.Align(s.Center), s.Gap(16), s.Padding(14, 20),
			s.Background(colors.Overlay), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(colors.OverlayBorder),
		).Children(func() {
			ui.Image(logo).Style(s.Size(22), s.NoShrink(true))
			ui.Column().Style(s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(func() string { return a.state.Get().line.Text }).Style(s.MaxLines(2),
					s.TextColor(colors.LyricsText), s.Dynamic(func() s.Attr { return s.FontSize(float32(a.fontSize.Get())) }), s.FontWeight(s.Semibold))
				ui.Show(func() bool { return a.secondLine.Get() && a.state.Get().second != "" }, func() {
					ui.Text(func() string { return a.state.Get().second }).Style(s.MaxLines(1), s.Dynamic(func() s.Attr {
						color := colors.LyricsMuted
						if a.state.Get().line.Translation != "" {
							color = colors.LyricsAccent
						}
						return s.Of(s.TextColor(color), s.FontSize(float32(a.fontSize.Get())*0.64))
					}))
				})
			})
		})
	})
}
