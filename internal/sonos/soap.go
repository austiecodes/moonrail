package sonos

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

const (
	topology  = "ZoneGroupTopology"
	transport = "AVTransport"
	rendering = "RenderingControl"
)

type Client struct {
	http *http.Client
}

func NewClient() *Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	t.IdleConnTimeout = 20 * time.Second
	return &Client{http: &http.Client{
		Transport:     t,
		Timeout:       2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type response struct {
	XMLName  xml.Name
	Zones    string `xml:"ZoneGroupState"`
	State    string `xml:"CurrentTransportState"`
	Duration string `xml:"TrackDuration"`
	Position string `xml:"RelTime"`
	Metadata string `xml:"TrackMetaData"`
	Volume   *int   `xml:"CurrentVolume"`
	Mute     *bool  `xml:"CurrentMute"`
	Code     string `xml:"detail>UPnPError>errorCode"`
}

func (c *Client) call(ctx context.Context, ip netip.Addr, service, action, args string) (response, error) {
	if !local(ip) {
		return response{}, errors.New("Invalid Sonos address")
	}
	path := "/MediaRenderer/" + service + "/Control"
	if service == topology {
		path = "/ZoneGroupTopology/Control"
	} else {
		args = "<InstanceID>0</InstanceID>" + args
	}
	ns := "urn:schemas-upnp-org:service:" + service + ":1"
	body := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
<s:Body><u:%s xmlns:u="%s">%s</u:%s></s:Body></s:Envelope>`, action, ns, args, action)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+ip.String()+":1400"+path, strings.NewReader(body))
	if err != nil {
		return response{}, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPACTION", `"`+ns+"#"+action+`"`)
	res, err := c.http.Do(req)
	if err != nil {
		return response{}, errors.New("Cannot reach the Sonos speaker. Check the network and find rooms again.")
	}
	defer res.Body.Close()
	var envelope struct {
		Body struct {
			Result response `xml:",any"`
		}
	}
	err = xml.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&envelope)
	result := envelope.Body.Result
	switch {
	case result.Code != "":
		return response{}, fmt.Errorf("Sonos rejected %s (error %s)", action, result.Code)
	case res.StatusCode != http.StatusOK:
		return response{}, fmt.Errorf("Sonos rejected %s (HTTP %d)", action, res.StatusCode)
	case err != nil || result.XMLName.Local != action+"Response":
		return response{}, fmt.Errorf("Invalid Sonos response for %s", action)
	}
	return result, nil
}
