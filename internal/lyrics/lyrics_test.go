package lyrics

import (
	"strings"
	"testing"
	"time"
)

func TestLineSelection(t *testing.T) {
	const lrc = "\uFEFF[ti:Title]\r\n[offset:+125]\r\n" +
		"[01:02.34][00:02.345]Chorus\n" +
		"[00:02.345][tt]<0,0><500>\n" +
		"[00:02.345][synchronized-timing]1:payload\n" +
		"[00:01.2][tr:fr]Bonjour\n[00:01.20]<00:01.20>Hello\n" +
		"[00:03]\n[00:65]Invalid\n"
	sheet, err := Parse(strings.NewReader(lrc))
	if err != nil || len(sheet.Lines) != 4 {
		t.Fatalf("Parse = %+v, %v", sheet, err)
	}
	for _, tc := range []struct {
		ms                int
		text, translation string
	}{
		{1074, "", ""},
		{1075, "Hello", "Bonjour"},
		{2220, "Chorus", ""},
		{2875, "", ""},
		{62215, "Chorus", ""},
		{2219, "Hello", "Bonjour"},
	} {
		line := sheet.At(time.Duration(tc.ms) * time.Millisecond)
		if line.Text != tc.text || line.Translation != tc.translation {
			t.Errorf("at %d ms got %+v", tc.ms, line)
		}
	}
}

func TestInvalidLyrics(t *testing.T) {
	for _, input := range []string{"", "no timestamps", "[00:00.00]", "[00:01][tt]<0,0>", "[00:01]\xff", "[00:01]long\n" + strings.Repeat("x\n", maxSize/2)} {
		if _, err := Parse(strings.NewReader(input)); err == nil {
			t.Errorf("accepted invalid input of size %d", len(input))
		}
	}
}

func TestCueBoundaries(t *testing.T) {
	sheet, err := Parse(strings.NewReader("[offset:200]\n[00:01]One\n[00:03]Two\n[00:03][tr]Translation\n[00:05]\n[00:07]End"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ms, index  int
		text, next string
		remaining  int
	}{
		{100, -1, "", "One", 700},
		{800, 0, "One", "Two", 2000},
		{2900, 1, "Two", "", 1900},
		{4800, 2, "", "End", 2000},
		{7100, 3, "End", "", 900},
	} {
		cue := sheet.CueAt(time.Duration(tc.ms)*time.Millisecond, 8*time.Second)
		if cue.Index != tc.index || cue.Text != tc.text || cue.Next != tc.next || cue.Length-cue.Elapsed != time.Duration(tc.remaining)*time.Millisecond {
			t.Errorf("cue at %d = %+v", tc.ms, cue)
		}
	}
}
