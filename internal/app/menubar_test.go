package app

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"testing"

	"github.com/egoist/mygo"
)

func TestMenuLogoStaysFixed(t *testing.T) {
	mygo.RunOnMain(func() {
		m := menuLyrics{strip: renderStrip("The river bends beneath the tracks, and morning finds us on the coast", nil)}
		before := bytes.Clone(m.viewport(0).Pix)
		end := m.viewport(float64(m.strip.Rect.Dx() - menuTextWidth*menuScale))
		if bytes.Equal(before, end.Pix) {
			t.Error("the long line did not move")
		}
		for y := range end.Rect.Dy() {
			i := y * end.Stride
			j := i + menuLeading*menuScale*4
			if !bytes.Equal(before[i:j], end.Pix[i:j]) {
				t.Error("logo moved with the lyric")
				return
			}
		}
		half := m.viewport(0.5)
		if bytes.Equal(before, half.Pix) {
			t.Error("fractional scrolling did not change the lyric bitmap")
		}
		for y := range half.Rect.Dy() {
			i := y * half.Stride
			j := i + menuLeading*menuScale*4
			if !bytes.Equal(before[i:j], half.Pix[i:j]) {
				t.Error("logo moved during fractional scrolling")
				return
			}
		}
	})
}

func TestMenuLogoAcrossStates(t *testing.T) {
	a := testApp(t)
	mygo.RunOnMain(func() {
		got := image.NewRGBA(menuLogo.Bounds())
		if bytes.Equal(got.Pix, menuLogo.Pix) {
			t.Error("empty menu logo")
			return
		}
		check := func(state string, width int) {
			t.Helper()
			img, err := png.Decode(bytes.NewReader(a.menu.buffer.Bytes()))
			if err != nil {
				t.Errorf("%s: %v", state, err)
				return
			}
			if img.Bounds().Dx() != width*menuScale || img.Bounds().Dy() != menuHeight*menuScale {
				t.Errorf("%s: unexpected bounds %v", state, img.Bounds())
				return
			}
			draw.Draw(got, got.Bounds(), img, image.Point{}, draw.Src)
			if !bytes.Equal(got.Pix, menuLogo.Pix) {
				t.Errorf("%s: logo changed", state)
			}
		}
		check("startup", menuHeight)
		a.demo()
		check("lyrics", menuWidth)
		a.menuBar.Set(false)
		a.refresh()
		check("disabled", menuHeight)
		a.menuBar.Set(true)
		a.refresh()
		check("enabled", menuWidth)
		a.menu.update(a.tray, frame{display: display{title: "Night train"}}, true)
		check("title", menuWidth)
		a.menu.update(a.tray, frame{}, true)
		check("idle", menuHeight)
	})
}
