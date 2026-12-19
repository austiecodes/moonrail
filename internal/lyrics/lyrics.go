package lyrics

import (
	"bufio"
	"cmp"
	"errors"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Line struct {
	At          time.Duration
	Text        string
	Translation string
}

type Sheet struct {
	Lines  []Line
	Offset time.Duration
}

func (s Sheet) At(position time.Duration) Line {
	return s.CueAt(position, 0).Line
}

type Cue struct {
	Line
	Next            string
	Elapsed, Length time.Duration
	Index           int
}

func (s Sheet) CueAt(position, duration time.Duration) Cue {
	at := position + s.Offset
	i := sort.Search(len(s.Lines), func(i int) bool { return s.Lines[i].At > at })
	c := Cue{Index: i - 1}
	if i > 0 {
		c.Line = s.Lines[i-1]
		c.Elapsed = at - c.At
	}
	if i < len(s.Lines) {
		c.Next = s.Lines[i].Text
		c.Length = c.Elapsed + s.Lines[i].At - at
	} else if i > 0 {
		c.Length = duration + s.Offset - c.At
	}
	return c
}

const maxSize = 4 << 20

var (
	stamp     = regexp.MustCompile(`^\[([0-9]{1,4}):([0-5]?[0-9])(?:[.:]([0-9]{1,3}))?\]`)
	wordStamp = regexp.MustCompile(`<[0-9]{1,4}:[0-5]?[0-9](?:[.:][0-9]{1,3})?>`)
	offsetTag = regexp.MustCompile(`(?i)^\[offset:\s*([+-]?[0-9]+)\]$`)
	noLyrics  = errors.New("no timed lyrics found")
)

func Parse(r io.Reader) (Sheet, error) {
	var sheet Sheet
	reader := &io.LimitedReader{R: r, N: maxSize + 1}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(nil, maxSize)
	byTime := make(map[time.Duration]int)
	for scanner.Scan() {
		text := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\uFEFF"))
		if !utf8.ValidString(text) {
			return Sheet{}, errors.New("lyrics must use UTF-8")
		}
		if match := offsetTag.FindStringSubmatch(text); match != nil {
			if n, err := strconv.ParseInt(match[1], 10, 32); err == nil {
				sheet.Offset = time.Duration(n) * time.Millisecond
			}
			continue
		}
		var times []time.Duration
		for {
			match := stamp.FindStringSubmatch(text)
			if match == nil {
				break
			}
			minutes, _ := strconv.Atoi(match[1])
			seconds, _ := strconv.Atoi(match[2])
			ms, _ := strconv.Atoi((match[3] + "000")[:3])
			times = append(times, time.Duration((minutes*60+seconds)*1000+ms)*time.Millisecond)
			text = strings.TrimSpace(text[len(match[0]):])
		}
		if len(times) == 0 {
			continue
		}
		var translation bool
		if tag, value, ok := strings.Cut(text, "]"); ok && strings.HasPrefix(tag, "[") {
			switch {
			case tag == "[tr" || strings.HasPrefix(tag, "[tr:"):
				text, translation = value, true
			case tag == "[tt", tag == "[synchronized-timing", tag == "[rom", strings.HasPrefix(tag, "[rom:"):
				continue
			}
		}
		text = strings.TrimSpace(wordStamp.ReplaceAllString(text, ""))
		for _, at := range times {
			i, found := byTime[at]
			if !found {
				i = len(sheet.Lines)
				byTime[at] = i
				sheet.Lines = append(sheet.Lines, Line{At: at})
			}
			line := &sheet.Lines[i]
			if !translation && line.Text == "" {
				line.Text = text
			} else if text != line.Text && line.Translation == "" {
				line.Translation = text
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return Sheet{}, err
	}
	if reader.N <= 0 {
		return Sheet{}, errors.New("lyrics exceed 4 MiB")
	}
	if !slices.ContainsFunc(sheet.Lines, func(l Line) bool { return l.Text != "" }) {
		return Sheet{}, noLyrics
	}
	slices.SortFunc(sheet.Lines, func(a, b Line) int { return cmp.Compare(a.At, b.At) })
	return sheet, nil
}
