package sonos

import (
	"context"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/austiecodes/moonrail/internal/player"
)

const zones = `<ZoneGroupState><ZoneGroups><ZoneGroup Coordinator="RINCON_KITCHEN">
<ZoneGroupMember UUID="RINCON_KITCHEN" ZoneName="Kitchen" Location="http://192.168.1.8:1400/xml/device_description.xml"/>
<ZoneGroupMember UUID="RINCON_OFFICE" ZoneName="Office &amp; Den" Location="http://192.168.1.9:1400/xml/device_description.xml"/>
<ZoneGroupMember UUID="RINCON_REAR" ZoneName="Rear" Invisible="1" Location="http://192.168.1.10:1400/xml/device_description.xml"/>
</ZoneGroup></ZoneGroups></ZoneGroupState>`

func TestDiscovery(t *testing.T) {
	from := netip.MustParseAddr("192.168.1.8")
	reply := "HTTP/1.1 200 OK\r\nST: " + zonePlayer + "\r\nUSN: uuid:RINCON_KITCHEN::" + zonePlayer + "\r\nLOCATION: http://192.168.1.8:1400/xml/device_description.xml\r\n\r\n"
	if !isSpeaker([]byte(reply), from) {
		t.Fatal("ignored a Sonos reply")
	}
	for _, bad := range []string{"invalid", strings.Replace(reply, "192.168.1.8", "192.168.1.9", 1), strings.Replace(reply, "RINCON_", "OTHER", 1), strings.Replace(reply, "1400", "8080", 1)} {
		if isSpeaker([]byte(bad), from) {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, host := range []string{"8.8.8.8", "http://192.168.1.8", "localhost", "127.0.0.1", "::1"} {
		if _, err := NewClient().Find(t.Context(), host); err == nil {
			t.Errorf("accepted %q", host)
		}
	}
	for _, data := range []string{zones, strings.TrimSuffix(strings.TrimPrefix(zones, "<ZoneGroupState>"), "</ZoneGroupState>")} {
		rooms, err := parseRooms(data)
		if err != nil || len(rooms) != 2 || rooms[1].Name != "Office & Den" || rooms[1].Coordinator != from || rooms[1].GroupSize != 2 {
			t.Fatalf("rooms %v: %v", rooms, err)
		}
	}
	if _, err := parseRooms(strings.ReplaceAll(zones, "192.168.1.8", "8.8.8.8")); err == nil {
		t.Fatal("accepted a public group coordinator")
	}
}

func TestTimeAndRadio(t *testing.T) {
	for v, want := range map[string]time.Duration{"1:02:03.5": time.Hour + 2*time.Minute + 3500*time.Millisecond, "NOT_IMPLEMENTED": 0, "12:60:74": 0, "-1:00:00": 0, "0:00:05": 5 * time.Second} {
		if got := parseTime(v); got != want {
			t.Errorf("%s = %v", v, got)
		}
	}
	radio := parseTrack(`<DIDL-Lite><item><title>x-sonosapi-stream:123</title><streamContent>Artist - Song</streamContent></item></DIDL-Lite>`)
	if radio.Title != "Song" || radio.Artist != "Artist" {
		t.Fatalf("radio=%+v", radio)
	}
}

func fakeSpeaker(t *testing.T, respond func(host, action, body string) (int, string)) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		var env struct {
			Body struct {
				Action struct{ XMLName xml.Name } `xml:",any"`
			}
		}
		if err := xml.Unmarshal(body, &env); err != nil {
			t.Error(err)
			return
		}
		action := env.Body.Action.XMLName
		if r.Method != "POST" || r.Header.Get("SOAPACTION") != fmt.Sprintf(`"%s#%s"`, action.Space, action.Local) {
			t.Errorf("bad request %s %v", r.Method, r.Header)
		}
		service := strings.TrimSuffix(strings.TrimPrefix(action.Space, "urn:schemas-upnp-org:service:"), ":1")
		expected := "/MediaRenderer/" + service + "/Control"
		if service == topology {
			expected = "/ZoneGroupTopology/Control"
		} else if !strings.Contains(string(body), "<InstanceID>0</InstanceID>") {
			t.Error("missing instance ID")
		}
		if r.URL.Path != expected {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		status, data := respond(r.Host, action.Local, string(body))
		w.WriteHeader(status)
		if status == 200 {
			data = fmt.Sprintf(`<u:%sResponse xmlns:u="%s">%s</u:%sResponse>`, action.Local, action.Space, data, action.Local)
		}
		fmt.Fprintf(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>%s</s:Body></s:Envelope>`, data)
	}))
	t.Cleanup(server.Close)
	client := NewClient()
	client.http.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}
	return client
}

func TestGroupPlaybackAndRoomVolume(t *testing.T) {
	const metadata = `<DIDL-Lite xmlns:dc="urn:dc" xmlns:upnp="urn:upnp"><item><dc:title>A &amp; B</dc:title><dc:creator>Artist</dc:creator><upnp:album>Album</upnp:album></item></DIDL-Lite>`
	var writes []string
	client := fakeSpeaker(t, func(host, action, body string) (int, string) {
		want := "192.168.1.8:1400"
		if strings.HasSuffix(action, "Volume") || strings.HasSuffix(action, "Mute") {
			want = "192.168.1.9:1400"
			if !strings.Contains(body, master) {
				t.Error("missing master channel")
			}
		}
		if action != "GetZoneGroupState" && host != want {
			t.Errorf("%s sent to %s, want %s", action, host, want)
		}
		switch action {
		case "GetZoneGroupState":
			return 200, "<ZoneGroupState>" + html.EscapeString(zones) + "</ZoneGroupState>"
		case "GetTransportInfo":
			return 200, "<CurrentTransportState>PLAYING</CurrentTransportState>"
		case "GetPositionInfo":
			return 200, "<TrackMetaData>" + html.EscapeString(metadata) + "</TrackMetaData><RelTime>0:00:25</RelTime><TrackDuration>0:04:30</TrackDuration>"
		case "GetVolume":
			return 200, "<CurrentVolume>33</CurrentVolume>"
		case "GetMute":
			return 200, "<CurrentMute>0</CurrentMute>"
		case "SetVolume":
			if !strings.Contains(body, "<DesiredVolume>42</DesiredVolume>") {
				t.Error(body)
			}
		case "SetMute":
			if !strings.Contains(body, "<DesiredMute>1</DesiredMute>") {
				t.Error(body)
			}
		case "Seek":
			if !strings.Contains(body, "<Unit>REL_TIME</Unit><Target>01:01:03</Target>") {
				t.Error(body)
			}
		}
		writes = append(writes, action)
		return 200, ""
	})
	ctx := t.Context()
	rooms, err := client.Find(ctx, "192.168.1.8")
	if err != nil || len(rooms) != 2 {
		t.Fatalf("%v, %v", rooms, err)
	}
	room := rooms[1]
	state, err := client.Current(ctx, room)
	p := state.Playback
	if err != nil || p.Title != "A & B" || p.Artist != "Artist" || p.Album != "Album" || p.Duration != 270*time.Second || !p.Playing || p.At(p.Sampled.Add(time.Second)) != 26*time.Second || state.Volume != 33 || state.Muted {
		t.Fatalf("state %+v err %v", state, err)
	}
	for _, action := range []player.Command{player.PlayPause, player.Next, player.Previous, player.Seek} {
		if err := client.Control(ctx, room, action, 3663*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	if err := client.SetVolume(ctx, room, 42); err != nil {
		t.Fatal(err)
	}
	if err := client.SetMute(ctx, room, true); err != nil {
		t.Fatal(err)
	}
	if err := client.SetVolume(ctx, room, 101); err == nil {
		t.Error("invalid volume")
	}
	room.Coordinator = room.Address
	if err := client.Control(ctx, room, player.Next, 0); err == nil {
		t.Error("accepted stale group")
	}
	if got := strings.Join(writes, ","); got != "Pause,Next,Previous,Seek,SetVolume,SetMute" {
		t.Error(got)
	}
}

func TestPlayAndFault(t *testing.T) {
	client := fakeSpeaker(t, func(host, action, body string) (int, string) {
		switch action {
		case "GetZoneGroupState":
			return 200, "<ZoneGroupState>" + html.EscapeString(zones) + "</ZoneGroupState>"
		case "GetTransportInfo":
			return 200, "<CurrentTransportState>PAUSED_PLAYBACK</CurrentTransportState>"
		case "Play":
			if !strings.Contains(body, "<Speed>1</Speed>") {
				t.Error(body)
			}
			return 200, ""
		default:
			return 500, `<s:Fault><detail><UPnPError><errorCode>701</errorCode></UPnPError></detail></s:Fault>`
		}
	})
	rooms, _ := parseRooms(zones)
	if err := client.Control(t.Context(), rooms[0], player.PlayPause, 0); err != nil {
		t.Fatal(err)
	}
	if err := client.Control(t.Context(), rooms[0], player.Next, 0); err == nil || !strings.Contains(err.Error(), "701") {
		t.Fatalf("fault %v", err)
	}
}
