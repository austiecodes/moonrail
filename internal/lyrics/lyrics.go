package lyrics

import (
	"bufio"
	"bytes"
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

const (
	maxDocumentSize = 4 << 20
	timePattern     = `[0-9]{1,4}:[0-5]?[0-9](?:[.:][0-9]{1,3})?`
)

var (
	stamp     = regexp.MustCompile(`^\[` + timePattern + `\]`)
	wordStamp = regexp.MustCompile(`<` + timePattern + `>`)
	offsetTag = regexp.MustCompile(`(?i)^\[offset:\s*([+-]?[0-9]+)\]$`)
	noLyrics  = errors.New("no timed lyrics found")
)

func timestamp(value string) time.Duration {
	minutes, seconds, _ := strings.Cut(value, ":")
	var ms int
	if i := strings.IndexAny(seconds, ".:"); i >= 0 {
		ms, _ = strconv.Atoi((seconds[i+1:] + "000")[:3])
		seconds = seconds[:i]
	}
	m, _ := strconv.Atoi(minutes)
	s, _ := strconv.Atoi(seconds)
	return time.Duration(m)*time.Minute + time.Duration(s)*time.Second + time.Duration(ms)*time.Millisecond
}

func Parse(r io.Reader) (Sheet, error) {
	var sheet Sheet
	reader := &io.LimitedReader{R: r, N: maxDocumentSize + 1}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(nil, maxDocumentSize)
	byTime := make(map[time.Duration]int)
	var times []time.Duration
	for scanner.Scan() {
		raw := bytes.TrimSpace(bytes.TrimPrefix(scanner.Bytes(), []byte("\uFEFF")))
		if !utf8.Valid(raw) {
			return Sheet{}, errors.New("lyrics must use UTF-8")
		}
		if match := offsetTag.FindSubmatch(raw); match != nil {
			if n, err := strconv.ParseInt(string(match[1]), 10, 32); err == nil {
				sheet.Offset = time.Duration(n) * time.Millisecond
			}
			continue
		}
		times = times[:0]
		for len(raw) > 0 && raw[0] == '[' {
			match := stamp.Find(raw)
			if match == nil {
				break
			}
			times = append(times, timestamp(string(match[1:len(match)-1])))
			raw = bytes.TrimSpace(raw[len(match):])
		}
		if len(times) == 0 {
			continue
		}
		var translation bool
		if tag, value, ok := bytes.Cut(raw, []byte("]")); ok && bytes.HasPrefix(tag, []byte("[")) {
			key := string(tag)
			switch {
			case key == "[tr" || strings.HasPrefix(key, "[tr:"):
				raw, translation = value, true
			case key == "[tt", key == "[synchronized-timing", key == "[rom", strings.HasPrefix(key, "[rom:"):
				continue
			}
		}
		if bytes.IndexByte(raw, '<') >= 0 {
			raw = wordStamp.ReplaceAll(raw, nil)
		}
		text := string(bytes.TrimSpace(raw))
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
