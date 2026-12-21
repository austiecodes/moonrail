package app

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/austiecodes/moonrail/internal/lyrics"
	"github.com/austiecodes/moonrail/internal/player"
	"github.com/austiecodes/moonrail/internal/sonos"
)

type roomStub struct {
	rooms    []sonos.Room
	commands chan command
}

func (c *roomStub) Find(context.Context, string) ([]sonos.Room, error) {
	return c.rooms, nil
}

func (c *roomStub) Refresh(_ context.Context, r sonos.Room) (sonos.Room, error) {
	return r, nil
}

func (c *roomStub) Current(_ context.Context, r sonos.Room) (sonos.State, error) {
	return sonos.State{Playback: player.Playback{
		Player:   "Sonos · " + r.Name,
		Track:    player.Track{Title: "Sample", Duration: 180 * time.Second},
		Position: 30 * time.Second, Playing: true, Sampled: time.Now(),
	}, Volume: 26, CanMute: true}, nil
}

func (c *roomStub) Control(_ context.Context, r sonos.Room, action player.Command, pos time.Duration) error {
	c.commands <- command{playerName: r.Name, action: action, position: pos}
	return nil
}

func (c *roomStub) SetVolume(_ context.Context, r sonos.Room, value int) error {
	c.commands <- command{playerName: r.Name, volume: &value}
	return nil
}

func (c *roomStub) SetMute(_ context.Context, r sonos.Room, value bool) error {
	c.commands <- command{playerName: r.Name, mute: &value}
	return nil
}

type lyricsRoom struct {
	roomStub
	track    player.Playback
	missNext bool
}

func TestSonosClock(t *testing.T) {
	previous := player.Playback{
		Player: "Sonos · Office", Track: player.Track{Title: "First"},
		Playing: true, Position: 20 * time.Second, Sampled: time.Now(),
	}
	current := previous
	current.Sampled = previous.Sampled.Add(1450 * time.Millisecond)
	current.Position = 21 * time.Second
	if got := syncSonosPosition(previous, current).Position; got != 21450*time.Millisecond {
		t.Fatalf("lost the fraction of a second: %s", got)
	}
	for _, change := range []func(*player.Playback){
		func(p *player.Playback) { p.Playing = false },
		func(p *player.Playback) { p.Position = 4 * time.Second },
		func(p *player.Playback) { p.Position += 75 * time.Millisecond },
		func(p *player.Playback) { p.Title = "Second" },
		func(p *player.Playback) { p.Player = "Sonos · Kitchen" },
	} {
		p := current
		change(&p)
		if got := syncSonosPosition(previous, p); got != p {
			t.Errorf("overrode speaker position %v with %v", p, got)
		}
	}
}

func (c *lyricsRoom) Current(_ context.Context, _ sonos.Room) (sonos.State, error) {
	if c.missNext {
		c.missNext = false
		return sonos.State{}, errors.New("Temporary read failure")
	}
	p := c.track
	p.Sampled = time.Now()
	p.Position = c.track.At(p.Sampled).Truncate(time.Second)
	return sonos.State{Playback: p}, nil
}

func (c *lyricsRoom) Control(_ context.Context, _ sonos.Room, action player.Command, pos time.Duration) error {
	now := time.Now()
	c.track.Position = c.track.At(now)
	c.track.Sampled = now
	switch action {
	case player.PlayPause:
		c.track.Playing = !c.track.Playing
	case player.Seek:
		c.track.Position = pos
		c.missNext = true
	case player.Next:
		c.track.Title = "Second"
		c.track.Position = 0
	}
	return nil
}

