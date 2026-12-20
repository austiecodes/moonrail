package player

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var loadAppKit = sync.OnceValue(func() error {
	_, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	return err
})

func code(s string) uint32 { return binary.BigEndian.Uint32([]byte(s)) }

func send(obj objc.ID, name string, args ...any) objc.ID {
	return obj.Send(objc.RegisterName(name), args...)
}

func descriptor(name string, args ...any) objc.ID {
	return send(objc.ID(objc.GetClass("NSAppleEventDescriptor")), name, args...)
}

func property(container objc.ID, key string) objc.ID {
	record := descriptor("recordDescriptor")
	set := func(field string, value objc.ID) {
		send(record, "setDescriptor:forKeyword:", value, code(field))
	}
	set("want", descriptor("descriptorWithTypeCode:", code("prop")))
	set("form", descriptor("descriptorWithEnumCode:", code("prop")))
	set("seld", descriptor("descriptorWithTypeCode:", code(key)))
	set("from", container)
	return send(record, "coerceToDescriptorType:", code("obj "))
}

type target struct {
	address objc.ID
	name    string
}

func (t target) event(class, command string, spec, data objc.ID) (objc.ID, error) {
	const waitForReply = 3
	const appleEventTimeoutSeconds = 1.5
	event := descriptor("appleEventWithEventClass:eventID:targetDescriptor:returnID:transactionID:",
		code(class), code(command), t.address, int16(-1), int32(0))
	if spec != 0 {
		send(event, "setParamDescriptor:forKeyword:", spec, code("----"))
	}
	if data != 0 {
		send(event, "setParamDescriptor:forKeyword:", data, code("data"))
	}
	var failure objc.ID
	reply := send(event, "sendEventWithOptions:timeout:error:", uintptr(waitForReply), appleEventTimeoutSeconds, &failure)
	status := int32(send(send(reply, "paramDescriptorForKeyword:", code("errn")), "int32Value"))
	if failure != 0 {
		status = int32(send(failure, "code"))
	}
	if status == -1743 {
		return 0, fmt.Errorf("allow access to %s in System Settings → Privacy & Security → Automation", t.name)
	}
	if status != 0 || reply == 0 {
		return 0, fmt.Errorf("Cannot contact %s (Apple event %d)", t.name, status)
	}
	return send(reply, "paramDescriptorForKeyword:", code("----")), nil
}

func (t target) get(spec objc.ID) (objc.ID, error) {
	return t.event("core", "getd", spec, 0)
}

func stringValue(value objc.ID) string {
	str := send(value, "stringValue")
	if str == 0 {
		return ""
	}
	return objc.Send[string](str, objc.RegisterName("UTF8String"))
}

func seconds(value objc.ID) time.Duration {
	if value == 0 {
		return 0
	}
	return time.Duration(objc.Send[float64](value, objc.RegisterName("doubleValue")) * float64(time.Second))
}

func (t target) read() (Playback, error) {
	root := descriptor("nullDescriptor")
	state, err := t.get(property(root, "pPlS"))
	if err != nil {
		return Playback{}, err
	}
	mode := uint32(send(state, "enumCodeValue"))
	if mode != code("kPSP") && mode != code("kPSp") {
		return Playback{}, nil
	}
	track := property(root, "pTrk")
	name, err := t.get(property(track, "pnam"))
	if err != nil {
		return Playback{}, err
	}
	title := stringValue(name)
	if title == "" {
		return Playback{}, errors.New("waiting for track information")
	}
	artist, _ := t.get(property(track, "pArt"))
	album, _ := t.get(property(track, "pAlb"))
	duration, _ := t.get(property(track, "pDur"))
	position, err := t.get(property(root, "pPos"))
	if err != nil {
		return Playback{}, err
	}
	length := seconds(duration)
	if t.name == "Spotify" {
		length /= time.Second / time.Millisecond
	}
	return Playback{
		Track:    Track{Title: title, Artist: stringValue(artist), Album: stringValue(album), Duration: length},
		Position: seconds(position), Sampled: time.Now(), Player: t.name, Playing: mode == code("kPSP"),
	}, nil
}

type application struct {
	name, bundle, suite string
}

var players = []application{
	{"Music", "com.apple.Music", "hook"},
	{"Spotify", "com.spotify.client", "spfy"},
}

func (app application) running() (target, bool) {
	id := send(objc.ID(objc.GetClass("NSString")), "stringWithUTF8String:", app.bundle)
	apps := send(objc.ID(objc.GetClass("NSRunningApplication")), "runningApplicationsWithBundleIdentifier:", id)
	pid := int32(send(send(apps, "firstObject"), "processIdentifier"))
	if pid <= 0 {
		return target{}, false
	}
	return target{descriptor("descriptorWithProcessIdentifier:", pid), app.name}, true
}

func withPool(fn func() error) error {
	if err := loadAppKit(); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := send(objc.ID(objc.GetClass("NSAutoreleasePool")), "new")
	defer send(pool, "drain")
	return fn()
}

func Current() (Playback, error) {
	var current Playback
	err := withPool(func() error {
		var failure error
		for _, app := range players {
			t, ok := app.running()
			if !ok {
				continue
			}
			p, err := t.read()
			if err != nil {
				failure = err
			} else if p.Playing {
				current = p
				return nil
			} else if p.Title != "" && current.Title == "" {
				current = p
			}
		}
		if current.Title != "" {
			return nil
		}
		return failure
	})
	if !current.Playing {
		if netEase, netErr := netEaseCurrent(); netErr == nil && netEase.Title != "" && (current.Title == "" || netEase.Playing) {
			return netEase, nil
		}
	}
	return current, err
}

type Command int

const (
	Previous Command = iota
	PlayPause
	Next
	Seek
)

func (t target) control(suite string, command Command, position time.Duration) error {
	var err error
	switch command {
	case Previous, PlayPause, Next:
		_, err = t.event(suite, [...]string{"Prev", "PlPs", "Next"}[command], 0, 0)
	case Seek:
		spec := property(descriptor("nullDescriptor"), "pPos")
		_, err = t.event("core", "setd", spec, descriptor("descriptorWithDouble:", position.Seconds()))
	default:
		return errUnknownCommand
	}
	return err
}

func Control(name string, command Command, position time.Duration) error {
	if name == netEaseName {
		return netEaseControl(command, position)
	}
	return withPool(func() error {
		for _, app := range players {
			if app.name == name {
				if t, ok := app.running(); ok {
					return t.control(app.suite, command, position)
				}
			}
		}
		return fmt.Errorf("%s is no longer running", name)
	})
}
