package player

import (
	"runtime"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

func TestPlaybackEvents(t *testing.T) {
	if err := loadAppKit(); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := send(objc.ID(objc.GetClass("NSAutoreleasePool")), "new")
	defer send(pool, "drain")
	handler := objc.RegisterName("getProperty:reply:")
	class := objc.GetClass("MoonrailTestPlayer")
	if class == 0 {
		var err error
		class, err = objc.RegisterClass("MoonrailTestPlayer", objc.GetClass("NSObject"), nil, nil,
			[]objc.MethodDef{{Cmd: handler, Fn: replyToPlayerEvent}})
		if err != nil {
			t.Fatal(err)
		}
	}
	app := send(objc.ID(class), "new")
	defer send(app, "release")
	manager := send(objc.ID(objc.GetClass("NSAppleEventManager")), "sharedAppleEventManager")
	send(manager, "setEventHandler:andSelector:forEventClass:andEventID:", app, handler, code("core"), code("getd"))
	defer send(manager, "removeEventHandlerForEventClass:andEventID:", code("core"), code("getd"))

	p, err := (target{descriptor("currentProcessDescriptor"), "Spotify"}).read()
	if err != nil || !p.Playing || p.Title != "Sample" || p.Artist != "Artist" || p.Album != "Album" ||
		p.Duration != 123*time.Second || p.At(p.Sampled.Add(time.Second)) != 3500*time.Millisecond {
		t.Fatalf("read = %+v, %v", p, err)
	}
}

func replyToPlayerEvent(_ objc.ID, _ objc.SEL, event, reply objc.ID) {
	spec := send(event, "paramDescriptorForKeyword:", code("----"))
	key := func(obj objc.ID) uint32 {
		return uint32(send(send(obj, "descriptorForKeyword:", code("seld")), "typeCodeValue"))
	}
	var result objc.ID
	switch key(spec) {
	case code("pPlS"):
		result = descriptor("descriptorWithEnumCode:", code("kPSP"))
	case code("pPos"):
		result = descriptor("descriptorWithDouble:", 2.5)
	default:
		if key(send(spec, "descriptorForKeyword:", code("from"))) != code("pTrk") {
			return
		}
		if key(spec) == code("pDur") {
			result = descriptor("descriptorWithInt32:", int32(123000))
		} else {
			s := map[uint32]string{code("pnam"): "Sample", code("pArt"): "Artist", code("pAlb"): "Album"}[key(spec)]
			result = descriptor("descriptorWithString:", send(objc.ID(objc.GetClass("NSString")), "stringWithUTF8String:", s))
		}
	}
	send(reply, "setParamDescriptor:forKeyword:", result, code("----"))
}

var received struct {
	class, id uint32
	seconds   float64
}

func recordCommand(_ objc.ID, _ objc.SEL, event, reply objc.ID) {
	received.class = uint32(send(event, "eventClass"))
	received.id = uint32(send(event, "eventID"))
	if received.id == code("setd") {
		pos := send(event, "paramDescriptorForKeyword:", code("data"))
		received.seconds = seconds(pos).Seconds()
	}
}

func TestCommands(t *testing.T) {
	err := withPool(func() error {
		handler := objc.RegisterName("handleCommand:reply:")
		class := objc.GetClass("MoonrailCommandPlayer")
		if class == 0 {
			var err error
			class, err = objc.RegisterClass("MoonrailCommandPlayer", objc.GetClass("NSObject"), nil, nil,
				[]objc.MethodDef{{Cmd: handler, Fn: recordCommand}})
			if err != nil {
				return err
			}
		}
		app := send(objc.ID(class), "new")
		defer send(app, "release")
		manager := send(objc.ID(objc.GetClass("NSAppleEventManager")), "sharedAppleEventManager")
		for _, tc := range []struct {
			suite, id string
			cmd       Command
		}{
			{"hook", "Prev", Previous}, {"spfy", "PlPs", PlayPause}, {"spfy", "Next", Next}, {"core", "setd", Seek},
		} {
			send(manager, "setEventHandler:andSelector:forEventClass:andEventID:", app, handler, code(tc.suite), code(tc.id))
			err := (target{descriptor("currentProcessDescriptor"), "Test"}).control(tc.suite, tc.cmd, 3250*time.Millisecond)
			send(manager, "removeEventHandlerForEventClass:andEventID:", code(tc.suite), code(tc.id))
			if err != nil || received.class != code(tc.suite) || received.id != code(tc.id) || tc.cmd == Seek && received.seconds != 3.25 {
				t.Errorf("received %+v for %s %s: %v", received, tc.suite, tc.id, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
