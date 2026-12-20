package player

import (
	"errors"
	"time"
)

var errUnknownCommand = errors.New("unknown player command")

func Close() { closeNetEase() }

type Track struct {
	Title, Artist, Album string
	Duration             time.Duration
}

type Playback struct {
	Track
	Player   string
	Playing  bool
	Position time.Duration
	Sampled  time.Time
}

func (p Playback) At(now time.Time) time.Duration {
	pos := p.Position
	if p.Playing {
		pos += now.Sub(p.Sampled)
	}
	if p.Duration > 0 {
		pos = min(pos, p.Duration)
	}
	return max(0, pos)
}
