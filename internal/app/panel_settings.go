package app

import (
	"fmt"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) settings() {
	a.timing()
	ui.Spacer()
	rule()
	ui.Spacer()
	setting("menubar.rectangle", "Menu bar lyrics", a.menuBar, a.save)
	ui.Row().Style(row, s.Height(28), s.Padding(0, 0, 0, 24)).Children(func() {
		ui.Text("Lyrics width").Style(s.FontSize(13))
		ui.StepSlider(a.menuWidth, minMenuWidth, maxMenuWidth, 1).Label("Menu bar lyrics width").
			Disabled(func() bool { return !a.menuBar.Get() }).Style(s.Grow(1)).
			OnChange(func() {
				a.refresh()
				a.scheduleSave()
			})
		ui.Text(func() string { return fmt.Sprintf("%.0f pt", a.menuWidth.Get()) }).Style(digits, s.Width(48), s.TextAlign(s.End))
	})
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
