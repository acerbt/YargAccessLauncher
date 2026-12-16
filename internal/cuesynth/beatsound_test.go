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

func letters(p *BeatProfile, num, den, n int) string {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		l := p.Letter(num, den, i)
		if l < 0 {
			sb.WriteByte('-')
		} else {
			sb.WriteByte(byte('A' + l))
		}
	}
	return sb.String()
}

func TestDefaultPatternExtends(t *testing.T) {
	p := BeatPreset("woodblock")
	// 4/4 is ABBB; a longer bar is filled out with Bs, a shorter one cut off.
	for _, c := range []struct {
		num, den, n int
		want        string
	}{{4, 4, 4, "ABBB"}, {6, 4, 6, "ABBBBB"}, {3, 4, 3, "ABB"}, {2, 4, 2, "AB"}, {7, 8, 7, "ABBBBBB"}} {
		if got := letters(p, c.num, c.den, c.n); got != c.want {
			t.Fatal(c.num, c.den, got, c.want)
		}
	}
}

func TestOwnPatternRepeatsAndMultiplier(t *testing.T) {
	p := ParseBeatProfile("pattern 6/8 ABC x2\npattern 4/4 A-BB\n")
	if got := letters(p, 6, 8, 7); got != "ABCABCA" {
		t.Fatal(got)
	}
	if p.MultiplierFor(6, 8) != 2 || p.MultiplierFor(4, 4) != 1 || p.MultiplierFor(5, 4) != 1 {
		t.Fatal("multipliers")
	}
	if got := letters(p, 4, 4, 4); got != "A-BB" {
		t.Fatal(got)
	}
	// A time signature without its own pattern uses the default.
	if got := letters(p, 5, 4, 5); got != "ABBBB" {
		t.Fatal(got)
	}
}

func TestPatternsPlayInSongTicks(t *testing.T) {
	p := ParseBeatProfile("pattern 4/4 ABCD x1\n")
	m := sigMap(chartfile.Signature{Tick: 0, Num: 4, Den: 4})
	ticks := beatTicks(m, true, 4.1, p)
	for i, want := range []int{0, 1, 2, 3, 0, 1, 2, 3} {
		if ticks[i].letter != want || math.Abs(ticks[i].time-float64(i)*0.5) > 1e-6 {
			t.Fatal(i, ticks[i])
		}
	}
	// A multiplier of 2 puts two ticks in each count: eighth notes at 120 BPM.
	p = ParseBeatProfile("pattern 4/4 ABCD x2\n")
	ticks = beatTicks(m, true, 2.0, p)
	if len(ticks) < 5 || math.Abs(ticks[1].time-0.25) > 1e-6 || ticks[1].letter != 1 {
		t.Fatalf("%+v", ticks[:4])
	}
	// 1/2: one tick in every two counts; the next bar starts the pattern again.
	p = ParseBeatProfile("pattern 4/4 AB x1/2\n")
	ticks = beatTicks(m, true, 4.1, p)
	if math.Abs(ticks[1].time-1.0) > 1e-6 || ticks[2].letter != 0 || math.Abs(ticks[2].time-2.0) > 1e-6 {
		t.Fatalf("%+v", ticks[:4])
	}
	// A silent count has no play.
	s := DefaultSettings()
	s.Beat = ParseBeatProfile("pattern 4/4 A-B-\n")
	s.BeatBySignature = true
	m4 := sigMap(chartfile.Signature{Tick: 0, Num: 4, Den: 4})
	if n := len(ScheduleBeatTicks(m4, s, 0, 1.9)); n != 2 {
		t.Fatal(n)
	}
}

