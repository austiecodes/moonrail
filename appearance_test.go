package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/austiecodes/moonrail/internal/player"
)

func TestPanelLayout(t *testing.T) {
	a := testApp(t)
	mygo.RunOnMain(func() {
		a.demo()
		d := a.state.Peek()
		d.preview = false
		d.title = strings.Repeat("Night train ", 8)
		d.artist = name
		d.player = "Music"
		d.line.Text = strings.Repeat("The last train leaves the city ", 4)
		a.state.Set(d)
		a.preview = false
		a.track.Player = "Music"
		a.commands = make(chan command, 1)
		for _, width := range []float32{352, panelWidth} {
			for _, dark := range []bool{false, true} {
				tt := ui.NewTester(a.controls, width, panelHeight)
				tt.SetDark(dark)
				for _, label := range []string{"Previous track", "Pause", "Next track", "Timing", "Menu bar lyrics", "Larger text", "Search LRCLIB online", "Open LRC…", "Reload", "Preview", "Quit"} {
					r, ok := tt.Find(label)
					if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > width || r.Y+r.H > panelHeight {
						t.Errorf("width %.0f, dark %t: %q has bounds %v", width, dark, label, r)
					}
				}
				if err := tt.Click("Pause"); err != nil {
					t.Error(err)
				}
				select {
				case c := <-a.commands:
					if c.action != player.PlayPause || c.player != "Music" {
						t.Errorf("unexpected command %+v", c)
					}
				default:
					t.Error("pause did not reach the player")
				}
				if err := tt.Click("Full lyrics"); err != nil {
					t.Error(err)
				}
				if _, ok := tt.Find(clock(a.doc.Lines[2].At)); !ok {
					t.Error("missing line timestamp")
				}
				tt.Close()
			}
		}
	})
}

func TestMenuWaveformStaysFixed(t *testing.T) {
	mygo.RunOnMain(func() {
		m := menuLyrics{strip: renderStrip("The river bends beneath the tracks, and morning finds us on the coast")}
		before := bytes.Clone(m.viewport(0).Pix)
		end := m.viewport(m.strip.Rect.Dx() - menuWidth*menuScale)
		if bytes.Equal(before, end.Pix) {
			t.Error("the long line did not move")
		}
		for y := range end.Rect.Dy() {
			i := y * end.Stride
			j := i + menuLeading*menuScale*4
			if !bytes.Equal(before[i:j], end.Pix[i:j]) {
				t.Fatal("waveform moved with the lyric")
			}
		}
	})
}
