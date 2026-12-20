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

// 4/4 with one odd bar: bars of 1920 ticks, the odd one at tick 7680 (4 bars in).
func oddChart(num, den int) *chartfile.TempoMap {
	m := &chartfile.TempoMap{Resolution: 480,
		Tempos: []chartfile.Tempo{{Tick: 0, US: 500000}},
		Signatures: []chartfile.Signature{{Tick: 0, Num: 4, Den: 4}, {Tick: 7680, Num: num, Den: den},
			{Tick: 7680 + barLength(num, den, 480), Num: 4, Den: 4}}}
	m.Finish()
	return m
}

func oddSettings(num, den, count int, clip bool) *Settings {
	s := DefaultSettings()
	s.Tempo = oddChart(num, den)
	s.LookAheadNote, s.DrumLookAheadNote, s.LookAheadCount = "bar", "bar", count
	if clip {
		s.LargerBars = "clip"
	}
	return s
}

// A note's sound is played at its tick less the look-ahead.
func cueTick(s *Settings, tick int) float64 {
	return float64(s.Tempo.TickAt(s.Tempo.Time(tick) - s.Lead(s.Tempo.Time(tick), false)))
}

func TestOneOffBarKeepsMainLookAhead(t *testing.T) {
	for _, odd := range [][2]int{{3, 4}, {5, 4}, {2, 4}, {6, 8}, {6, 4}, {12, 8}, {3, 2}} {
		for _, count := range []int{1, 2} {
			for _, clip := range []bool{false, true} {
				s := oddSettings(odd[0], odd[1], count, clip)
				// The sounds are in the notes' order, none squeezed together or played at the same moment,
				// and no note is clipped.
				prev := -1e9
				for tick := 3840; tick < 7680+4*1920; tick += 120 {
					c := cueTick(s, tick)
					if c <= prev {
						t.Fatalf("%d/%d count %d clip %v: the sound of tick %d at %v is not after %v", odd[0], odd[1], count, clip, tick, c, prev)
					}
					prev = c
					if s.barClips(tick, count) {
						t.Fatalf("%d/%d count %d: tick %d is clipped", odd[0], odd[1], count, tick)
					}
				}
			}
		}
	}
}

func TestOneOffBarLeadIsMainBarLength(t *testing.T) {
	s := oddSettings(5, 4, 1, false)
	// The 5/4 bar is 2400 ticks; a note in it plays one 4/4 bar (1920 ticks, 2 s) ahead, not squeezed.
	if got := s.Lead(s.Tempo.Time(7680+2000), false); !closeTo(got, 2.0) {
		t.Fatal(got)
	}
	// So does a note in the 4/4 bar after it.
	if got := s.Lead(s.Tempo.Time(7680+2400+960), false); !closeTo(got, 2.0) {
		t.Fatal(got)
	}
	// Three bars on, the usual look-ahead of the bar before.
	if got := s.Lead(s.Tempo.Time(7680+2400+3*1920+960), false); !closeTo(got, 2.0) {
		t.Fatal(got)
	}
	s3 := oddSettings(3, 4, 1, false)
	// A 4/4 bar after a 3/4 one plays the main bar ahead, where it used to be squeezed into the 3/4 bar.
	if got := s3.Lead(s3.Tempo.Time(7680+1440+960), false); !closeTo(got, 2.0) {
		t.Fatal(got)
	}
}

func TestOneOffBarNeedsMatchingBeat(t *testing.T) {
	// A 7/8 bar is 3.5 beats of a song in 4/4, so it is not one: the 4/4 bar after it is squeezed as before.
	for _, odd := range [][2]int{{7, 8}, {15, 16}} {
		s := oddSettings(odd[0], odd[1], 1, false)
		l := barLength(odd[0], odd[1], 480)
		if got := s.Lead(s.Tempo.Time(7680+l+960), false); closeTo(got, 2.0) {
			t.Fatalf("a %d/%d bar was taken for a one-off bar", odd[0], odd[1])
		}
	}
	// Two odd bars in a row are not one-off bars.
	m := &chartfile.TempoMap{Resolution: 480, Tempos: []chartfile.Tempo{{Tick: 0, US: 500000}},
		Signatures: []chartfile.Signature{{Tick: 0, Num: 4, Den: 4}, {Tick: 7680, Num: 3, Den: 4}, {Tick: 7680 + 2880, Num: 4, Den: 4}}}
	m.Finish()
	d := DefaultSettings()
	d.Tempo, d.LookAheadNote, d.LookAheadCount = m, "bar", 1
	if _, one := d.oneOff(d.tallied(7680), barOf(d.tallied(7680), 7680+1440), 1); one {
		t.Fatal("two odd bars in a row were taken for one")
	}
}

func TestSmartBarsOffHandlesOneOffBarAsBefore(t *testing.T) {
	s := oddSettings(3, 4, 1, false)
	s.SmartBars = false
	// A 4/4 bar after a single 3/4 bar is squeezed into it again: beat 3 of the bar, 960 ticks in, is
	// 960*1440/1920 = 720 ticks into the 3/4 bar, 1680 ticks ahead = 1.75 s.
	if got := s.Lead(s.Tempo.Time(7680+1440+960), false); !closeTo(got, 1.75) {
		t.Fatal(got)
	}
	s.LargerBars = "clip"
	if !s.barClips(7680+1440+1500, 1) {
		t.Fatal("Clip no longer clips with Smart Bar Handling off")
	}
}

func TestSmartBarsReadFromConfig(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir, "[YargAccess]\nSmartBars = false\n")
	if ReadSettings(dir).SmartBars {
		t.Fatal("SmartBars = false was not read")
	}
	writeCfg(t, dir, "[YargAccess]\nLargerBars = \"clip\"\n")
	if !ReadSettings(dir).SmartBars {
		t.Fatal("SmartBars is on when it is not in the file")
	}
}

// A song in 7/8 with one 4/4 bar: 4/4 is 8/8, a whole number of eighths, so it is a one-off bar. A 5/4 bar in 7/8 is
// 10/8, also whole. A 7/8 song with a 15/16 bar is not (15/16 is 7.5 eighths).
func TestOneOffBarInSevenEight(t *testing.T) {
	chart := func(num, den int) *Settings {
		m := &chartfile.TempoMap{Resolution: 480, Tempos: []chartfile.Tempo{{Tick: 0, US: 500000}},
			Signatures: []chartfile.Signature{{Tick: 0, Num: 7, Den: 8}, {Tick: 6720, Num: num, Den: den},
				{Tick: 6720 + barLength(num, den, 480), Num: 7, Den: 8}}}
		m.Finish()
		s := DefaultSettings()
		s.Tempo, s.LookAheadNote, s.LookAheadCount = m, "bar", 1
		return s
	}
	for _, odd := range [][2]int{{4, 4}, {5, 4}} {
		s := chart(odd[0], odd[1])
		l := barLength(odd[0], odd[1], 480)
		// The 7/8 bar after the odd one plays a 7/8 bar (1680 ticks, 1.75 s) ahead.
		if got := s.Lead(s.Tempo.Time(6720+l+840), false); !closeTo(got, 1.75) {
			t.Fatalf("%d/%d in 7/8: %v", odd[0], odd[1], got)
		}
	}
	s := chart(15, 16)
	l := barLength(15, 16, 480)
	if _, one := s.oneOff(s.tallied(6720), barOf(s.tallied(6720), 6720+l+840)-1, 1); one {
		t.Fatal("a 15/16 bar was taken for a one-off bar in 7/8")
	}
}
