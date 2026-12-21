package cuesynth

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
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
	ticks := beatTicks(m, true, 3.5, WoodblockSet())
	var bars int
	for i, tk := range ticks[:8] {
		if tk.slot == 0 {
			bars++
		}
		if math.Abs(tk.time-float64(i)*0.25) > 1e-6 {
			t.Fatal(i, tk.time)
		}
	}
	if bars != 2 || ticks[0].slot != 0 || ticks[7].slot != 0 || ticks[1].slot == 0 {
		t.Fatal(bars)
	}
}

func TestBeatTicksNeverSlowerThanAQuarter(t *testing.T) {
	m := sigMap(chartfile.Signature{Tick: 0, Num: 2, Den: 2})
	ticks := beatTicks(m, true, 2.0, WoodblockSet())
	// 2/2: ticks on quarter notes, 0.5 s apart; the first of each 4-quarter bar is the bar sound.
	if len(ticks) < 4 || math.Abs(ticks[1].time-0.5) > 1e-6 || ticks[0].slot != 0 || ticks[1].slot == 0 {
		t.Fatalf("%+v", ticks[:2])
	}
}

func TestBeatTicksChartBased(t *testing.T) {
	m := sigMap(chartfile.Signature{Tick: 0, Num: 4, Den: 4})
	m.Bars = []int{0, 1920, 3840}
	ticks := beatTicks(m, false, 4.0, WoodblockSet())
	if len(ticks) != 9 || ticks[0].slot != 0 || ticks[1].slot == 0 || ticks[4].slot != 0 || ticks[8].slot != 0 {
		t.Fatalf("%d %+v", len(ticks), ticks)
	}
}

