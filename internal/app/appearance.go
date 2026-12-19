package app

import (
	"github.com/egoist/mygo/plugins/sfsymbols"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/austiecodes/moonrail/assets"
	"github.com/austiecodes/moonrail/internal/theme"
)

var (
	vinyl        = ui.MustParseSVG(assets.VinylSVG)
	logo         = ui.MustParseSVG(assets.LogoSVG)
	logoTemplate = ui.MustParseSVG(assets.LogoTemplateSVG)

	colors = theme.Vinyl()
	muted  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	digits = s.Of(s.FontFeatures("tnum"), s.FontSize(12), s.FontWeight(s.Medium))
	row    = s.Of(s.Align(s.Center), s.Gap(8))
)

func symbolIcon(name string) sfsymbols.SymbolElement {
	return ui.Untrack(func() sfsymbols.SymbolElement { return sfsymbols.Symbol(name) })
}

func rule() {
	ui.Box().Style(s.Height(1), s.Background(s.Palette.Border), s.NoShrink(true))
}

func quietButton(label string, action func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(action).Style(s.Height(30), s.Radius(7),
		s.Padding(0, 8), s.Gap(6), s.TextColor(s.Palette.TextMuted), s.FontSize(13), s.FontWeight(s.Medium),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
}
