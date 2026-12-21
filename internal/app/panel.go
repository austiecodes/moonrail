package app

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	panelWidth  = 400
	panelHeight = 672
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
		ui.Segmented(tab, "Display", "Full lyrics", "Sonos").FillEqually().Label("View").Style(s.Background(s.Palette.Surface), s.BorderWidth(0), s.Radius(9), s.Padding(3))
		ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return tab.Get() == 0 }, a.settings)
			ui.Show(func() bool { return tab.Get() == 1 }, a.fullLyrics)
			ui.Show(func() bool { return tab.Get() == 2 }, a.sonosPanel)
		})
		rule()
		a.footer()
	})
}
