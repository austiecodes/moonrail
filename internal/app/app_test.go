package app

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/ui"

	"github.com/austiecodes/moonrail/internal/lyrics"
	"github.com/austiecodes/moonrail/internal/player"
)

const previewPath = "../../testdata/preview.lrcx"

func TestMain(m *testing.M) {
	os.Exit(apptest.Run(m))
}

func testApp(t *testing.T) *app {
	t.Helper()
	sample, err := os.ReadFile(previewPath)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a := newApp(dir, dir, string(sample))
	mygo.RunOnMain(a.ready)
	t.Cleanup(func() {
		mygo.RunOnMain(func() {
			a.close()
			if a.overlay != nil {
				a.overlay.Destroy()
			}
		})
	})
	return a
}

func TestPreviewControls(t *testing.T) {
	a := testApp(t)
	apptest.AnswerOpen([]string{previewPath})
	mygo.RunOnMain(func() {
		a.choose()
		if !a.preview || !a.overlay.IsVisible() || a.timer == nil {
			t.Error("preview did not start")
		}
		d, _ := a.frame(a.track.Sampled.Add(3500 * time.Millisecond))
		if d.line.Translation == "" || d.line.Text != "Each window holds a little moon" {
			t.Errorf("preview at 3.5s = %+v", d)
		}
		start, _ := a.frame(a.track.Sampled.Add(a.track.Duration))
		if start.line.Text != a.doc.Lines[0].Text {
			t.Error("preview did not loop")
		}
		tt := ui.NewTester(a.controls, panelWidth, panelHeight)
		defer tt.Close()
		tt.Frame()
		for _, label := range []string{"Earlier", "Earlier", "Later", "Floating lyrics", "Menu bar lyrics"} {
			if err := tt.Click(label); err != nil {
				t.Error(err)
			}
			tt.Frame()
		}
		if a.offset != step || a.overlay != nil || a.menuBar.Peek() {
			t.Errorf("controls did not apply, offset = %v", a.offset)
		}
		if err := tt.Click("Reset timing"); err != nil || a.offset != 0 {
			t.Errorf("reset failed, offset = %v, err = %v", a.offset, err)
		}
		if rect, ok := tt.Find("Quit"); !ok || rect.Y+rect.H > panelHeight-10 {
			t.Errorf("footer outside panel margin, bounds = %v", rect)
		}
	})
	saved := readPreferences(a.settingsPath)
	if saved.Desktop || saved.MenuBar || !saved.Online {
		t.Error("incorrect saved preferences")
	}
}

func TestOverlayLifecycle(t *testing.T) {
	a := testApp(t)
	mygo.RunOnMain(func() {
		a.refresh()
		if a.overlay != nil {
			t.Error("idle startup created a floating window")
		}
		tt := ui.NewTester(a.controls, panelWidth, panelHeight)
		defer tt.Close()
		tt.Frame()
		for _, label := range []string{"Floating lyrics", "Preview", "Click through floating lyrics", "Recenter"} {
			if err := tt.Click(label); err != nil {
				t.Error(err)
			}
			tt.Frame()
		}
		if a.overlay != nil || a.position == nil || a.menu.text == "" {
			t.Error("expected menu bar lyrics and a saved position without a floating window")
			return
		}
		if err := tt.Click("Floating lyrics"); err != nil {
			t.Error(err)
		}
		w := a.overlay
		if w == nil || !w.IsVisible() || !w.IgnoresMouseEvents() || w.Bounds() != a.preferredBounds() {
			t.Error("the floating window did not apply the saved preferences")
			return
		}
		a.track.Playing = false
		a.refresh()
		if a.overlay != w || w.IsVisible() {
			t.Error("pause should hide the floating window")
		}
		a.track.Playing = true
		a.refresh()
		if a.overlay != w || !w.IsVisible() {
			t.Error("resume should reuse the floating window")
		}
		if err := tt.Click("Floating lyrics"); err != nil || !w.IsDestroyed() || a.overlay != nil {
			t.Errorf("disabling floating lyrics did not release the window: %v", err)
		}
	})
}

func TestOverlayIdleTimeout(t *testing.T) {
	a := testApp(t)
	mygo.RunOnMain(func() {
		a.demo()
		w := a.overlay
		d := a.state.Peek()
		now := time.Now()
		paused := d
		paused.playing = false
		a.updateOverlay(paused, now)
		a.updateOverlay(d, now.Add(overlayIdle-time.Second))
		if a.overlay != w || !w.IsVisible() {
			t.Error("a short pause should keep the window")
		}
		gap := d
		gap.line = lyrics.Line{}
		now = now.Add(overlayIdle)
		a.updateOverlay(gap, now)
		a.updateOverlay(gap, now.Add(time.Second))
		if w.IsDestroyed() || w.IsVisible() {
			t.Error("a new gap should start a new idle period")
		}
		a.updateOverlay(gap, now.Add(overlayIdle))
		if a.overlay != nil || !w.IsDestroyed() {
			t.Error("the idle window was not released")
		}
		a.updateOverlay(d, now.Add(overlayIdle+time.Second))
		if a.overlay == nil || !a.overlay.IsVisible() {
			t.Error("the next line did not restore the window")
		}
	})
}

