package lyrics

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/austiecodes/moonrail/internal/player"
)

type Document struct {
	Sheet
	Source string
}

func Open(path string) (Document, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Document{}, err
	}
	if !info.Mode().IsRegular() {
		return Document{}, errors.New("select a regular lyrics file")
	}
	f, err := os.Open(path)
	if err != nil {
		return Document{}, err
	}
	defer f.Close()
	sheet, err := Parse(f)
	return Document{sheet, filepath.Base(path)}, err
}

type Library struct {
	directories []string
	mu          sync.Mutex
	retryAfter  time.Time
	client      *http.Client
}

func NewLibrary(dir string, fallback ...string) *Library {
	return &Library{directories: append([]string{dir}, fallback...), client: &http.Client{Timeout: 10 * time.Second}}
}

func (lib *Library) Find(ctx context.Context, track player.Track, online bool) (Document, error) {
	title, artist := strings.TrimSpace(track.Title), strings.TrimSpace(track.Artist)
	if title == "" || artist == "" {
		return Document{}, errors.New("missing title or artist")
	}
	names := []string{title + " - " + artist}
	if title != track.Title || artist != track.Artist {
		names = append(names, track.Title+" - "+track.Artist)
	}
	for _, dir := range lib.directories {
		for _, name := range names {
			for _, ext := range []string{".lrcx", ".lrc"} {
				path := filepath.Join(dir, strings.ReplaceAll(name, "/", ":")+ext)
				doc, err := Open(path)
				if !errors.Is(err, os.ErrNotExist) {
					return doc, err
				}
			}
		}
	}
	if !online {
		return Document{}, errors.New("No local lyrics. Open a file or turn on LRCLIB.")
	}
	return lib.lookup(ctx, track)
}
