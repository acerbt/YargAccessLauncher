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
	s.SmartBarMode = "off"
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

func TestSmartBarModeStrictNeedsTheSameDenominator(t *testing.T) {
	for _, c := range []struct {
		num, den int
		strict   bool
	}{{3, 4, true}, {5, 4, true}, {6, 4, true}, {6, 8, false}, {12, 8, false}} {
		for _, mode := range []string{"strict", "broad"} {
			s := oddSettings(c.num, c.den, 1, false)
			s.SmartBarMode = mode
			l := barLength(c.num, c.den, 480)
			// The 4/4 bar after the odd one plays a main bar (2 s) ahead when the rule applies.
			applies := closeTo(s.Lead(s.Tempo.Time(7680+l+960), false), 2.0)
			if want := mode == "broad" || c.strict; applies != want {
				t.Fatalf("%d/%d %s: applies %v, want %v", c.num, c.den, mode, applies, want)
			}
		}
	}
}

func TestSmartBarModeReadFromConfig(t *testing.T) {
	dir := t.TempDir()
	for text, want := range map[string]string{"off": "off", "strict": "strict", "broad": "broad", "nonsense": "broad"} {
		writeCfg(t, dir, "[YargAccess]\nSmartBarMode = \""+text+"\"\n")
		if got := ReadSettings(dir).SmartBarMode; got != want {
			t.Fatalf("%s read as %s", text, got)
		}
	}
	writeCfg(t, dir, "[YargAccess]\nLargerBars = \"clip\"\n")
	if got := ReadSettings(dir).SmartBarMode; got != "broad" {
		t.Fatal("Smart Bar Handling is not Broad when it is not in the file:", got)
	}
}

// stretchSettings is 4/4 at 120 beats per minute with n bars of num/den from tick 7680, then 4/4 again.
func stretchSettings(num, den, n, stretch int) *Settings {
	l := barLength(num, den, 480)
	m := &chartfile.TempoMap{Resolution: 480, Tempos: []chartfile.Tempo{{Tick: 0, US: 500000}},
		Signatures: []chartfile.Signature{{Tick: 0, Num: 4, Den: 4}, {Tick: 7680, Num: num, Den: den}, {Tick: 7680 + n*l, Num: 4, Den: 4}}}
	m.Finish()
	s := DefaultSettings()
	s.Tempo, s.LookAheadNote, s.LookAheadCount = m, "bar", 1
	s.SmartBarStretch = stretch
	return s
}

func TestSmartBarStretchTwoTakesTwoOddBarsInARow(t *testing.T) {
	l := barLength(7, 4, 480)
	// Stretch 1: two bars of 7/4 in a row are not one-off bars (as before), so a 4/4 bar after them is squeezed.
	s1 := stretchSettings(7, 4, 2, 1)
	if got := s1.Lead(s1.Tempo.Time(7680+2*l+960), false); closeTo(got, 2.0) {
		t.Fatal("two odd bars were taken for one at stretch 1")
	}
	// Stretch 2: every bar of the stretch, and the bar after it, plays one main bar (2 s) ahead.
	s2 := stretchSettings(7, 4, 2, 2)
	for _, at := range []int{7680 + 1000, 7680 + l + 1000, 7680 + 2*l + 960} {
		if got := s2.Lead(s2.Tempo.Time(at), false); !closeTo(got, 2.0) {
			t.Fatalf("tick %d: lead %v", at, got)
		}
	}
	// Three odd bars in a row are still left to Larger Bar Handling at stretch 2.
	s3 := stretchSettings(7, 4, 3, 2)
	if got := s3.Lead(s3.Tempo.Time(7680+3*l+960), false); closeTo(got, 2.0) {
		t.Fatal("three odd bars were taken for a stretch at stretch 2")
	}
}

func TestSmartBarStretchKeepsTheBeatRule(t *testing.T) {
	// Two bars of 7/8 are not whole beats of a song in 4/4, so stretch 2 does not take them either.
	l := barLength(7, 8, 480)
	s := stretchSettings(7, 8, 2, 2)
	if got := s.Lead(s.Tempo.Time(7680+2*l+960), false); closeTo(got, 2.0) {
		t.Fatal("two 7/8 bars were taken for a stretch")
	}
}

func TestSmartBarStretchReadFromConfig(t *testing.T) {
	for text, want := range map[string]int{"1": 1, "2": 2, "3": 1, "x": 1} {
		dir := t.TempDir()
		writeCfg(t, dir, "[YargAccess]\nSmartBarStretch = \""+text+"\"\n")
		if got := ReadSettings(dir).SmartBarStretch; got != want {
			t.Fatalf("%q: got %d, want %d", text, got, want)
		}
	}
	if got := ReadSettings(t.TempDir()).SmartBarStretch; got != 1 {
		t.Fatalf("default %d", got)
	}
}
