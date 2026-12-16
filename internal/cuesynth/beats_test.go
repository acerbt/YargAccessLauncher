package cuesynth

import (
	"math"
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

func sigMap(sigs ...chartfile.Signature) *chartfile.TempoMap {
	m := &chartfile.TempoMap{Resolution: 480, Tempos: []chartfile.Tempo{{Tick: 0, US: 500000}}, Signatures: sigs}
	m.Finish()
	return m
}

func TestBeatTicksBySignatureSevenEight(t *testing.T) {
	m := sigMap(chartfile.Signature{Tick: 0, Num: 7, Den: 8})
	// 7/8 at 120 BPM: a bar is 1680 ticks and ticks fall every eighth note (240 ticks), seven to a bar.
	ticks := beatTicks(m, true, 3.5, nil)
	var bars int
	for i, tk := range ticks[:8] {
		if tk.letter == 0 {
			bars++
		}
		if math.Abs(tk.time-float64(i)*0.25) > 1e-6 {
			t.Fatal(i, tk.time)
		}
	}
	if bars != 2 || ticks[0].letter != 0 || ticks[7].letter != 0 || ticks[1].letter != 1 {
		t.Fatal(bars)
	}
}

func TestBeatTicksNeverSlowerThanAQuarter(t *testing.T) {
	m := sigMap(chartfile.Signature{Tick: 0, Num: 2, Den: 2})
	ticks := beatTicks(m, true, 2.0, nil)
	// 2/2: ticks on quarter notes, 0.5 s apart; the first of each 4-quarter bar is the bar sound.
	if len(ticks) < 4 || math.Abs(ticks[1].time-0.5) > 1e-6 || ticks[0].letter != 0 || ticks[1].letter != 1 {
		t.Fatalf("%+v", ticks[:2])
	}
}

func TestBeatTicksChartBased(t *testing.T) {
	m := sigMap(chartfile.Signature{Tick: 0, Num: 4, Den: 4})
	m.Bars = []int{0, 1920, 3840}
	ticks := beatTicks(m, false, 4.0, nil)
	if len(ticks) != 9 || ticks[0].letter != 0 || ticks[1].letter != 1 || ticks[4].letter != 0 || ticks[8].letter != 0 {
		t.Fatalf("%d %+v", len(ticks), ticks)
	}
}

func TestScheduleBeatTicks(t *testing.T) {
	m := sigMap(chartfile.Signature{Tick: 0, Num: 4, Den: 4})
	s := DefaultSettings()
	plays := ScheduleBeatTicks(m, s, 1.0, 3.0)
	if len(plays) != 5 || plays[0].Start != 1.0 {
		t.Fatal(len(plays))
	}
	if plays[2].Sound == plays[0].Sound || plays[1].Sound != plays[0].Sound {
		t.Fatal("the first beat of a bar is the bar sound") // beats at 1.0, 1.5, 2.0 (bar), 2.5, 3.0
	}
	s.BeatTicks = false
	if ScheduleBeatTicks(m, s, 0, 10) != nil {
		t.Fatal("Beat Ticks off")
	}
}

func TestBeatSettingsRead(t *testing.T) {
	dir := t.TempDir()
	if s := ReadSettings(dir); !s.BeatTicks || s.BeatBySignature {
		t.Fatal("Beat Ticks are on by default, chart based")
	}
	writeCfg(t, dir, "[YargAccess]\nBeatTicks = false\nBeatTickInterval = \"signature\"\n")
	if s := ReadSettings(dir); s.BeatTicks || !s.BeatBySignature {
		t.Fatal("off, by signature")
	}
}
