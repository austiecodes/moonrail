package lyrics

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/austiecodes/moonrail/internal/player"
)

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestLocalFirst(t *testing.T) {
	dir := t.TempDir()
	lib := NewLibrary(dir)
	lib.client.Transport = transport(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected online query")
		return nil, nil
	})
	track := player.Track{Title: " Song ", Artist: "A/B"}
	if _, err := lib.Find(t.Context(), track, false); err == nil {
		t.Fatal("found lyrics in an empty directory")
	}
	for _, name := range []string{" Song  - A:B.lrcx", "Song - A:B.lrc", "Song - A:B.lrcx"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("[00:00]Sample"), 0600); err != nil {
			t.Fatal(err)
		}
		doc, err := lib.Find(t.Context(), track, true)
		if err != nil || doc.Source != name {
			t.Fatalf("got %q, %v, want %q", doc.Source, err, name)
		}
	}
}

func TestOnlineLookup(t *testing.T) {
	lib := NewLibrary(t.TempDir())
	track := player.Track{Title: "A + B", Artist: "One & Two", Album: "Demo", Duration: 212800 * time.Millisecond}
	var calls int
	lib.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		calls++
		q := req.URL.Query()
		if !strings.HasPrefix(req.UserAgent(), "Moonrail ") || q.Get("track_name") != track.Title || q.Get("artist_name") != track.Artist ||
			q.Get("album_name") != track.Album || q.Get("duration") != "213" {
			t.Fatalf("incorrect request %v", req)
		}
		resp := &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"syncedLyrics":"[00:11]Sample"}`))}
		if calls == 2 {
			resp.StatusCode = 429
			resp.Header = http.Header{"Retry-After": {"10"}}
		}
		return resp, nil
	})
	doc, err := lib.Find(t.Context(), track, true)
	if err != nil || doc.Source != "LRCLIB" || doc.At(11*time.Second).Text != "Sample" {
		t.Fatalf("got %+v, %v", doc, err)
	}
	for range 2 {
		if _, err := lib.Find(context.Background(), track, true); err == nil {
			t.Fatal("expected a rate limit error")
		}
	}
	if calls != 2 {
		t.Fatalf("made %d requests", calls)
	}
}

func TestSearchFallback(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusOK} {
		lib := NewLibrary(t.TempDir())
		requests := 0
		lib.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
			requests++
			if req.URL.Path == "/api/get" {
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"syncedLyrics":null}`))}, nil
			}
			if req.URL.Path != "/api/search" || req.URL.Query().Has("album_name") || req.URL.Query().Has("duration") {
				t.Fatalf("bad fallback query: %s", req.URL)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[
				{"trackName":"Test","artistName":"Other","duration":122,"syncedLyrics":"[00:00]Other artist"},
				{"trackName":"Test live","artistName":"Example","duration":122,"syncedLyrics":"[00:00]Live"},
				{"trackName":"Test","artistName":"Example","duration":122,"instrumental":true,"syncedLyrics":"[00:00]Instrumental"},
				{"trackName":"Test","artistName":"Example","duration":126,"syncedLyrics":"[00:00]Long"},
				{"trackName":"test","artistName":"Example","duration":121,"syncedLyrics":"[00:00]Match"}
			]`))}, nil
		})
		doc, err := lib.Find(t.Context(), player.Track{Title: "Test", Artist: "Example", Album: "Demo", Duration: 122 * time.Second}, true)
		if err != nil || requests != 2 || doc.At(0).Text != "Match" {
			t.Errorf("match = %+v after %d requests: %v", doc, requests, err)
		}
	}
}
