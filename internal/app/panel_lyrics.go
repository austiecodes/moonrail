package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/austiecodes/moonrail/internal/lyrics"
)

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
