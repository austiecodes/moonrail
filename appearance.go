package main

import (
	_ "embed"

	"github.com/egoist/mygo/plugins/sfsymbols"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/night-train.svg
var nightTrainSVG []byte

var (
	nightTrain = ui.MustParseSVG(nightTrainSVG)
	ink        = s.LightDark(s.Hex("#192329"), s.Hex("#f4f7f8"))
	secondary  = s.LightDark(s.Hex("#53636b"), s.Hex("#b5c0c8"))
	accent     = s.LightDark(s.Hex("#056e65"), s.Hex("#84e6ce"))
	mint       = s.Hex("#92efd6")
	paper      = s.LightDark(s.Hex("#f8fafb"), s.Hex("#191e23"))
	inset      = s.LightDark(s.Hex("#e9eef0"), s.Hex("#292f36"))
	hairline   = s.LightDark(s.Hex("#dbe2e6"), s.Hex("#363e45"))
	muted      = s.Of(s.FontSize(12), s.TextColor(secondary))
	digits     = s.Of(s.FontFeatures("tnum"), s.FontSize(12), s.FontWeight(s.Medium))
	row        = s.Of(s.Align(s.Center), s.Gap(8))
)

func symbolIcon(name string) sfsymbols.SymbolElement {
	return ui.Untrack(func() sfsymbols.SymbolElement { return sfsymbols.Symbol(name) })
}

func record(p *ui.Painter, r ui.Rect) {
	p.Fill(r, s.Hex("#101820"), r.W/2)
	x, y := r.X+r.W/2, r.Y+r.H/2
	for radius := float32(12); radius < r.W/2; radius += 2 {
		var groove ui.Path
		p.StrokePath(groove.Circle(x, y, radius), 0.6, s.Hex("#34424b"))
	}
	for _, sign := range []float32{1, -1} {
		var shine ui.Path
		shine.MoveTo(x, y).LineTo(x+sign*4, y+sign*20).LineTo(x+sign*15, y+sign*14).Close()
		p.FillPath(&shine, s.RGBA(220, 244, 255, 0.18))
	}
	p.Fill(ui.Rect{X: x - 9, Y: y - 9, W: 18, H: 18}, mint, 9)
	p.Fill(ui.Rect{X: x - 2, Y: y - 2, W: 4, H: 4}, s.Hex("#101820"), 2)
}

func waveform(p *ui.Painter, r ui.Rect, color s.Color) {
	for i, h := range []float32{0.4, 0.82, 1, 0.58, 0.32} {
		height := h * r.H
		p.Fill(ui.Rect{X: r.X + float32(i)*r.W/5, Y: r.Y + (r.H-height)/2, W: r.W / 9, H: height}, color, 1)
	}
}

func rule() {
	ui.Box().Style(s.Height(1), s.Background(hairline), s.NoShrink(true))
}

func quietButton(label string, action func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(action).Style(s.Height(30), s.Radius(7),
		s.Padding(0, 8), s.Gap(6), s.TextColor(secondary), s.FontSize(13), s.FontWeight(s.Medium),
		s.Hover(s.Background(inset), s.TextColor(ink)), s.Pressed(s.Background(hairline)))
}
