package main

import (
	_ "embed"
	"log"

	"github.com/austiecodes/moonrail/internal/app"
)

//go:embed testdata/preview.lrcx
var sampleLyrics string

func main() {
	if err := app.Run(sampleLyrics); err != nil {
		log.Fatal(err)
	}
}
