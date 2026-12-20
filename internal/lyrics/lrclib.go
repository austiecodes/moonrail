package lyrics

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/austiecodes/moonrail/internal/player"
)

type record struct {
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	SyncedLyrics string  `json:"syncedLyrics"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
}

const defaultRetryAfter = time.Minute

var noMatch = errors.New("No timed lyrics on LRCLIB. Open a local file.")

func (lib *Library) lookup(ctx context.Context, track player.Track) (Document, error) {
	q := url.Values{
		"track_name":  {strings.TrimSpace(track.Title)},
		"artist_name": {strings.TrimSpace(track.Artist)},
	}
	if track.Album != "" {
		q.Set("album_name", track.Album)
	}
	if seconds := int(track.Duration.Round(time.Second) / time.Second); seconds > 0 && seconds <= 3600 {
		q.Set("duration", strconv.Itoa(seconds))
	}
	var hit record
	err := lib.query(ctx, "get", q, &hit)
	if err != nil && !errors.Is(err, noMatch) {
		return Document{}, err
	}
	if hit.Instrumental {
		return Document{}, errors.New("Instrumental track")
	}
	if hit.SyncedLyrics != "" {
		return hit.document()
	}
	q.Del("album_name")
	q.Del("duration")
	var matches []record
	if err := lib.query(ctx, "search", q, &matches); err != nil {
		return Document{}, err
	}
	best := math.Inf(1)
	for _, candidate := range matches {
		if candidate.SyncedLyrics == "" || candidate.Instrumental ||
			!strings.EqualFold(strings.TrimSpace(candidate.TrackName), q.Get("track_name")) ||
			!strings.EqualFold(strings.TrimSpace(candidate.ArtistName), q.Get("artist_name")) {
			continue
		}
		diff := math.Abs(candidate.Duration - track.Duration.Seconds())
		if track.Duration > 0 && diff > 5 || diff >= best {
			continue
		}
		hit, best = candidate, diff
	}
	if hit.SyncedLyrics == "" {
		return Document{}, noMatch
	}
	return hit.document()
}

func (r record) document() (Document, error) {
	sheet, err := Parse(strings.NewReader(r.SyncedLyrics))
	return Document{sheet, "LRCLIB"}, err
}

func (lib *Library) query(ctx context.Context, endpoint string, q url.Values, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://lrclib.net/api/"+endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Moonrail v0.1.0 (https://github.com/austiecodes/moonrail)")

	lib.mu.Lock()
	defer lib.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	limited := errors.New("LRCLIB is busy. Try again later.")
	if time.Now().Before(lib.retryAfter) {
		return limited
	}
	resp, err := lib.client.Do(req)
	if err != nil {
		return errors.New("Cannot reach LRCLIB. Check your connection.")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return noMatch
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		seconds, err := strconv.ParseInt(resp.Header.Get("Retry-After"), 10, 32)
		if err != nil || seconds <= 0 {
			lib.retryAfter = time.Now().Add(defaultRetryAfter)
			return limited
		}
		lib.retryAfter = time.Now().Add(time.Duration(seconds) * time.Second)
		return limited
	case http.StatusOK:
	default:
		return fmt.Errorf("LRCLIB returned HTTP %d", resp.StatusCode)
	}
	if err := json.UnmarshalRead(io.LimitReader(resp.Body, maxDocumentSize), result); err != nil {
		return errors.New("Invalid LRCLIB response")
	}
	return nil
}