func TestTrackChange(t *testing.T) {
	a := testApp(t)
	doc, err := lyrics.Open(previewPath)
	if err != nil {
		t.Fatal(err)
	}
	sample := player.Playback{
		Player: "Music", Track: player.Track{Title: "Sample", Artist: "Artist"},
		Sampled: time.Now(), Playing: true, Position: 3500 * time.Millisecond,
	}
	mygo.RunOnMain(func() {
		a.online.Set(false)
		a.track = sample
		a.doc = doc
		a.offset = step
		a.refresh()
		if !a.overlay.IsVisible() {
			t.Error("no overlay")
		}
		sample.Playing = false
		a.receive(sample, nil)
		d, next := a.frame(sample.Sampled.Add(time.Minute))
		if a.overlay.IsVisible() || d.line.At != 3500*time.Millisecond || next != 0 {
			t.Errorf("paused at wrong line, got %+v", d)
		}
		sample.Position = 0
		a.receive(sample, nil)
		if a.state.Peek().line.At != 0 {
			t.Error("seek did not update the line")
		}
		ctx, cancel := context.WithCancel(t.Context())
		a.stopLookup = cancel
		sample.Title = "Next"
		a.receive(sample, nil)
		a.finishLookup(ctx, doc, nil)
		if ctx.Err() == nil || a.doc.Source != "" || a.offset != 0 || a.state.Peek().line.Text != "" {
			t.Error("the previous track affected the new track")
		}
	})
}

func TestDisplayPreferencesAndSeek(t *testing.T) {
	a := testApp(t)
	mygo.RunOnMain(func() {
		tt := ui.NewTester(a.controls, panelWidth, panelHeight)
		defer tt.Close()
		tt.Frame()
		click := func(label string) {
			if err := tt.Click(label); err != nil {
				t.Error(err)
			}
			tt.Frame()
		}
		click("Preview")
		if !a.preview || !a.menuBar.Peek() || !a.online.Peek() || !a.overlay.IsVisible() || !a.overlay.IsPanel() {
			t.Error("expected floating lyrics and menu bar on a fresh install")
		}
		if a.state.Peek().second != a.doc.Lines[1].Text || a.menu.text != a.doc.Lines[0].Text {
			t.Errorf("lyrics out of sync: %+v", a.state.Peek())
		}
		click("Click through floating lyrics")
		click("Larger text")
		click("Search LRCLIB online")
		if !a.overlay.IgnoresMouseEvents() || a.fontSize.Peek() != 30 || a.online.Peek() {
			t.Error("changes did not take effect")
		}
		click("Earlier")
		click("Full lyrics")
		r, ok := tt.Find(a.doc.Lines[2].Text)
		if !ok {
			t.Errorf("missing lyrics: %v", tt.Texts())
			return
		}
		tt.ClickAt(r.Center())
		tt.PressButton(r.Center(), 0, 2)
		tt.ReleaseButton(r.Center(), 0)
		if a.state.Peek().index != 2 || a.menu.text != a.doc.Lines[2].Text || a.state.Peek().position != 6*time.Second {
			t.Errorf("seek ignored the timing adjustment: %+v", a.state.Peek())
		}
		click("Display")
		click("Menu bar lyrics")
		if a.menu.strip != nil || !a.overlay.IsVisible() {
			t.Error("menu switch affected floating lyrics")
		}
		click("Menu bar lyrics")
		a.overlay.SetPosition(125, 142)
		a.rememberPosition(a.overlay.Bounds())
		click("Floating lyrics")
		if a.overlay != nil || a.menu.strip == nil {
			t.Error("floating switch affected menu lyrics")
		}
		b := readPreferences(a.settingsPath)
		if b.Position == nil || b.Position.X != 125 || !b.ClickThrough || b.Online || b.FontSize != 30 {
			t.Error("missing saved settings")
		}
		click("Floating lyrics")
		if a.overlay == nil || a.overlay.Bounds().X != 125 || a.overlay.Bounds().Y != 142 {
			t.Error("the floating window did not return to its saved position")
		}
	})
}