func TestSonosLyrics(t *testing.T) {
	a := testApp(t)
	dir := t.TempDir()
	for title, lines := range map[string]string{
		"First":  "[00:00]Intro\n[00:00.30]First line\n[00:00.30][tr:en]Translated line\n[00:24]Chorus",
		"Second": "[00:00]New track",
	} {
		if err := os.WriteFile(filepath.Join(dir, title+" - Singer.lrcx"), []byte(lines), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var tt *ui.Tester
	mygo.RunOnMain(func() {
		a.library = lyrics.NewLibrary(dir)
		a.online.Set(false)
		a.speakers.client = &lyricsRoom{track: player.Playback{
			Player: "Sonos · Office", Track: player.Track{Title: "First", Artist: "Singer", Duration: time.Minute},
			Sampled: time.Now(), Playing: true,
		}}
		tt = ui.NewTester(a.controls, panelWidth, panelHeight)
		a.selectRoom(sonos.Room{ID: "RINCON_OFFICE", Name: "Office"})
	})
	defer mygo.RunOnMain(tt.Close)
	check := func(line string, playing bool) {
		t.Helper()
		var d display
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
			var matched bool
			mygo.RunOnMain(func() {
				tt.Frame()
				d = a.state.Peek()
				visible := a.overlay != nil && a.overlay.IsVisible()
				matched = d.playing == playing && visible == playing && d.line.Text == line && a.menu.text == line
			})
			if matched {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("expected %q playing=%t, got %+v", line, playing, d)
	}
	click := func(text string) {
		t.Helper()
		mygo.RunOnMain(func() {
			if err := tt.Click(text); err != nil {
				t.Error(err)
			}
		})
	}
	check("First line", true)
	click("Full lyrics")
	mygo.RunOnMain(func() {
		a.offset = step
		if got := a.state.Peek().second; got != "Translated line" {
			t.Errorf("translation = %q", got)
		}
		r, ok := tt.Find("Chorus")
		if !ok {
			t.Error("missing chorus")
			return
		}
		tt.ClickAt(r.Center())
		tt.PressButton(r.Center(), 0, 2)
		tt.ReleaseButton(r.Center(), 0)
	})
	check("Chorus", true)
	mygo.RunOnMain(func() {
		if a.offset != step {
			t.Error("a temporary status failure reset the lyrics timing")
		}
	})
	click("Pause")
	check("Chorus", false)
	click("Play")
	check("Chorus", true)
	click("Next track")
	check("New track", true)
	mygo.RunOnMain(func() {
		if _, ok := tt.Find("Chorus"); ok {
			t.Error("previous track is still visible")
		}
	})
}

func TestSonosPanel(t *testing.T) {
	a := testApp(t)
	client := &roomStub{commands: make(chan command, 8), rooms: []sonos.Room{
		{ID: "RINCON_A", Name: "Kitchen", Address: netip.MustParseAddr("192.168.1.8"), GroupSize: 2},
		{ID: "RINCON_B", Name: "Office", Address: netip.MustParseAddr("192.168.1.9"), GroupSize: 2},
	}}
	var tt *ui.Tester
	mygo.RunOnMain(func() {
		a.speakers.client = client
		a.online.Set(false)
		a.refresh()
		tt = ui.NewTester(a.controls, panelWidth, panelHeight)
	})
	defer mygo.RunOnMain(tt.Close)
	click := func(label string) {
		t.Helper()
		var err error
		mygo.RunOnMain(func() { err = tt.Click(label); tt.Frame() })
		if err != nil {
			t.Fatal(err)
		}
	}
	wait := func(fn func() bool) {
		t.Helper()
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
			var done bool
			mygo.RunOnMain(func() { tt.Frame(); done = fn() })
			if done {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("timed out waiting for speaker state")
	}
	commandFor := func(room string) command {
		t.Helper()
		select {
		case got := <-client.commands:
			if got.playerName != room {
				t.Fatalf("unexpected room %q", got.playerName)
			}
			return got
		case <-time.After(2 * time.Second):
			t.Fatal("missing speaker command")
		}
		return command{}
	}
	click("Sonos")
	click("Find rooms")
	wait(func() bool { return len(a.speakers.rooms.Peek()) == 2 })
	click("Kitchen")
	wait(func() bool { return a.speakers.ready.Peek() && a.track.Title == "Sample" })
	mygo.RunOnMain(func() {
		for _, label := range []string{"This Mac", "Office", "Mute room", "Room volume", "Forward 15 seconds", "Pause", "Quit"} {
			r, ok := tt.Find(label)
			if !ok || r.W <= 0 || r.H <= 0 || r.Y < 0 || r.Y+r.H > panelHeight {
				t.Errorf("%q bounds = %+v", label, r)
			}
		}
	})
	click("Pause")
	if c := commandFor("Kitchen"); c.action != player.PlayPause {
		t.Errorf("pause: %+v", c)
	}
	click("Forward 15 seconds")
	if c := commandFor("Kitchen"); c.action != player.Seek || c.position < 45*time.Second || c.position >= 48*time.Second {
		t.Errorf("seek: %+v", c)
	}
	click("Mute room")
	if c := commandFor("Kitchen"); c.mute == nil || !*c.mute {
		t.Errorf("mute: %+v", c)
	}
	click("Room volume")
	if c := commandFor("Kitchen"); c.volume == nil || *c.volume < 45 || *c.volume > 55 {
		t.Errorf("volume: %+v", c)
	}
	mygo.RunOnMain(func() {
		a.speakers.volume.Set(33)
		a.changeVolume()
	})
	click("Office")
	wait(func() bool { return a.track.Player == "Sonos · Office" })
	click("Next track")
	if c := commandFor("Office"); c.action != player.Next {
		t.Errorf("next: %+v", c)
	}
	select {
	case c := <-client.commands:
		t.Fatalf("old command reached speaker: %+v", c)
	case <-time.After(200 * time.Millisecond):
	}
	click("Preview")
	mygo.RunOnMain(func() {
		if !a.preview || a.speakers.ready.Peek() {
			t.Error("speaker controls still active in preview")
		}
	})
}