func TestBeatFileRoundTrip(t *testing.T) {
	p := BeatPreset("square")
	p.Wave, p.LengthMs, p.VolumeDb, p.RelativeDb, p.Envelope = "sinesquare", 22.5, -4, -7.5, "decay"
	p.Ticks[2] = BeatTick{Sample: "clap click.wav"}
	p.Ticks[3].Hz = 333.5
	p.Default = BeatPattern{"A-BB", 2}
	p.SetSignature("6/8", BeatPattern{"ABBCBB", 1})
	p.SetSignature("7/8", BeatPattern{"ABCABCA", 0.5})
	p.SetSignature("6/8", BeatPattern{"ABBABB", 1})
	got := ParseBeatProfile(p.Describe())
	if got.Describe() != p.Describe() {
		t.Fatal(got.Describe(), p.Describe())
	}
	if got.Envelope != "decay" || got.Wave != "sinesquare" || got.Ticks[2].Sample != "clap click.wav" || got.Ticks[3].Hz != 333.5 || len(got.Signatures) != 2 || got.Signatures[0].Letters != "ABBABB" {
		t.Fatalf("%+v", got)
	}
	got.RemoveSignature("6/8")
	if len(got.Signatures) != 1 || got.Signatures[0].Sig != "7/8" {
		t.Fatal("remove")
	}
	dir := t.TempDir()
	if err := p.Save(dir); err == nil {
		t.Fatal("a profile with no name cannot be saved")
	}
	p.Name = "My sound"
	if err := p.Save(dir); err != nil {
		t.Fatal(err)
	}
	if s := ReadSettings(dir); s.Beat.Wave != "woodblock" {
		t.Fatal("no setting: the woodblock")
	}
	writeCfg(t, dir, "[YargAccess]\nBeatTickSound = \"file:My sound\"\n")
	if s := ReadSettings(dir); s.Beat.Wave != "sinesquare" || s.BeatSampleDir != filepath.Join(dir, "UserData", "YargAccessBeatSamples") {
		t.Fatalf("%+v", s.Beat)
	}
	writeCfg(t, dir, "[YargAccess]\nBeatTickSound = \"hihat\"\n")
	if s := ReadSettings(dir); s.Beat.Wave != "noise" {
		t.Fatal("preset")
	}
}

func TestBeatFileClampsAndSkips(t *testing.T) {
	p := ParseBeatProfile("wave bogus\nlength 9999\nvolume -500\nrelative 99\nA 5\nB sample ..\\x.wav\nC sample sub/x.wav\nD 99999\npattern 3/4 xyz\npattern 5/4 q\n")
	if p.Wave != "square" || p.LengthMs != 250 || p.VolumeDb != -60 || p.RelativeDb != 6 {
		t.Fatalf("%+v", p)
	}
	if p.Ticks[0].Hz != 20 || p.Ticks[3].Hz != 20000 || p.Ticks[1].Sample != "" || p.Ticks[2].Sample != "" {
		t.Fatalf("%+v", p.Ticks)
	}
	if len(p.Signatures) != 0 {
		t.Fatal("patterns with no letters are skipped:", p.Signatures)
	}
	if ParseBeatProfile("pattern default A x100").Default.Multiplier != 8 {
		t.Fatal("multiplier clamp")
	}
}

func peakOf(d []float64) float64 {
	m := 0.0
	for _, v := range d {
		m = math.Max(m, math.Abs(v))
	}
	return m
}

func TestBeatSoundsLevelsAndWaves(t *testing.T) {
	for _, id := range BeatTemplateIDs {
		p := BeatPreset(id)
		s := p.Sounds("")
		gain := math.Pow(10, p.GainOf(1)/20)
		if math.Abs(peakOf(s[0].Samples)-0.8) > 0.01 || math.Abs(peakOf(s[1].Samples)-0.8*gain) > 0.01 {
			t.Fatal(id, peakOf(s[0].Samples), peakOf(s[1].Samples))
		}
		if p.Sounds("") != s {
			t.Fatal("made once")
		}
	}
	// The original woodblock: the bar tick is 1050 Hz at 0.8, the beat 700 Hz at 0.55.
	w := BeatPreset("woodblock").Sounds("")
	want0, want1 := woodblock(1050, 0.8, 64), woodblock(700, 0.55, 63)
	if len(w[0].Samples) != len(want0) || len(w[1].Samples) != len(want1) {
		t.Fatal("length")
	}
	for i := range want1 {
		if math.Abs(w[1].Samples[i]-want1[i]) > 0.01 {
			t.Fatal("beat differs at", i)
		}
	}
	// A square tick is hard-edged: every sample of its first cycle is at the same height, not rounded.
	sq := beatWave("square", 800, 0.05, 0.8, false)
	if math.Abs(math.Abs(sq[40])-math.Abs(sq[41])) > 0.05 {
		t.Fatal("square")
	}
	// A hard square carries far more high-frequency energy than a sine at the same pitch: its jumps show in the
	// second difference.
	edge := func(d []float64) float64 {
		var e float64
		for i := 2; i < 600 && i < len(d); i++ {
			x := d[i] - 2*d[i-1] + d[i-2]
			e += x * x
		}
		return e
	}
	if edge(sq) < edge(beatWave("sine", 800, 0.05, 0.8, false))*50 {
		t.Fatal("a square should have far more edge than a sine")
	}
}

