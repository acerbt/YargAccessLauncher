package cuesynth

import (
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// 4/4 until tick 3840, then 3/4 until 8160, then 4/4 again, at 120 beats per minute (a beat is half a second).
func barChart() *chartfile.TempoMap {
	m := &chartfile.TempoMap{Resolution: 480,
		Tempos:     []chartfile.Tempo{{Tick: 0, US: 500000}},
		Signatures: []chartfile.Signature{{Tick: 0, Num: 4, Den: 4}, {Tick: 3840, Num: 3, Den: 4}, {Tick: 8160, Num: 4, Den: 4}}}
	m.Finish()
	return m
}

func barSettings(clip bool) *Settings {
	s := DefaultSettings()
	s.Tempo = barChart()
	s.LookAheadNote, s.DrumLookAheadNote = "bar", "bar"
	if clip {
		s.LargerBars = "clip"
	}
	return s
}

func TestBarLeadSameLength(t *testing.T) {
	s := barSettings(false)
	// A note on beat 2 of a 4/4 bar, the bar before is 4/4: one bar, four beats, two seconds.
	if got := s.Lead(s.Tempo.Time(1920+480), false); !closeTo(got, 2.0) {
		t.Fatal(got)
	}
	s.LookAheadCount = 2
	// Two bars back is before the first bar: it carries on at the first bar's length, so four seconds.
	if got := s.Lead(s.Tempo.Time(1920+480), false); !closeTo(got, 4.0) {
		t.Fatal(got)
	}
}

func TestBarLeadLongerBarCompressesOrKeepsSpacing(t *testing.T) {
	// Beat 2 of the first 4/4 bar after the 3/4 bars: the bar before is 3/4 (1440 ticks).
	at := 8160 + 480
	compress := barSettings(false)
	// Squeezed: 480 * 1440 / 1920 = 360 ticks into the 3/4 bar (6720), so 1560 ticks ahead = 1.625 s.
	if got := compress.Lead(compress.Tempo.Time(at), false); !closeTo(got, 1.625) {
		t.Fatal(got)
	}
	clip := barSettings(true)
	// Clip keeps the spacing: 480 ticks in, 1440 ticks ahead = 1.5 s.
	if got := clip.Lead(clip.Tempo.Time(at), false); !closeTo(got, 1.5) {
		t.Fatal(got)
	}
	// A shorter bar after a longer one keeps its spacing: beat 2 of the first 3/4 bar, 4/4 before.
	if got := compress.Lead(compress.Tempo.Time(3840+480), false); !closeTo(got, 2.0) {
		t.Fatal(got)
	}
}

func TestClipNotesTakesOutNotesThatDoNotFit(t *testing.T) {
	s := barSettings(true)
	mk := func(tick int, star, start, end bool) *chartfile.Note {
		return &chartfile.Note{Tick: tick, Frets: []int{0}, Star: star, StarStart: start, StarEnd: end, Time: s.Tempo.Time(tick)}
	}
	notes := []*chartfile.Note{
		mk(8160+480, false, false, false),  // offset 480 in the 4/4 after 3/4: fits
		mk(8160+1500, true, true, false),   // offset 1500 >= 1440: taken out, star start moves
		mk(8160+1700, true, false, true),   // taken out
		mk(10080+100, false, false, false), // the next 4/4 bar, same length as the bar before: fits
	}
	kept := s.ClipNotes(notes)
	if len(kept) != 2 || kept[0].Tick != 8640 || kept[1].Tick != 10180 {
		t.Fatal(len(kept))
	}
	// Compress takes nothing out, and no bar Look-ahead takes nothing out.
	if got := barSettings(false).ClipNotes(notes); len(got) != 4 {
		t.Fatal(len(got))
	}
	s.LookAheadNote = ""
	if got := s.ClipNotes(notes); len(got) != 4 {
		t.Fatal(len(got))
	}
}

func TestBarSettingsRead(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir, "[YargAccess]\nLookAheadNote = \"bar\"\nLookAheadCount = \"2\"\nLargerBars = \"clip\"\n")
	s := ReadSettings(dir)
	if s.LookAheadNote != "bar" || s.LookAheadCount != 2 || s.LargerBars != "clip" || s.LeadText(false) != "2 bars" {
		t.Fatalf("%+v", s)
	}
}
