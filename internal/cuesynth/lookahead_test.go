package cuesynth

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

func tempoMap(us ...int) *chartfile.TempoMap {
	m := &chartfile.TempoMap{Resolution: 480, Signatures: []chartfile.Signature{{Tick: 0, Num: 4, Den: 4}}}
	// 500000 us a beat until tick 4800, then the next tempo.
	m.Tempos = append(m.Tempos, chartfile.Tempo{Tick: 0, US: us[0]})
	if len(us) > 1 {
		m.Tempos = append(m.Tempos, chartfile.Tempo{Tick: 4800, US: us[1]})
	}
	m.Finish()
	return m
}

func closeTo(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestLookAheadMillisecondsTimesMultiplier(t *testing.T) {
	s := DefaultSettings()
	s.LookAheadCount = 3
	if got := s.Lead(10, false); !closeTo(got, 0.9) {
		t.Fatal(got)
	}
	s.DrumLookAheadCount = 2
	if got := s.Lead(10, true); !closeTo(got, 0.4) {
		t.Fatal(got)
	}
}

func TestLookAheadNoteValueFollowsTempo(t *testing.T) {
	s := DefaultSettings()
	s.Tempo = tempoMap(500000, 1000000) // 120 BPM, then 60 BPM
	s.LookAheadNote, s.LookAheadCount = "quarter", 2
	// At 120 BPM a quarter note is 0.5 s; two are a second.
	if got := s.Lead(s.Tempo.Time(2400), false); !closeTo(got, 1.0) {
		t.Fatal(got)
	}
	// At 60 BPM a quarter note is a second.
	if got := s.Lead(s.Tempo.Time(9600), false); !closeTo(got, 2.0) {
		t.Fatal(got)
	}
	// Across the change: 4 beats back from tick 5280 (1 beat after) crosses it.
	s.LookAheadNote, s.LookAheadCount = "quarter", 1
	if got := s.Lead(s.Tempo.Time(5280), false); !closeTo(got, 1.0) {
		t.Fatal(got)
	}
	// Before the first tick the first tempo carries on.
	s.LookAheadNote, s.LookAheadCount = "eighth", 1
	if got := s.Lead(s.Tempo.Time(120), false); !closeTo(got, 0.25) {
		t.Fatal(got)
	}
}

func TestLookAheadSettingsRead(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir, "[YargAccess]\nLookAheadNote = \"eighth\"\nLookAheadCount = \"3\"\nDrumLookAheadNote = \"250\"\nDrumLookAheadCount = \"9\"\n")
	s := ReadSettings(dir)
	if s.LookAheadNote != "eighth" || s.LookAheadCount != 3 || s.DrumLookAheadNote != "" || s.DrumLookAheadMs != 250 || s.DrumLookAheadCount != 1 {
		t.Fatalf("%+v", s)
	}
	if s.LeadText(false) != "3 eighth notes" || s.LeadText(true) != "250 millisecond" {
		t.Fatal(s.LeadText(false), s.LeadText(true))
	}
}

func writeCfg(t *testing.T, dir, cfg string) {
	os.MkdirAll(filepath.Join(dir, "UserData"), 0o755)
	if err := os.WriteFile(filepath.Join(dir, "UserData", "MelonPreferences.cfg"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
}
