package app

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/austiecodes/moonrail/internal/player"
	"github.com/austiecodes/moonrail/internal/sonos"
)

func checkSonos() error {
	client := sonos.NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	rooms, err := client.Find(ctx, "")
	if errors.Is(err, sonos.ErrDiscovery) {
		log.Print("Check Local Network access for Moonrail. Retrying in 15 seconds.")
		time.Sleep(15 * time.Second)
		rooms, err = client.Find(ctx, "")
	}
	if err != nil {
		return err
	}
	log.Printf("Sonos rooms found: %d", len(rooms))
	var failure error
	for i, room := range rooms {
		state, err := client.Current(ctx, room)
		if err != nil {
			log.Printf("Room %d: %v", i+1, err)
			failure = err
			continue
		}
		log.Printf("Room %d: group size %d, playing %t, track %t, volume available %t, mute available %t",
			i+1, room.GroupSize, state.Playback.Playing, state.Playback.Title != "", state.Volume >= 0, state.CanMute)
	}
	return failure
}

type roomClient interface {
	Find(context.Context, string) ([]sonos.Room, error)
	Refresh(context.Context, sonos.Room) (sonos.Room, error)
	Current(context.Context, sonos.Room) (sonos.State, error)
	Control(context.Context, sonos.Room, player.Command, time.Duration) error
	SetVolume(context.Context, sonos.Room, int) error
	SetMute(context.Context, sonos.Room, bool) error
}

type speakers struct {
	client                                    roomClient
	room                                      *ui.Signal[sonos.Room]
	rooms                                     *ui.Signal[[]sonos.Room]
	address, message                          *ui.Signal[string]
	finding, ready, muted, hasVolume, canMute *ui.Signal[bool]
	volume                                    *ui.Signal[float64]
	stopScan                                  context.CancelFunc
	pending                                   *int
}

func newSpeakers() speakers {
	return speakers{
		client:    sonos.NewClient(),
		room:      ui.NewSignal(sonos.Room{}),
		rooms:     ui.NewSignalFunc[[]sonos.Room](nil, nil),
		address:   ui.NewSignal(""),
		message:   ui.NewSignal(""),
		finding:   ui.NewSignal(false),
		ready:     ui.NewSignal(false),
		muted:     ui.NewSignal(false),
		canMute:   ui.NewSignal(false),
		hasVolume: ui.NewSignal(false),
		volume:    ui.NewSignal(0.0),
		stopScan:  func() {},
	}
}

func (s *speakers) find() {
	s.stopScan()
	ctx, cancel := context.WithCancel(context.Background())
	s.stopScan = cancel
	s.finding.Set(true)
	s.message.Set("")
	host := s.address.Peek()
	go func() {
		rooms, err := s.client.Find(ctx, host)
		mygo.RunOnMain(func() {
			if ctx.Err() != nil {
				return
			}
			s.finding.Set(false)
			if err != nil {
				s.message.Set(err.Error())
				return
			}
			s.rooms.Set(rooms)
		})
	}()
}

func (a *app) selectRoom(room sonos.Room) {
	a.speakers.room.Set(room)
	a.speakers.ready.Set(false)
	a.speakers.message.Set("")
	a.followPlayer()
}

func (a *app) changeVolume() {
	s := &a.speakers
	level := int(s.volume.Peek())
	s.pending = &level
	queue := a.commands
	time.AfterFunc(150*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if s.pending != &level || a.commands != queue || !s.ready.Peek() {
				return
			}
			select {
			case queue <- command{volume: &level}:
			default:
				s.pending = nil
			}
		})
	})
}

func (a *app) changeMute() {
	mute := !a.speakers.muted.Peek()
	select {
	case a.commands <- command{mute: &mute}:
	default:
	}
}

func syncSonosPosition(previous, current player.Playback) player.Playback {
	if previous.Playing && current.Playing && previous.Track == current.Track && previous.Player == current.Player {
		estimated := previous.At(current.Sampled)
		if estimated.Truncate(time.Second) == current.Position {
			current.Position = estimated
		}
	}
	return current
}

func (a *app) followRoom(ctx context.Context, room sonos.Room, commands <-chan command) {
	client := a.speakers.client
	var nextRefresh time.Time
	var applied *int
	var previous player.Playback
	var retrying, seeking bool
	for ctx.Err() == nil {
		var state sonos.State
		var err error
		if time.Now().After(nextRefresh) {
			room, err = client.Refresh(ctx, room)
			nextRefresh = time.Now().Add(10 * time.Second)
		}
		if err == nil {
			state, err = client.Current(ctx, room)
		}
		if err != nil && previous.Player != "" && !retrying {
			retrying = true
			nextRefresh = time.Time{}
			select {
			case <-ctx.Done():
				return
			case <-time.After(250 * time.Millisecond):
				continue
			}
		}
		if !seeking && !retrying && err == nil {
			state.Playback = syncSonosPosition(previous, state.Playback)
		}
		previous = state.Playback
		retrying, seeking = false, false
		selected, ack := room, applied
		mygo.RunOnMain(func() {
			if ctx.Err() != nil {
				return
			}
			s := &a.speakers
			s.room.Set(selected)
			s.ready.Set(err == nil)
			s.hasVolume.Set(err == nil && state.Volume >= 0)
			s.canMute.Set(err == nil && state.CanMute)
			s.muted.Set(state.Muted)
			if s.pending == ack || err != nil {
				s.pending = nil
			}
			if s.pending == nil && s.hasVolume.Peek() {
				s.volume.Set(float64(state.Volume))
			}
			a.receive(state.Playback, err)
		})
		delay := time.Second
		if err != nil {
			delay = 4 * time.Second
			nextRefresh = time.Time{}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		case cmd := <-commands:
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				continue
			}
			var failure error
			switch {
			case cmd.volume != nil:
				applied = cmd.volume
				failure = client.SetVolume(ctx, room, *cmd.volume)
			case cmd.mute != nil:
				failure = client.SetMute(ctx, room, *cmd.mute)
			case cmd.playerName == state.Playback.Player:
				failure = client.Control(ctx, room, cmd.action, cmd.position)
				seeking = cmd.action == player.Seek
			}
			if failure != nil {
				nextRefresh = time.Time{}
				mygo.RunOnMain(func() {
					if ctx.Err() == nil {
						showError("Sonos control failed", failure)
					}
				})
			}
		}
	}
}
