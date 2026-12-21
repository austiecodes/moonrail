package sonos

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/austiecodes/moonrail/internal/player"
)

const master = "<Channel>Master</Channel>"

type State struct {
	Playback player.Playback
	Volume   int
	Muted    bool
	CanMute  bool
}

func (c *Client) Refresh(ctx context.Context, room Room) (Room, error) {
	rooms, err := c.rooms(ctx, room.Address)
	if err != nil {
		return room, err
	}
	for _, r := range rooms {
		if r.ID == room.ID && r.Address == room.Address {
			return r, nil
		}
	}
	return room, errors.New("The Sonos room changed. Find rooms again.")
}

func (c *Client) Current(ctx context.Context, room Room) (State, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	info, err := c.call(ctx, room.Coordinator, transport, "GetTransportInfo", "")
	if err != nil {
		return State{}, err
	}
	pos, err := c.call(ctx, room.Coordinator, transport, "GetPositionInfo", "")
	if err != nil {
		return State{}, err
	}
	p := player.Playback{
		Player:   "Sonos · " + room.Name,
		Track:    parseTrack(pos.Metadata),
		Playing:  info.State == "PLAYING",
		Position: parseTime(pos.Position),
		Sampled:  time.Now(),
	}
	p.Duration = parseTime(pos.Duration)
	state := State{Playback: p, Volume: -1}
	volume, err := c.call(ctx, room.Address, rendering, "GetVolume", master)
	if err == nil && volume.Volume != nil && *volume.Volume >= 0 && *volume.Volume <= 100 {
		state.Volume = *volume.Volume
	}
	mute, err := c.call(ctx, room.Address, rendering, "GetMute", master)
	if err == nil && mute.Mute != nil {
		state.Muted = *mute.Mute
		state.CanMute = true
	}
	return state, nil
}

func parseTrack(metadata string) player.Track {
	var data struct {
		Title   string `xml:"item>title"`
		Creator string `xml:"item>creator"`
		Artist  string `xml:"item>artist"`
		Album   string `xml:"item>album"`
		Stream  string `xml:"item>streamContent"`
	}
	if xml.Unmarshal([]byte(metadata), &data) != nil {
		return player.Track{}
	}
	if data.Creator == "" {
		data.Creator = data.Artist
	}
	if artist, title, ok := strings.Cut(data.Stream, " - "); ok && data.Creator == "" {
		data.Creator, data.Title = artist, title
	}
	if strings.Contains(data.Title, "://") || strings.HasPrefix(data.Title, "x-sonos") {
		data.Title = ""
	}
	return player.Track{Title: strings.TrimSpace(data.Title), Artist: strings.TrimSpace(data.Creator), Album: strings.TrimSpace(data.Album)}
}

func parseTime(s string) time.Duration {
	h, rest, ok := strings.Cut(s, ":")
	if !ok {
		return 0
	}
	m, sec, ok := strings.Cut(rest, ":")
	if !ok {
		return 0
	}
	hours, e1 := strconv.ParseUint(h, 10, 16)
	minutes, e2 := strconv.ParseUint(m, 10, 8)
	seconds, e3 := time.ParseDuration(sec + "s")
	if e1 != nil || e2 != nil || e3 != nil || minutes >= 60 || seconds < 0 || seconds >= time.Minute {
		return 0
	}
	return time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute + seconds
}

func (c *Client) Control(ctx context.Context, room Room, action player.Command, position time.Duration) error {
	current, err := c.Refresh(ctx, room)
	if err != nil {
		return err
	}
	if current.Coordinator != room.Coordinator || current.GroupSize != room.GroupSize {
		return errors.New("The Sonos group changed. Check the selected room and try again.")
	}
	var name, args string
	switch action {
	case player.PlayPause:
		info, err := c.call(ctx, room.Coordinator, transport, "GetTransportInfo", "")
		if err != nil {
			return err
		}
		switch info.State {
		case "PLAYING":
			name = "Pause"
		case "STOPPED", "PAUSED_PLAYBACK":
			name, args = "Play", "<Speed>1</Speed>"
		default:
			return errors.New("Playback is unavailable. Select music in the Sonos app.")
		}
	case player.Next:
		name = "Next"
	case player.Previous:
		name = "Previous"
	case player.Seek:
		secs := max(0, int64(position/time.Second))
		name = "Seek"
		args = fmt.Sprintf("<Unit>REL_TIME</Unit><Target>%02d:%02d:%02d</Target>", secs/3600, secs/60%60, secs%60)
	default:
		return errors.New("Unknown Sonos command")
	}
	_, err = c.call(ctx, room.Coordinator, transport, name, args)
	return err
}

func (c *Client) SetVolume(ctx context.Context, room Room, volume int) error {
	if volume < 0 || volume > 100 {
		return errors.New("Volume must be between 0 and 100")
	}
	return c.setLevel(ctx, room, "Volume", volume)
}

func (c *Client) SetMute(ctx context.Context, room Room, mute bool) error {
	value := 0
	if mute {
		value = 1
	}
	return c.setLevel(ctx, room, "Mute", value)
}

func (c *Client) setLevel(ctx context.Context, room Room, field string, value int) error {
	if _, err := c.Refresh(ctx, room); err != nil {
		return err
	}
	args := fmt.Sprintf("<Desired%s>%d</Desired%s>", field, value, field)
	_, err := c.call(ctx, room.Address, rendering, "Set"+field, master+args)
	return err
}
