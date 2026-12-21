package app

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/austiecodes/moonrail/internal/player"
	"github.com/austiecodes/moonrail/internal/sonos"
)

func (a *app) sonosPanel() {
	sp := &a.speakers
	manual := ui.NewSignal(false)
	showAddress := func() bool { return manual.Get() || len(sp.rooms.Get()) == 0 || sp.message.Get() != "" }
	search := func() {
		if !showAddress() {
			sp.address.Set("")
		}
		manual.Set(false)
		sp.find()
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(9)).Children(func() {
		ui.Row().Style(row, s.Height(28)).Children(func() {
			ui.Text(func() string {
				switch n := len(sp.rooms.Get()); n {
				case 0:
					return "Playback source"
				case 1:
					return "1 room"
				default:
					return fmt.Sprintf("%d rooms", n)
				}
			}).Style(s.FontWeight(s.Semibold), s.FontSize(15))
			ui.Spacer()
			ui.Show(func() bool { return len(sp.rooms.Get()) > 0 }, func() {
				quietButton("Enter speaker IP", func() { manual.Set(!manual.Peek()) }).Tooltip("Enter speaker IP").Children(func() {
					ui.Text("Use IP")
				})
			})
			quietButton("Find rooms", search).Disabled(sp.finding).Style(s.TextColor(colors.Action)).Children(func() {
				symbolIcon("arrow.clockwise").Size(13)
				ui.Text(func() string {
					if sp.finding.Get() {
						return "Searching…"
					}
					return "Find rooms"
				})
			})
		})
		ui.Show(showAddress, func() {
			ui.TextInput(sp.address).Placeholder("Speaker IP address (optional)").OnSubmit(search).Label("Speaker IP address").Style(s.Height(30))
		})
		ui.Show(func() bool { return sp.message.Get() != "" }, func() {
			ui.Text(sp.message).Style(muted, s.MaxLines(2)).TooltipTruncated()
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(4)).Children(func() {
			a.roomRow(sonos.Room{})
			ui.For(sp.rooms, func(r sonos.Room) sonos.Room { return r }, a.roomRow)
			ui.Show(func() bool { return len(sp.rooms.Get()) == 0 && !sp.finding.Get() && sp.message.Get() == "" }, func() {
				ui.Column().Style(s.Align(s.Center), s.Padding(16, 6), s.Gap(8)).Children(func() {
					symbolIcon("hifispeaker.2").Size(30).Color(s.Palette.TextMuted)
					ui.Text("Find Sonos speakers on this network").Style(s.FontSize(14), s.FontWeight(s.Medium))
					ui.Text("Use Find rooms to search, or enter the IP address of one speaker.").Style(muted, s.TextAlign(s.Center), s.MaxLines(2))
				})
			})
		})
		ui.Show(func() bool { return sp.room.Get().ID != "" && !a.state.Get().preview }, a.roomControls, func() {
			ui.Text("Choosing a room keeps Mac audio on its current output.").Style(muted, s.MaxLines(2))
		})
	})
}

func (a *app) roomRow(r sonos.Room) {
	title, detail, icon := r.Name, r.Address.String(), "hifispeaker"
	if r.ID == "" {
		title, detail, icon = "This Mac", "Follow local music apps", "laptopcomputer"
	} else if r.GroupSize > 1 {
		detail = fmt.Sprintf("%d rooms grouped · %s", r.GroupSize, r.Address)
		icon = "hifispeaker.2"
	}
	selected := func() bool { return a.speakers.room.Get().ID == r.ID && !a.state.Get().preview }
	quietButton(title, func() { a.selectRoom(r) }).Style(s.Width(s.Fill), s.Height(48), s.NoShrink(true), s.Padding(0, 12), s.Gap(12), s.Dynamic(func() s.Attr {
		if selected() {
			return s.Of(s.Background(colors.CurrentLine), s.TextColor(colors.Action))
		}
		return s.TextColor(s.Palette.Text)
	})).Children(func() {
		symbolIcon(icon).Size(19)
		ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(3)).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.MaxLines(1)).TooltipTruncated()
			ui.Text(detail).Style(muted, s.MaxLines(1)).TooltipTruncated()
		})
		ui.Show(selected, func() { symbolIcon("checkmark.circle.fill").Color(colors.Action).Size(17) })
	})
}

func (a *app) roomControls() {
	sp := &a.speakers
	rule()
	ui.Row().Style(row, s.Height(24)).Children(func() {
		ui.Text(func() string {
			r := sp.room.Get()
			if r.GroupSize > 1 {
				return fmt.Sprintf("%s · Group of %d", r.Name, r.GroupSize)
			}
			return r.Name
		}).Style(s.Grow(1), s.Width(0), s.FontSize(13), s.FontWeight(s.Semibold), s.MaxLines(1)).TooltipTruncated()
		seek := func(label, icon string, delta time.Duration) {
			quietButton(label, func() {
				target := a.track.At(time.Now()) + delta
				a.control(player.Seek, max(0, min(a.track.Duration-time.Second, target)))
			}).Disabled(func() bool { return !sp.ready.Get() || a.state.Get().duration <= 0 }).Tooltip(label).Style(s.Width(32)).Children(func() {
				symbolIcon(icon).Size(15)
			})
		}
		seek("Back 15 seconds", "gobackward.15", -15*time.Second)
		seek("Forward 15 seconds", "goforward.15", 15*time.Second)
	})
	ui.Row().Style(row, s.Height(28)).Children(func() {
		mute := func(label, icon string) {
			quietButton(label, a.changeMute).Disabled(func() bool {
				return !sp.ready.Get() || !sp.canMute.Get()
			}).Tooltip(label).Style(s.Width(32)).Children(func() {
				symbolIcon(icon).Size(16)
			})
		}
		ui.Show(sp.muted, func() { mute("Unmute room", "speaker.slash.fill") }, func() {
			mute("Mute room", "speaker.wave.2.fill")
		})
		ui.StepSlider(sp.volume, 0, 100, 1).Label("Room volume").Disabled(func() bool { return !sp.ready.Get() || !sp.hasVolume.Get() }).OnChange(a.changeVolume).Style(s.Grow(1))
		ui.Text(func() string {
			if !sp.ready.Get() || !sp.hasVolume.Get() {
				return "—"
			}
			return strconv.Itoa(int(sp.volume.Get())) + "%"
		}).Style(digits, s.Width(38), s.TextAlign(s.End))
	})
	ui.Text(func() string {
		if !sp.ready.Get() {
			return "Waiting for the selected room…"
		}
		if sp.room.Get().GroupSize > 1 {
			return "Playback controls the group. Volume applies to this room."
		}
		return "Playback and volume apply to this room."
	}).Style(muted, s.MaxLines(2))
}
