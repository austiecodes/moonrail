package sonos

import (
	"bufio"
	"context"
	"encoding/xml"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

type Room struct {
	ID, Name             string
	Address, Coordinator netip.Addr
	GroupSize            int
}

func local(ip netip.Addr) bool {
	return ip.Is4() && (ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

func address(location string) netip.Addr {
	u, err := url.Parse(location)
	if err != nil || u.Scheme != "http" || u.Port() != "1400" || u.User != nil {
		return netip.Addr{}
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	return ip
}

const zonePlayer = "urn:schemas-upnp-org:device:ZonePlayer:1"

var ErrDiscovery = errors.New("Allow local network access or enter a speaker IP address.")

func isSpeaker(packet []byte, from netip.Addr) bool {
	if !local(from) {
		return false
	}
	resp, err := http.ReadResponse(bufio.NewReader(strings.NewReader(string(packet))), nil)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200 && strings.EqualFold(resp.Header.Get("ST"), zonePlayer) &&
		strings.HasPrefix(resp.Header.Get("USN"), "uuid:RINCON_") && address(resp.Header.Get("Location")) == from
}

func discover(ctx context.Context) ([]netip.Addr, error) {
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	dest := netip.MustParseAddrPort("239.255.255.250:1900")
	search := "M-SEARCH * HTTP/1.1\r\nHOST: " + dest.String() + "\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: " + zonePlayer + "\r\n\r\n"
	var ips []netip.Addr
	var packet [4096]byte
	for range 2 {
		if _, err := conn.WriteToUDPAddrPort([]byte(search), dest); err != nil {
			return nil, err
		}
		conn.SetReadDeadline(time.Now().Add(1200 * time.Millisecond))
		for len(ips) < 32 {
			n, from, err := conn.ReadFromUDPAddrPort(packet[:])
			if err != nil {
				if errors.Is(err, os.ErrDeadlineExceeded) {
					break
				}
				return nil, err
			}
			ip := from.Addr().Unmap()
			if !slices.Contains(ips, ip) && isSpeaker(packet[:n], ip) {
				ips = append(ips, ip)
			}
		}
		if len(ips) > 0 {
			break
		}
	}
	return ips, nil
}

func (c *Client) Find(ctx context.Context, host string) ([]Room, error) {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	if host = strings.TrimSpace(host); host != "" {
		ip, err := netip.ParseAddr(host)
		if err != nil || !local(ip) {
			return nil, errors.New("Enter a local IPv4 address, such as 192.168.1.20.")
		}
		return c.rooms(ctx, ip)
	}
	ips, err := discover(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrDiscovery
	}
	var rooms []Room
	for _, ip := range ips {
		if slices.ContainsFunc(rooms, func(r Room) bool { return r.Address == ip }) {
			continue
		}
		found, e := c.rooms(ctx, ip)
		if e != nil {
			err = e
			continue
		}
		for _, r := range found {
			if !slices.ContainsFunc(rooms, func(other Room) bool { return r.ID == other.ID }) {
				rooms = append(rooms, r)
			}
		}
	}
	if len(rooms) == 0 {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("No rooms found. Check Local Network access or enter a speaker IP address.")
	}
	slices.SortFunc(rooms, func(a, b Room) int { return strings.Compare(a.Name, b.Name) })
	return rooms, nil
}

func (c *Client) rooms(ctx context.Context, ip netip.Addr) ([]Room, error) {
	out, err := c.call(ctx, ip, topology, "GetZoneGroupState", "")
	if err != nil {
		return nil, err
	}
	return parseRooms(out.Zones)
}

func parseRooms(data string) ([]Room, error) {
	type member struct {
		ID        string `xml:"UUID,attr"`
		Name      string `xml:"ZoneName,attr"`
		Location  string `xml:"Location,attr"`
		Invisible string `xml:"Invisible,attr"`
	}
	type group struct {
		Coordinator string   `xml:"Coordinator,attr"`
		Members     []member `xml:"ZoneGroupMember"`
	}
	var state struct {
		Groups []group `xml:"ZoneGroups>ZoneGroup"`
		Direct []group `xml:"ZoneGroup"`
	}
	if err := xml.Unmarshal([]byte(data), &state); err != nil {
		return nil, errors.New("Cannot read Sonos room groups.")
	}
	var rooms []Room
	for _, g := range append(state.Groups, state.Direct...) {
		var coordinator netip.Addr
		start := len(rooms)
		for _, m := range g.Members {
			ip := address(m.Location)
			if !local(ip) || !strings.HasPrefix(m.ID, "RINCON_") {
				continue
			}
			if m.ID == g.Coordinator {
				coordinator = ip
			}
			if m.Invisible == "1" || m.Name == "" {
				continue
			}
			rooms = append(rooms, Room{ID: m.ID, Name: m.Name, Address: ip})
		}
		if !coordinator.IsValid() {
			rooms = rooms[:start]
			continue
		}
		for i := start; i < len(rooms); i++ {
			rooms[i].Coordinator = coordinator
			rooms[i].GroupSize = len(rooms) - start
		}
	}
	if len(rooms) == 0 {
		return nil, errors.New("No available Sonos rooms at this address.")
	}
	return rooms, nil
}
