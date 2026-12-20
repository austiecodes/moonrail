package mediaremote

import (
	"context"
	"io"
	"time"
)

type Command string

const (
	Previous  Command = "previous"
	PlayPause Command = "playPause"
	Next      Command = "next"
	Seek      Command = "seek"
)

type Playback struct {
	Title    string
	Artist   string
	Album    string
	Duration time.Duration
	Position time.Duration
	Sampled  time.Time
	Playing  bool
}

// Player reads and controls NetEase Cloud Music through MediaRemote.
//
//mygo:native
type Player interface {
	io.Closer
	Current(ctx context.Context) (Playback, error)
	Control(command Command, position time.Duration) error
}