func TestScheduleBeatTicks(t *testing.T) {
	m := sigMap(chartfile.Signature{Tick: 0, Num: 4, Den: 4})
	s := DefaultSettings()
	bank := NewBank(9, true, 0.3, false)
	plays := ScheduleBeatTicks(m, s, bank, 1.0, 3.0)
	if len(plays) != 5 || plays[0].Start != 1.0 {
		t.Fatal(len(plays))
	}
	sounds := s.tickSounds().sounds
	if plays[2].Sound != sounds[0] || plays[0].Sound != sounds[1] {
		t.Fatal("the first beat of a bar is the bar sound") // beats at 1.0, 1.5, 2.0 (bar), 2.5, 3.0
	}
	s.BeatTicks = false
	if ScheduleBeatTicks(m, s, bank, 0, 10) != nil {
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

func slots(ticks []tick) string {
	out := make([]byte, len(ticks))
	for i, t := range ticks {
		out[i] = byte('A' + t.slot)
	}
	return string(out)
}

func setWith(lines string) *TickSet { return ParseTickSet("test", lines) }

func TestTickPatternPerSignature(t *testing.T) {
	set := setWith("4/4=ABCB\n7/8=ABCBCBC\n")
	m := sigMap(chartfile.Signature{Tick: 0, Num: 4, Den: 4}, chartfile.Signature{Tick: 3840, Num: 7, Den: 8})
	// Two bars of 4/4 (2 s each at 120 BPM), then 7/8 bars of 1.75 s.
	got := slots(beatTicks(m, true, 7.5, set))
	if got[:8] != "ABCBABCB" || got[8:15] != "ABCBCBC" || got[15:22] != "ABCBCBC" {
		t.Fatal(got)
	}
}

func TestTickPatternChartBased(t *testing.T) {
	set := setWith("4/4=ABCD\n")
	m := sigMap(chartfile.Signature{Tick: 0, Num: 4, Den: 4})
	m.Bars = []int{0, 1920, 3840}
	if got := slots(beatTicks(m, false, 4.0, set)); got != "ABCDABCDA" {
		t.Fatal(got)
	}
}

func TestTickPatternRestAndCycle(t *testing.T) {
	set := setWith("4/4=A-B-\n3/4=AB\n")
	m := sigMap(chartfile.Signature{Tick: 0, Num: 4, Den: 4}, chartfile.Signature{Tick: 3840, Num: 3, Den: 4})
	// A dash has no tick at all, and a pattern shorter than the bar starts again.
	ticks := beatTicks(m, true, 6.4, set)
	if got := slots(ticks); got != "ABABABAAB" {
		t.Fatal(got)
	}
	if math.Abs(ticks[1].time-1.0) > 1e-6 {
		t.Fatal("the rest keeps its place:", ticks[1].time)
	}
}

func TestTickDefaultIsABBBWithNoPatterns(t *testing.T) {
	set := WoodblockSet()
	for count, want := range []int{0, 1, 1, 1, 1, 1, 1} {
		if got := set.SlotAt(7, 8, count); got != want {
			t.Fatal(count, got)
		}
	}
	set.Default = "AB"
	if set.SlotAt(5, 4, 2) != 0 || set.SlotAt(5, 4, 3) != 1 {
		t.Fatal("a default shorter than the bar starts again")
	}
}

func TestTickSetFileRoundTrip(t *testing.T) {
	set := setWith("wave=Square\nms=30\nvolume=-3\nrelative=-6\nA=frequency hz=900 db=-9\nB=sample file=my click.wav\nC=frequency\nD=frequency hz=440\ndefault=AB\n7/8=ABCBCBC\n12/8=A--B--A--B--\nbad=ABC\n5/4=XYZ\n")
	if set.Wave != "square" || set.Ms != 30 || set.Sounds[0] != (TickSound{false, 900, ""}) || set.Volume != -3 || set.Relative != -6 || set.Sounds[1].File != "my click.wav" || !set.Sounds[1].Sample {
		t.Fatalf("%+v %s %v", set.Sounds, set.Wave, set.Ms)
	}
	if set.Default != "AB" || set.Patterns["7/8"] != "ABCBCBC" || set.Patterns["12/8"] != "A--B--A--B--" || len(set.Patterns) != 2 {
		t.Fatalf("%+v", set.Patterns)
	}
	again := ParseTickSet("test", set.Text())
	if again.Text() != set.Text() || again.Sounds != set.Sounds || again.Wave != "square" || again.Ms != 30 {
		t.Fatalf("\n%s\n%s", again.Text(), set.Text())
	}
}

func TestTickSetFiles(t *testing.T) {
	dir := t.TempDir()
	if TickValidName("woodblock") || TickValidName("a/b") || TickValidName(" x") || !TickValidName("Reaper click (2)") {
		t.Fatal("names")
	}
	s := setWith("7/8=ABCBCBC\n")
	s.Name = "Odd time"
	if err := SaveTickSet(dir, s); err != nil {
		t.Fatal(err)
	}
	if names := TickNames(dir); len(names) != 1 || names[0] != "Odd time" {
		t.Fatal(names)
	}
	got, ok := LoadTickSet(dir, "Odd time")
	if !ok || got.Patterns["7/8"] != "ABCBCBC" {
		t.Fatal("load")
	}
	if w, ok := LoadTickSet(dir, "Gone"); ok || w.Name != TickBuiltin {
		t.Fatal("a missing set is the woodblock")
	}
}

func TestTickRenderSources(t *testing.T) {
	set := WoodblockSet()
	for _, src := range TickWaves {
		set.Wave = src
		set.Sounds[1] = TickSound{false, 700, ""}
		d := set.Render(1, "")
		if len(d) < 100 {
			t.Fatal(src, len(d))
		}
		peak := 0.0
		for _, v := range d {
			peak = math.Max(peak, math.Abs(v))
		}
		if peak < 0.2 || peak > 0.98 {
			t.Fatal(src, peak)
		}
	}
	// A sample that is not there falls back to the stock woodblock, never silence.
	set.Sounds[1] = TickSound{true, 0, "nothing.wav"}
	if d := set.Render(1, t.TempDir()); len(d) < 100 {
		t.Fatal("fallback")
	}
	set.Sounds[1] = TickSound{true, 0, "../x.wav"}
	if d := set.Render(1, t.TempDir()); len(d) < 100 {
		t.Fatal("path fallback")
	}
}

func TestTickSampleWav(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "Samples"), 0o755)
	// 200 samples of a 16 bit mono WAV at 22050 Hz, half scale.
	var data []byte
	for i := 0; i < 200; i++ {
		v := int16(16000)
		if i%2 == 1 {
			v = -16000
		}
		data = append(data, byte(v), byte(v>>8))
	}
	hdr := make([]byte, 44)
	copy(hdr, "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:], uint32(36+len(data)))
	copy(hdr[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(hdr[16:], 16)
	binary.LittleEndian.PutUint16(hdr[20:], 1)
	binary.LittleEndian.PutUint16(hdr[22:], 1)
	binary.LittleEndian.PutUint32(hdr[24:], 22050)
	binary.LittleEndian.PutUint32(hdr[28:], 44100)
	binary.LittleEndian.PutUint16(hdr[32:], 2)
	binary.LittleEndian.PutUint16(hdr[34:], 16)
	copy(hdr[36:], "data")
	binary.LittleEndian.PutUint32(hdr[40:], uint32(len(data)))
	if err := os.WriteFile(filepath.Join(dir, "Samples", "tick.wav"), append(hdr, data...), 0o644); err != nil {
		t.Fatal(err)
	}
	set := WoodblockSet()
	set.Sounds[2] = TickSound{true, 0, "tick.wav"}
	set.Relative = -6
	d := set.Render(2, dir)
	// 200 frames at 22050 Hz are about 400 frames at 44100 Hz, set to the sound's peak (-6 dB of 0.8).
	if len(d) < 390 || len(d) > 410 {
		t.Fatal(len(d))
	}
	peak := 0.0
	for _, v := range d[:len(d)-RATE/200] {
		peak = math.Max(peak, math.Abs(v))
	}
	if math.Abs(peak-0.8*math.Pow(10, -6.0/20)) > 0.01 {
		t.Fatal(peak)
	}
}

func TestBeatTickSoundSettingRead(t *testing.T) {
	dir := t.TempDir()
	if s := ReadSettings(dir); s.BeatTickSound != "woodblock" {
		t.Fatal("the woodblock by default")
	}
	writeCfg(t, dir, "[YargAccess]\nBeatTickSound = \"Odd time\"\n")
	s := ReadSettings(dir)
	if s.BeatTickSound != "Odd time" || s.TickDir != filepath.Join(dir, "UserData", "YargAccessBeatTicks") {
		t.Fatal(s.BeatTickSound, s.TickDir)
	}
}

func TestTickBarPlays(t *testing.T) {
	set := setWith("7/8=ABCBCBC\n")
	plays, end := set.BarPlays("", 7, 8, 120, 2)
	if len(plays) != 14 {
		t.Fatal(len(plays))
	}
	// 7/8 at 120 BPM: a tick on every eighth, 0.25 s apart, and a bar is 1.75 s.
	if math.Abs(plays[1].Start-plays[0].Start-0.25) > 1e-9 || math.Abs(plays[7].Start-plays[0].Start-1.75) > 1e-9 {
		t.Fatal(plays[0].Start, plays[1].Start, plays[7].Start)
	}
	if plays[0].Sound == plays[1].Sound || plays[1].Sound != plays[3].Sound || plays[2].Sound != plays[4].Sound || plays[0].Sound != plays[7].Sound {
		t.Fatal("A B C B C B C, twice")
	}
	if end < plays[13].Start || set.Text() == "" {
		t.Fatal(end)
	}
	if p, _ := set.BarPlays("", 0, 4, 120, 1); p != nil {
		t.Fatal("no such signature")
	}
	if p, e := set.SoundsPlays(""); len(p) != 4 || e <= p[3].Start {
		t.Fatal("four sounds in turn")
	}
}

func TestTickPatternText(t *testing.T) {
	set := WoodblockSet()
	if err := set.SetPatternText("7/8 = abcbcbc\r\n\r\n4/4=A-B-\n12/8=A--B--A--B--\n"); err != nil {
		t.Fatal(err)
	}
	if got := set.PatternText("\n"); got != "4/4=A-B-\n7/8=ABCBCBC\n12/8=A--B--A--B--\n" {
		t.Fatalf("%q", got)
	}
	for _, bad := range []string{"4/4", "four=AB", "4/4=AXB", "0/4=AB", "4/4=" + strings.Repeat("A", 33)} {
		if err := set.SetPatternText(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	if len(set.Patterns) != 3 {
		t.Fatal("a refused text changes nothing")
	}
}

func TestTickCloneAndSignatures(t *testing.T) {
	set := setWith("7/8=ABCBCBC\n4/4=ABBB\n12/8=A\n")
	c := set.Clone()
	c.Patterns["3/4"] = "AB"
	c.Sounds[0].Hz = 1
	if len(set.Patterns) != 3 || set.Sounds[0].Hz == 1 {
		t.Fatal("a clone shares nothing")
	}
	if got := strings.Join(set.Signatures(), " "); got != "4/4 7/8 12/8" {
		t.Fatal(got)
	}
}

func TestTickSharedWaveAndLength(t *testing.T) {
	set := setWith("wave=square\nms=40\nA=frequency hz=500\nB=frequency hz=500\n")
	a, b := set.Render(0, ""), set.Render(1, "")
	// Every frequency has the set's one wave and length: 40 ms at 44100 Hz.
	if len(a) != 1764 || len(b) != 1764 {
		t.Fatal(len(a), len(b))
	}
	set.Ms = 10
	if len(set.Render(0, "")) != 441 {
		t.Fatal("the length is the set's")
	}
	if set.Wave = "nonsense"; ParseTickSet("x", "wave=nonsense\n").Wave != "woodblock" {
		t.Fatal("an unknown wave is ignored")
	}
}

func TestTickGlobalVolumeAndRelative(t *testing.T) {
	set := setWith("wave=sine\nms=40\nvolume=-6\nrelative=-6\nA=frequency hz=500\nB=frequency hz=500\nC=frequency hz=500\n")
	peak := func(d []float64) float64 {
		p := 0.0
		for _, v := range d {
			p = math.Max(p, math.Abs(v))
		}
		return p
	}
	a, b, c := peak(set.Render(0, "")), peak(set.Render(1, "")), peak(set.Render(2, ""))
	// A is at the set's volume, B and C 6 dB under it.
	if math.Abs(a-0.8*math.Pow(10, -6.0/20)) > 0.01 || math.Abs(b-a*math.Pow(10, -6.0/20)) > 0.01 || math.Abs(b-c) > 0.001 {
		t.Fatal(a, b, c)
	}
	if got := ParseTickSet("x", set.Text()); got.Volume != -6 || got.Relative != -6 {
		t.Fatal(got.Volume, got.Relative)
	}
}
