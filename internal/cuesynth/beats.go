package cuesynth

import (
	"math"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// woodblock is CueBank.Woodblock: a block's main mode, a weaker inharmonic one (2.7 times up), both
// dying in under 25 ms, and a burst of noise for the strike.
func woodblock(f, peak float64, seed int64) []float64 {
	body := Overlay(Tone(f, 0.08, 0.0002, 0.018, 0, 0.8), Tone(f*2.7, 0.05, 0.0002, 0.008, 0, 0.35), 0)
	return Level(Overlay(body, Noise(f*2.2, 0.012, 0.0001, 0.003, 0.5, seed), 0), peak)
}

type tick struct {
	time float64
	bar  bool
}

// beatTicks is BeatTicks.Build: the song's ticks up to endSeconds. As the chart specifies (Beat Tick Interval:
// Chart based): a bar sound on each bar line and a beat sound on each other beat. By the time signature: one
// tick on every count of the signature's bottom number, so 7/8 has seven, but never slower than a quarter
// note; the first of each bar has the bar sound.
func beatTicks(tempo *chartfile.TempoMap, bySignature bool, endSeconds float64) []tick {
	res := resolution(tempo)
	var out []tick
	if bySignature {
		sigs := tempo.Signatures
		endTick := float64(tempo.TickAt(endSeconds))
		for i, s := range sigs {
			num, den := float64(s.Num), float64(s.Den)
			if num == 0 {
				num = 4
			}
			if den == 0 {
				den = 4
			}
			barLen := math.Max(1.0, 4.0*float64(res)*num/den)
			step := math.Max(1.0, math.Min(float64(res), 4.0*float64(res)/den))
			stop := math.MaxFloat64
			if i+1 < len(sigs) {
				stop = float64(sigs[i+1].Tick)
			}
			for k := 0; len(out) < 400000; k++ {
				at := float64(s.Tick) + float64(k)*step
				if at >= stop-0.5 || at > endTick+1 {
					break
				}
				into := math.Mod(float64(k)*step, barLen)
				out = append(out, tick{tempo.Time(int(math.Round(at))), into < 0.5 || barLen-into < 0.5})
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	bars := map[int]bool{}
	for _, b := range tempo.Bars {
		bars[b] = true
	}
	for _, b := range tempo.Beats(endSeconds) {
		out = append(out, tick{b.Time, bars[b.Tick] || len(bars) < 2 && b.First})
	}
	return out
}

// ScheduleBeatTicks is the woodblock on every beat of the song from `start` to `end` seconds (Beat Ticks),
// a higher, louder block on the first beat of a bar. None with Beat Ticks off. The same on every key, so
// it takes the first bank.
func ScheduleBeatTicks(tempo *chartfile.TempoMap, settings *Settings, bank *Bank, start, end float64) []*Play {
	if !settings.BeatTicks || tempo == nil || bank == nil || bank.Beat == nil {
		return nil
	}
	var plays []*Play
	for _, t := range beatTicks(tempo, settings.BeatBySignature, end) {
		if t.time < start-0.05 || t.time > end {
			continue
		}
		snd, id := bank.Beat, "beat"
		if t.bar {
			snd, id = bank.Measure, "measure"
		}
		plays = append(plays, newPlay(t.time, snd, 0.0, clamp01(0.8*settings.Volume(id)*settings.Master)))
	}
	return plays
}