func writeWav(t *testing.T, path string, ch, rate, bits int, samples []float64, float bool) {
	t.Helper()
	bytes := bits / 8
	var data []byte
	for _, v := range samples {
		for c := 0; c < ch; c++ {
			switch {
			case float:
				data = binary.LittleEndian.AppendUint32(data, math.Float32bits(float32(v)))
			case bytes == 2:
				data = binary.LittleEndian.AppendUint16(data, uint16(int16(v*32767)))
			case bytes == 3:
				n := int32(v * 8388607)
				data = append(data, byte(n), byte(n>>8), byte(n>>16))
			default:
				data = append(data, byte(128+v*127))
			}
		}
	}
	tag := 1
	if float {
		tag = 3
	}
	h := []byte("RIFF")
	h = binary.LittleEndian.AppendUint32(h, uint32(36+len(data)))
	h = append(h, "WAVEfmt "...)
	h = binary.LittleEndian.AppendUint32(h, 16)
	h = binary.LittleEndian.AppendUint16(h, uint16(tag))
	h = binary.LittleEndian.AppendUint16(h, uint16(ch))
	h = binary.LittleEndian.AppendUint32(h, uint32(rate))
	h = binary.LittleEndian.AppendUint32(h, uint32(rate*ch*bytes))
	h = binary.LittleEndian.AppendUint16(h, uint16(ch*bytes))
	h = binary.LittleEndian.AppendUint16(h, uint16(bits))
	h = append(h, "data"...)
	h = binary.LittleEndian.AppendUint32(h, uint32(len(data)))
	if err := os.WriteFile(path, append(h, data...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBeatSamples(t *testing.T) {
	dir := t.TempDir()
	var s []float64
	for i := 0; i < 2205; i++ {
		s = append(s, 0.25*math.Sin(2*math.Pi*1000*float64(i)/22050)*math.Exp(-float64(i)/500))
	}
	for name, cfg := range map[string]struct {
		ch, rate, bits int
		float          bool
	}{"a16.wav": {1, 22050, 16, false}, "b24.wav": {2, 22050, 24, false}, "c8.wav": {1, 22050, 8, false}, "d32f.wav": {1, 22050, 32, true}} {
		writeWav(t, filepath.Join(dir, name), cfg.ch, cfg.rate, cfg.bits, s, cfg.float)
		d := readBeatWav(filepath.Join(dir, name), 0.5)
		// 2205 frames at 22050 Hz are 0.1 s, so 4410 frames at 44100; the peak is set to 0.5.
		if d == nil || len(d) < 4400 || len(d) > 4410 || math.Abs(peakOf(d)-0.5) > 0.01 {
			t.Fatal(name, len(d), peakOf(d))
		}
	}
	if readBeatWav(filepath.Join(dir, "missing.wav"), 0.5) != nil {
		t.Fatal("missing file")
	}
	os.WriteFile(filepath.Join(dir, "junk.wav"), []byte("not a wav file at all, nothing in it, no"), 0o644)
	if readBeatWav(filepath.Join(dir, "junk.wav"), 0.5) != nil {
		t.Fatal("junk")
	}
	// A tick with a usable sample plays it; with a missing one, its frequency.
	p := ParseBeatProfile("A sample a16.wav\nB sample nothere.wav\n")
	snd := p.Sounds(dir)
	if len(snd[0].Samples) < 4400 || len(snd[1].Samples) > 2000 {
		t.Fatal(len(snd[0].Samples), len(snd[1].Samples))
	}
}

func TestFlatEnvelopeHoldsItsLevel(t *testing.T) {
	flat := beatWave("square", 800, 0.05, 0.8, true)
	decay := beatWave("square", 800, 0.05, 0.8, false)
	level := func(d []float64, from, to int) float64 {
		m := 0.0
		for _, v := range d[from:to] {
			m = math.Max(m, math.Abs(v))
		}
		return m
	}
	// Late in a flat tone the level is the same as early on; in a decaying one it has dropped a long way.
	if math.Abs(level(flat, 100, 200)-level(flat, 1800, 1900)) > 0.01 {
		t.Fatal("flat", level(flat, 100, 200), level(flat, 1800, 1900))
	}
	if level(decay, 1800, 1900) > level(decay, 100, 200)*0.2 {
		t.Fatal("decay", level(decay, 100, 200), level(decay, 1800, 1900))
	}
	// A flat tone starts and ends at zero, so it does not click.
	if math.Abs(flat[0]) > 0.01 || math.Abs(flat[len(flat)-1]) > 0.01 {
		t.Fatal("ends", flat[0], flat[len(flat)-1])
	}
	// Presets: the plain ones, and Click, are flat; the Logic-style one decays.
	if BeatPreset("square").Envelope != "flat" || BeatPreset("beep").Envelope != "flat" || BeatPreset("click").Envelope != "flat" || BeatPreset("logic").Envelope != "decay" {
		t.Fatal("preset envelopes")
	}
	if ParseBeatProfile("envelope decay").Envelope != "decay" || ParseBeatProfile("envelope bogus").Envelope != "flat" {
		t.Fatal("parse")
	}
}

func TestLogicStyleAndTickGains(t *testing.T) {
	p := BeatPreset("logic")
	// 4/4 is G then Cs; 6/8, 9/8 and 12/8 mark each group of three.
	for _, c := range []struct {
		num, den, n int
		want        string
	}{{4, 4, 4, "ABBB"}, {3, 4, 3, "ABB"}, {6, 8, 6, "ABBCBB"}, {9, 8, 9, "ABBCBBCBB"}, {12, 8, 12, "ABBCBBCBBCBB"}} {
		if got := letters(p, c.num, c.den, c.n); got != c.want {
			t.Fatal(c.num, c.den, got, c.want)
		}
	}
	if p.Wave != "sine" || p.Ticks[0].Hz != 783.99 || p.Ticks[1].Hz != 523.25 || p.Ticks[2].Hz != 622.25 {
		t.Fatalf("%+v", p)
	}
	// The E flat (tick C) is 2 dB under A, the C (tick B) 4 dB under: C is the slightly stronger.
	s := p.Sounds("")
	if peakOf(s[2].Samples) <= peakOf(s[1].Samples) || math.Abs(peakOf(s[2].Samples)-0.8*math.Pow(10, -2.0/20)) > 0.01 {
		t.Fatal(peakOf(s[1].Samples), peakOf(s[2].Samples))
	}
	// The file keeps the gains.
	got := ParseBeatProfile(p.Describe())
	if !got.HasGain[2] || got.Gain[2] != -2 || got.HasGain[1] || got.Describe() != p.Describe() {
		t.Fatal(got.Describe())
	}
	if !strings.Contains(p.Describe(), "gain C -2") {
		t.Fatal("gain line")
	}
	// A gain is clamped, and only B, C and D have one.
	q := ParseBeatProfile("gain B 99\ngain A -5\ngain D -90\n")
	if q.Gain[1] != 6 || q.Gain[3] != -24 || q.HasGain[0] {
		t.Fatalf("%+v %+v", q.Gain, q.HasGain)
	}
}

func TestReaperStyle(t *testing.T) {
	p := BeatPreset("reaper")
	if p.Wave != "sine" || p.Envelope != "flat" || p.LengthMs != 4 || p.VolumeDb != -12 || p.RelativeDb != -6 ||
		p.Ticks[0].Hz != 1760 || p.Ticks[1].Hz != 880 || p.Ticks[2].Hz != 660 || p.Ticks[3].Hz != 440 || p.Default.Letters != "ABBB" {
		t.Fatalf("%+v", p)
	}
	if got := ParseBeatProfile(p.Describe()); got.Describe() != p.Describe() || got.VolumeDb != -12 {
		t.Fatal(got.Describe())
	}
}

func TestAnalogTick(t *testing.T) {
	p := BeatPreset("analog")
	if p.Default.Letters != "ABCB" || p.Ticks[0].Analog == nil || p.Ticks[0].Analog.BellHz != 1046.5 || p.Ticks[1].Analog.BellHz != 0 {
		t.Fatalf("%+v", p.Ticks)
	}
	s := p.Sounds("")
	// Tick A rings a bell for most of a second under a 12 ms click; B is only a click; independent times.
	if len(s[0].Samples) < RATE*8/10 || len(s[1].Samples) > RATE/20 {
		t.Fatal(len(s[0].Samples), len(s[1].Samples))
	}
	if math.Abs(peakOf(s[0].Samples)-0.8) > 0.01 || peakOf(s[1].Samples) > 0.8 {
		t.Fatal(peakOf(s[0].Samples), peakOf(s[1].Samples))
	}
	// Longer bell, longer sound; no bell, no ring.
	q := p.Clone()
	q.Ticks[0].Analog.BellMs = 2000
	if len(q.Sounds("")[0].Samples) < RATE*19/10 || len(p.Sounds("")[0].Samples) > RATE*11/10 {
		t.Fatal("bell time")
	}
	// The file keeps it, and a plain frequency replaces it.
	got := ParseBeatProfile(p.Describe())
	if got.Describe() != p.Describe() || got.Ticks[0].Analog == nil || got.Ticks[0].Analog.BellMs != 900 {
		t.Fatal(got.Describe())
	}
	r := ParseBeatProfile("A analog click=500 pitch=1 noise=9 bell=10 bellms=99999 belldb=-90\nB analog click=5 bell=0\nB 440\n")
	a := r.Ticks[0].Analog
	if a.ClickMs != 100 || a.PitchHz != 100 || a.Noise != 1 || a.BellHz != 50 || a.BellMs != 3000 || a.BellDb != -24 || r.Ticks[1].Analog != nil || r.Ticks[1].Hz != 440 {
		t.Fatalf("%+v %+v", a, r.Ticks[1])
	}
	// A clone does not share its analog settings.
	c := p.Clone()
	c.Ticks[0].Analog.BellHz = 1
	if p.Ticks[0].Analog.BellHz != 1046.5 {
		t.Fatal("shared")
	}
}

func TestAnalogIsNoise(t *testing.T) {
	// The default analog click is noise, not a tone, and the old body key is still read.
	if a := NewBeatAnalog(); a.Noise != 1 {
		t.Fatal(a)
	}
	if r := ParseBeatProfile("A analog body=1234\n"); r.Ticks[0].Analog.PitchHz != 1234 {
		t.Fatal(r.Ticks[0].Analog)
	}
	// A click of noise is not periodic: the Hz-per-second autocorrelation at the pitch's period stays low.
	s := BeatPreset("analogyamaha").Sounds("")[1].Samples
	period := int(RATE / 3000)
	var ac, e float64
	for i := 0; i+period < min(len(s), 400); i++ {
		ac += s[i] * s[i+period]
		e += s[i] * s[i]
	}
	if e == 0 || ac/e > 0.6 {
		t.Fatal("tonal", ac/e)
	}
}

func TestRolandAndYamahaBells(t *testing.T) {
	if BeatPreset("analog").Ticks[0].Analog.BellHz != 1046.5 || BeatPreset("analogyamaha").Ticks[0].Analog.BellHz != 739.99 {
		t.Fatal("bells")
	}
	if BeatPreset("analogyamaha").Default.Letters != "ABCB" || BeatPreset("analogyamaha").Ticks[1].Analog.BellHz != 0 {
		t.Fatal("yamaha")
	}
}

func TestRolandDullerYamahaBrighter(t *testing.T) {
	// Second-difference energy over first-difference energy: higher for a brighter click.
	bright := func(d []float64) float64 {
		var a, b float64
		for i := 2; i < min(len(d), 800); i++ {
			a += (d[i] - 2*d[i-1] + d[i-2]) * (d[i] - 2*d[i-1] + d[i-2])
			b += d[i] * d[i]
		}
		return a / b
	}
	r, y := BeatPreset("analog"), BeatPreset("analogyamaha")
	if bright(y.Sounds("")[1].Samples) <= 2*bright(r.Sounds("")[1].Samples) {
		t.Fatal(bright(y.Sounds("")[1].Samples), bright(r.Sounds("")[1].Samples))
	}
	if r.Ticks[1].Analog.ClickMs <= y.Ticks[1].Analog.ClickMs*2 || r.Ticks[1].Analog.Noise >= 1 || y.Ticks[1].Analog.Noise != 1 {
		t.Fatal("shape")
	}
}

func TestXGAndGSPresets(t *testing.T) {
	xg, gs := BeatPreset("xg"), BeatPreset("gs")
	if xg.Default.Letters != "ABBB" || gs.Default.Letters != "ABBB" || xg.Ticks[0].Analog.Bell2Hz != 7974 || gs.Ticks[0].Analog.BellHz != 5476 {
		t.Fatalf("%+v %+v", xg.Ticks[0].Analog, gs.Ticks[0].Analog)
	}
	// The GS bell rings nearly twice as long as the XG's; the clicks are about 60 ms.
	lx, lg := len(xg.Sounds("")[0].Samples), len(gs.Sounds("")[0].Samples)
	if lg < lx*19/10 || len(xg.Sounds("")[1].Samples) > RATE/10 {
		t.Fatal(lx, lg, len(xg.Sounds("")[1].Samples))
	}
	// A two partial bell holds both pitches: the energy sits near the two, not the usual overtones.
	if math.Abs(peakOf(xg.Sounds("")[0].Samples)-0.8) > 0.01 {
		t.Fatal("peak")
	}
	// The file keeps the second partial, and clamps it.
	got := ParseBeatProfile(gs.Describe())
	if got.Describe() != gs.Describe() || got.Ticks[0].Analog.Bell2Hz != 2053 || got.Ticks[0].Analog.Bell2Db != -15 {
		t.Fatal(got.Describe())
	}
	if r := ParseBeatProfile("A analog bell=1000 bell2=99999 bell2db=-90\n"); r.Ticks[0].Analog.Bell2Hz != 12000 || r.Ticks[0].Analog.Bell2Db != -24 {
		t.Fatalf("%+v", r.Ticks[0].Analog)
	}
	// With no second partial the usual overtones remain (no bell2 in the file).
	if strings.Contains(BeatPreset("analog").Describe(), "bell2") {
		t.Fatal("bell2 written for none")
	}
}

func TestNoiseCentre(t *testing.T) {
	// A noise centre of its own is kept in the file, and moves the click's brightness.
	r := ParseBeatProfile("A analog click=40 pitch=1000 noise=1 noisehz=5000\nB analog click=40 pitch=1000 noise=1\n")
	if r.Ticks[0].Analog.NoiseHz != 5000 || r.Ticks[1].Analog.NoiseHz != 0 {
		t.Fatalf("%+v", r.Ticks)
	}
	if got := ParseBeatProfile(r.Describe()); got.Describe() != r.Describe() || !strings.Contains(r.Describe(), "noisehz=5000") || strings.Count(r.Describe(), "noisehz") != 1 {
		t.Fatal(r.Describe())
	}
	s := r.Sounds("")
	bright := func(d []float64) float64 {
		var a, b float64
		for i := 2; i < min(len(d), 800); i++ {
			e := d[i] - 2*d[i-1] + d[i-2]
			a += e * e
			b += d[i] * d[i]
		}
		return a / b
	}
	if bright(s[0].Samples) <= 4*bright(s[1].Samples) {
		t.Fatal(bright(s[0].Samples), bright(s[1].Samples))
	}
}

func TestNoiseSharpness(t *testing.T) {
	r := ParseBeatProfile("A analog click=40 noise=1 noisehz=2000 q=0.5\nB analog click=40 noise=1 noisehz=2000 q=8\nC analog q=99\nD analog q=0\n")
	if r.Ticks[0].Analog.NoiseQ != 0.5 || r.Ticks[2].Analog.NoiseQ != 10 || r.Ticks[3].Analog.NoiseQ != 0 {
		t.Fatalf("%+v", r.Ticks)
	}
	if got := ParseBeatProfile(r.Describe()); got.Describe() != r.Describe() || strings.Count(r.Describe(), " q=") != 3 {
		t.Fatal(r.Describe())
	}
	// A narrow band rings (is more tonal) than a wide one.
	s := r.Sounds("")
	peakiness := func(d []float64) float64 {
		n := 1 << 10
		if len(d) < n {
			return 0
		}
		best, sum := 0.0, 0.0
		for k := 8; k < n/2; k++ {
			var re, im float64
			for i := 0; i < n; i += 2 {
				ph := 2 * math.Pi * float64(k) * float64(i) / float64(n)
				re += d[i] * math.Cos(ph)
				im += d[i] * math.Sin(ph)
			}
			m := math.Hypot(re, im)
			sum += m
			best = math.Max(best, m)
		}
		return best / (sum / float64(n/2-8))
	}
	if peakiness(s[1].Samples) <= peakiness(s[0].Samples) {
		t.Fatal(peakiness(s[0].Samples), peakiness(s[1].Samples))
	}
}

func TestBeatProfilesFolder(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{"", " x", "a/b", "a\\b", "..", "a..b", "x.", "a:b", "a*", "a?b", "a\"b"} {
		if ValidBeatProfileName(bad) {
			t.Fatalf("%q", bad)
		}
	}
	for _, id := range []string{"gs", "xg", "reaper"} {
		p := BeatPreset(id)
		p.Name = "T " + id
		if err := p.Save(dir); err != nil {
			t.Fatal(err)
		}
	}
	names := ListBeatProfiles(dir)
	if len(names) != 3 || names[0] != "T gs" || names[2] != "T xg" {
		t.Fatalf("%v", names)
	}
	got := LoadBeatProfile(dir, BeatFilePrefix+"T xg")
	if got.Name != "T xg" || got.Describe() != func() string { p := BeatPreset("xg"); p.Name = "T xg"; return p.Describe() }() {
		t.Fatal("round trip")
	}
	if LoadBeatProfile(dir, BeatFilePrefix+"nope").Wave != "woodblock" || LoadBeatProfile(dir, BeatFilePrefix+"../x").Wave != "woodblock" {
		t.Fatal("missing or unsafe falls back to the woodblock")
	}
	if err := DeleteBeatProfile(dir, "T gs"); err != nil || len(ListBeatProfiles(dir)) != 2 {
		t.Fatal("delete")
	}
	if DeleteBeatProfile(dir, "../x") == nil {
		t.Fatal("unsafe delete")
	}
	// The single file of the first builds is the profile Custom until there is one by that name.
	if err := os.WriteFile(filepath.Join(dir, "UserData", "YargAccessBeatTicks.txt"), []byte(BeatPreset("hihat").Describe()), 0o644); err != nil {
		t.Fatal(err)
	}
	if LoadBeatProfile(dir, "custom").Wave != "noise" {
		t.Fatal("legacy file")
	}
	if p := BeatPreset("click"); p.Wave != "sine" || p.Ticks[0].Hz != 1760 {
		t.Fatal("click")
	}
}

func TestBeatProfileSamplesFolder(t *testing.T) {
	dir := t.TempDir()
	p := BeatPreset("woodblock")
	p.Name = "Mine"
	if got := p.samplePath(dir, "a.wav"); got != filepath.Join(dir, "a.wav") {
		t.Fatal(got)
	}
	if err := os.MkdirAll(filepath.Join(dir, "Mine"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Mine", "a.wav"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := p.samplePath(dir, "a.wav"); got != filepath.Join(dir, "Mine", "a.wav") {
		t.Fatal(got)
	}
}
