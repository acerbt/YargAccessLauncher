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
	time   float64
	letter int // 0 to 3 for A to D, -1 for no tick
}

// beatTicks is BeatTicks.Build: the song's ticks up to endSeconds. As the chart specifies (Beat Tick Interval:
// Chart based): A on each bar line and B on each other beat. By the time signature: one tick on every count of
// the signature's bottom number, so 7/8 has seven, but never slower than a quarter note; which of the four ticks
// plays on each count comes from the signature's beat pattern and its multiplier. Each bar, and each new time
// signature, starts the pattern again.
func beatTicks(tempo *chartfile.TempoMap, bySignature bool, endSeconds float64, profile *BeatProfile) []tick {
	if profile == nil {
		profile = BeatPreset("woodblock")
	}
	res := resolution(tempo)
	var out []tick
	if bySignature {
		sigs := tempo.Signatures
		endTick := float64(tempo.TickAt(endSeconds))
		for i, s := range sigs {
			num, den := s.Num, s.Den
			if num == 0 {
				num = 4
			}
			if den == 0 {
				den = 4
			}
			barLen := math.Max(1.0, 4.0*float64(res)*float64(num)/float64(den))
			step := math.Max(1.0, math.Min(float64(res), 4.0*float64(res)/float64(den)))
			step = math.Max(1.0, step/profile.MultiplierFor(num, den))
			stop := math.MaxFloat64
			if i+1 < len(sigs) {
				stop = float64(sigs[i+1].Tick)
			}
		bars:
			for bar := 0; len(out) < 400000; bar++ {
				barStart := float64(s.Tick) + float64(bar)*barLen
				if barStart >= stop-0.5 || barStart > endTick+1 {
					break
				}
				for j := 0; float64(j)*step < barLen-0.5; j++ {
					at := barStart + float64(j)*step
					if at >= stop-0.5 || at > endTick+1 {
						break bars
					}
					out = append(out, tick{tempo.Time(int(math.Round(at))), profile.Letter(num, den, j)})
				}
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
		letter := 1
		if bars[b.Tick] || len(bars) < 2 && b.First {
			letter = 0
		}
		out = append(out, tick{b.Time, letter})
	}
	return out
}

// ScheduleBeatTicks is Beat Ticks from `start` to `end` seconds: the ticks of the saved Beat Tick Sound, in the
// pattern of each time signature. None with Beat Ticks off. The same on every key.
func ScheduleBeatTicks(tempo *chartfile.TempoMap, settings *Settings, start, end float64) []*Play {
	if !settings.BeatTicks || tempo == nil {
		return nil
	}
	profile := settings.Beat
	if profile == nil {
		profile = BeatPreset("woodblock")
	}
	sounds := profile.Sounds(settings.BeatSampleDir)
	gain := math.Pow(10, profile.VolumeDb/20)
	var plays []*Play
	for _, t := range beatTicks(tempo, settings.BeatBySignature, end, profile) {
		if t.letter < 0 || t.time < start-0.05 || t.time > end {
			continue
		}
		id := "beat"
		if t.letter == 0 {
			id = "measure"
		}
		plays = append(plays, newPlay(t.time, sounds[t.letter], 0.0, clamp01(0.8*gain*settings.Volume(id)*settings.Master)))
	}
	return plays
}
