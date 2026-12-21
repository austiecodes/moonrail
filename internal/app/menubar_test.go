package app

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/austiecodes/moonrail/internal/lyrics"
)

func TestMenuWidth(t *testing.T) {
	a := testApp(t)
	mygo.RunOnMain(func() {
		a.desktop.Set(false)
		a.demo()
		tt := ui.NewTester(a.controls, panelWidth, panelHeight)
		defer tt.Close()
		if err := tt.Click("Menu bar lyrics width"); err != nil {
			t.Error(err)
			return
		}
		for _, tc := range []struct {
			key  ui.Key
			want int
		}{{ui.KeyHome, 100}, {ui.KeyEnd, 300}, {ui.KeyLeft, 299}} {
			tt.Key(0, tc.key)
			tt.Frame()
			img := a.menu.visible
			if int(a.menuWidth.Peek()) != tc.want || img == nil || img.Rect.Dx() != (tc.want+menuLeading)*menuScale {
				t.Errorf("slider width %v, rendered width %d, want %d", a.menuWidth.Peek(), a.menu.width, tc.want)
			}
		}
	})
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		if readPreferences(a.settingsPath).MenuBarWidth == 299 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("last slider position was not saved")
}

func TestMenuWidthPreferences(t *testing.T) {
	for _, tc := range []struct {
		settings string
		want     float64
	}{{"{}", defaultMenuWidth}, {`{"MenuBarWidth":90}`, 100}, {`{"MenuBarWidth":305}`, 300}, {`{"MenuBarWidth":174}`, 174}} {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name, "settings.json"), []byte(tc.settings), 0600); err != nil {
			t.Fatal(err)
		}
		if got := newApp(dir, dir, "").menuWidth.Peek(); got != tc.want {
			t.Errorf("settings %s: got %v, want %v", tc.settings, got, tc.want)
		}
	}
}

func TestMenuFrameDeadlines(t *testing.T) {
	if menuScrollFrame != time.Second/60 {
		t.Fatalf("frame interval %v", menuScrollFrame)
	}
	const hold = 700 * time.Millisecond
	const length = 4 * time.Second
	for _, overflow := range []int{1, 520} {
		for _, late := range []time.Duration{0, time.Millisecond, 12 * time.Millisecond} {
			elapsed := hold + 3*menuScrollFrame + late
			_, wait := scrollOffset(overflow, elapsed, length)
			if elapsed+wait != hold+4*menuScrollFrame {
				t.Errorf("missed frame deadline after %v: wait %v", elapsed, wait)
			}
		}
		_, wait := scrollOffset(overflow, length-hold-time.Millisecond, length)
		if wait != time.Millisecond {
			t.Errorf("missed end of motion: %v", wait)
		}
	}
	a := testApp(t)
	mygo.RunOnMain(func() {
		d := frame{display: display{line: lyrics.Line{Text: "A long lyric that cannot fit the smallest width"}, playing: true}, elapsed: time.Second, length: length}
		if wait := a.menu.update(a.tray, d, true, minMenuWidth); wait <= 0 || wait > menuScrollFrame {
			t.Errorf("long line wait %v", wait)
		}
		d.playing = false
		if wait := a.menu.update(a.tray, d, true, minMenuWidth); wait != 0 {
			t.Errorf("paused line wait %v", wait)
		}
		d.playing = true
		d.line.Text = "Short"
		if wait := a.menu.update(a.tray, d, true, maxMenuWidth); wait != 0 {
			t.Errorf("short line wait %v", wait)
		}
	})
}

func TestMenuLogoStaysFixed(t *testing.T) {
	mygo.RunOnMain(func() {
		m := menuLyrics{width: defaultMenuWidth, strip: renderStrip("The river bends beneath the tracks, and morning finds us on the coast", nil, defaultMenuWidth)}
		before := bytes.Clone(m.viewport(0).Pix)
		end := m.viewport(float64(m.strip.Rect.Dx() - defaultMenuWidth*menuScale))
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
		check("lyrics", defaultMenuWidth+menuLeading)
		a.menuBar.Set(false)
		a.refresh()
		check("disabled", menuHeight)
		a.menuBar.Set(true)
		a.refresh()
		check("enabled", defaultMenuWidth+menuLeading)
		a.menu.update(a.tray, frame{display: display{title: "Night train"}}, true, defaultMenuWidth)
		check("title", defaultMenuWidth+menuLeading)
		a.menu.update(a.tray, frame{}, true, defaultMenuWidth)
		check("idle", menuHeight)
	})
}
