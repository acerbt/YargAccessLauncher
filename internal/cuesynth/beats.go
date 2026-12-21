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
	slot int // which of the set's four sounds, 0 to 3 for A to D
}

// signatureAt is the time signature at a tick (4/4 when the chart has none, or a zero in it).
func signatureAt(tempo *chartfile.TempoMap, tick int) (num, den int) {
	num, den = 4, 4
	for _, s := range tempo.Signatures {
		if s.Tick > tick {
			break
		}
		num, den = s.Num, s.Den
	}
	if num == 0 {
		num = 4
	}
	if den == 0 {
		den = 4
	}
	return num, den
}

// beatTicks is BeatTickCues.Build: the song's ticks up to endSeconds. As the chart specifies (Beat Tick Interval: Chart based):
// a tick on each bar line and each other beat. By the time signature: one tick on every count of the signature's bottom number,
// so 7/8 has seven, but never slower than a quarter note. Either way the set's pattern for the bar's time signature says which
// sound plays on each count, and a count with a dash has no tick.
func beatTicks(tempo *chartfile.TempoMap, bySignature bool, endSeconds float64, set *TickSet) []tick {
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
				count := int(math.Round(into / step))
				if barLen-into < 0.5 {
					count = 0
				}
				if slot := set.SlotAt(num, den, count); slot >= 0 {
					out = append(out, tick{tempo.Time(int(math.Round(at))), slot})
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
	count := 0
	for _, b := range tempo.Beats(endSeconds) {
		if bars[b.Tick] || len(bars) < 2 && b.First {
			count = 0
		} else {
			count++
		}
		num, den := signatureAt(tempo, b.Tick)
		if slot := set.SlotAt(num, den, count); slot >= 0 {
			out = append(out, tick{b.Time, slot})
		}
	}
	return out
}

// tickSounds is the settings' beat tick sounds, made once for each set name and folder.
type tickSounds struct {
	name, dir string
	sounds    [TickSlots]*Sound
	set       *TickSet
}

// TickSet is the set the settings name, and its four sounds. A name with no file is the stock woodblock, as in the mod.
func (s *Settings) tickSounds() *tickSounds {
	name := s.BeatTickSound
	if name == "" {
		name = TickBuiltin
	}
	if s.ticks != nil && s.ticks.name == name && s.ticks.dir == s.TickDir {
		return s.ticks
	}
	t := &tickSounds{name: name, dir: s.TickDir}
	t.set, _ = LoadTickSet(s.TickDir, name)
	for i := range t.sounds {
		t.sounds[i] = snd(t.set.Render(i, s.TickDir))
	}
	s.ticks = t
	return t
}

// ScheduleBeatTicks is the beat ticks of the song from `start` to `end` seconds (Beat Ticks), as the settings' Beat Tick Sound
// has them. None with Beat Ticks off. The same on every key.
func ScheduleBeatTicks(tempo *chartfile.TempoMap, settings *Settings, bank *Bank, start, end float64) []*Play {
	if !settings.BeatTicks || tempo == nil || bank == nil {
		return nil
	}
	t := settings.tickSounds()
	var plays []*Play
	for _, tk := range beatTicks(tempo, settings.BeatBySignature, end, t.set) {
		if tk.time < start-0.05 || tk.time > end {
			continue
		}
		id := "beat"
		if tk.slot == 0 {
			id = "measure"
		}
		plays = append(plays, newPlay(tk.time, t.sounds[tk.slot], 0.0, clamp01(0.8*settings.Volume(id)*settings.Master)))
	}
	return plays
}
