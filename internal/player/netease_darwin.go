//go:build darwin

package player

import (
	"context"
	"sync"
	"time"

	"github.com/austiecodes/moonrail/internal/player/mediaremote"
)

const netEaseName = "NetEase Music"

var netEaseState struct {
	sync.Mutex
	player mediaremote.Player
}

func netEaseLocked() (mediaremote.Player, error) {
	if netEaseState.player == nil {
		p, err := mediaremote.NewPlayer()
		if err != nil {
			return nil, err
		}
		netEaseState.player = p
	}
	return netEaseState.player, nil
}

func netEaseCurrent() (Playback, error) {
	netEaseState.Lock()
	defer netEaseState.Unlock()
	p, err := netEaseLocked()
	if err != nil {
		return Playback{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	state, err := p.Current(ctx)
	if err != nil {
		return Playback{}, err
	}
	return Playback{
		Track: Track{
			Title:    state.Title,
			Artist:   state.Artist,
			Album:    state.Album,
			Duration: state.Duration,
		},
		Player:   netEaseName,
		Playing:  state.Playing,
		Position: state.Position,
		Sampled:  state.Sampled,
	}, nil
}

func netEaseControl(command Command, position time.Duration) error {
	netEaseState.Lock()
	defer netEaseState.Unlock()
	p, err := netEaseLocked()
	if err != nil {
		return err
	}
	nativeCommand := mediaremote.PlayPause
	switch command {
	case Previous:
		nativeCommand = mediaremote.Previous
	case PlayPause:
		nativeCommand = mediaremote.PlayPause
	case Next:
		nativeCommand = mediaremote.Next
	case Seek:
		nativeCommand = mediaremote.Seek
	default:
		return errUnknownCommand
	}
	return p.Control(nativeCommand, position)
}

func closeNetEase() {
	netEaseState.Lock()
	defer netEaseState.Unlock()
	p := netEaseState.player
	if p != nil {
		_ = p.Close()
	}
	netEaseState.player = nil
}