func TestDockVisibility(t *testing.T) {
	a := testApp(t)
	mygo.RunOnMain(func() {
		defer mygo.App.SetActivationPolicy(mygo.App.ActivationPolicy())
		a.applyDock()
		if !a.showInDock.Peek() || mygo.App.ActivationPolicy() != mygo.ActivationPolicyRegular {
			t.Error("the Dock icon should be visible by default")
		}
		tt := ui.NewTester(a.controls, panelWidth, panelHeight)
		defer tt.Close()
		for _, want := range []mygo.ActivationPolicy{mygo.ActivationPolicyAccessory, mygo.ActivationPolicyRegular} {
			if err := tt.Click("Show in Dock"); err != nil {
				t.Error(err)
				return
			}
			tt.Frame()
			if got := mygo.App.ActivationPolicy(); got != want {
				t.Errorf("activation policy = %q, want %q", got, want)
			}
			if readPreferences(a.settingsPath).ShowInDock != (want == mygo.ActivationPolicyRegular) {
				t.Error("Dock visibility was not saved")
			}
		}
	})
}

func TestMenuScrolling(t *testing.T) {
	for _, tc := range []struct {
		elapsed time.Duration
		offset  int
		stopped bool
	}{
		{0, 0, false}, {2 * time.Second, 120, false}, {3800 * time.Millisecond, 240, true},
	} {
		got, wait := scrollOffset(240, tc.elapsed, 4*time.Second)
		if int(math.Round(got)) != tc.offset || (wait == 0) != tc.stopped {
			t.Errorf("scroll at %v = %.2f, %v", tc.elapsed, got, wait)
		}
	}
	if time.Second/time.Duration(menuScrollFPS) != menuScrollFrame {
		t.Fatalf("scroll FPS = %d, does not match %v", menuScrollFPS, menuScrollFrame)
	}
	if _, wait := scrollOffset(240, time.Second, 4*time.Second); wait > menuScrollFrame {
		t.Errorf("scroll frame wait = %v, want no more than %v", wait, menuScrollFrame)
	}
	if x, wait := scrollOffset(0, 0, time.Second); x != 0 || wait != 0 {
		t.Fatal("short lines should not scroll")
	}
	mygo.RunOnMain(func() {
		for _, text := range []string{"Sunrise", "日出之前，远处的那一列火车已经开走了"} {
			img := renderStrip(text, nil, defaultMenuWidth)
			if img.Bounds().Dy() != menuHeight*menuScale || img.Bounds().Dx() < defaultMenuWidth*menuScale {
				t.Error(img.Bounds())
			}
			var ink, transparent bool
			for i := 3; i < len(img.Pix); i += 4 {
				ink = ink || img.Pix[i] > 150
				transparent = transparent || img.Pix[i] == 0
			}
			if !ink || !transparent {
				t.Error("expected a visible template with a clear background")
			}
		}
	})
}

func TestPreferencesIgnoreKeyCase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	data := []byte(`{"online":false,"fontSize":32,"position":{"x":20,"y":30}}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	p := readPreferences(path)
	if p.Online || !p.Desktop || p.FontSize != 32 || p.Position == nil || p.Position.X != 20 || p.Position.Y != 30 {
		t.Fatalf("unexpected preferences: %+v", p)
	}
}

func TestMoonrailUpgrade(t *testing.T) {
	config, music := t.TempDir(), t.TempDir()
	legacy := filepath.Join(config, "LyricsX Go", "settings.json")
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const original = `{"Online":false,"FontSize":32,"MenuBar":false}`
	write(legacy, original)
	a := newApp(config, music, "")
	if a.online.Peek() || a.menuBar.Peek() || a.fontSize.Peek() != 32 || !a.showInDock.Peek() {
		t.Fatal("legacy settings were not applied")
	}
	a.fontSize.Set(30)
	a.writeSettings()
	restarted := newApp(config, music, "")
	if restarted.fontSize.Peek() != 30 || restarted.online.Peek() || a.settingsPath != filepath.Join(config, "Moonrail", "settings.json") {
		t.Fatal("Moonrail settings did not take precedence")
	}
	if data, err := os.ReadFile(legacy); err != nil || string(data) != original {
		t.Fatal("legacy settings changed")
	}
	track := player.Track{Title: "Night train", Artist: "Artist"}
	for _, dir := range []string{"LyricsX", "Moonrail"} {
		write(filepath.Join(music, dir, "Night train - Artist.lrc"), "[00:00]"+dir)
		doc, err := a.library.Find(t.Context(), track, false)
		if err != nil || doc.At(0).Text != dir {
			t.Fatalf("expected lyrics from %s, got %q, %v", dir, doc.At(0).Text, err)
		}
	}
}
