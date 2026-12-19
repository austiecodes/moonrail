package theme

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type Palette struct {
	Light, Dark                           *ui.Theme
	Action, CurrentLine                   s.Color
	LyricsText, LyricsMuted, LyricsAccent s.Color
	ProgressTrack, Overlay, OverlayBorder s.Color
}

func Vinyl() Palette {
	ink := s.Hex("#1c1613")
	ivory := s.Hex("#fdfaec")
	peach := s.Hex("#ffab7e")
	accent := s.Hex("#d8491b")

	light := ui.LightTheme().WithAccent(accent)
	light.Background = s.Hex("#fcfaf6")
	light.Text = ink
	light.TextMuted = s.Hex("#655a51")

	dark := ui.DarkTheme().WithAccent(accent)
	dark.Background = s.Hex("#201e1c")
	dark.Text = ivory
	dark.TextMuted = s.Hex("#c9beb4")

	for _, t := range []*ui.Theme{light, dark} {
		t.Surface = t.Background.Mix(t.Text, 0.06)
		t.SurfaceHover = t.Background.Mix(t.Text, 0.1)
		t.SurfacePressed = t.Background.Mix(t.Text, 0.16)
		t.Border = t.Background.Mix(t.Text, 0.15)
		t.InactiveAccent = t.Accent.Mix(t.TextMuted, 0.4)
		t.Scrollbar = t.Text.Alpha(0.35)
	}

	return Palette{
		Light:         light,
		Dark:          dark,
		Action:        s.LightDark(s.Hex("#a53612"), peach),
		CurrentLine:   accent.Alpha(0.12),
		LyricsText:    ivory,
		LyricsMuted:   s.Hex("#d6c6b7"),
		LyricsAccent:  peach,
		ProgressTrack: ivory.Alpha(0.25),
		Overlay:       ink.Alpha(0.91),
		OverlayBorder: ivory.Alpha(0.1),
	}
}
