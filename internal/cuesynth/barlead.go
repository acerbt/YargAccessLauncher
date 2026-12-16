package cuesynth

import (
	"math"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// Bar Look-ahead, as the mod's CueLead: each note's sound plays at the same place in the bar `count` bars
// earlier. A bar longer than the bar before it is squeezed to fit (Larger Bar Handling: Compress) or its
// sounds keep their spacing and the notes that do not fit are taken out of the chart (Clip, see ClipNotes).
// A "bar" here is a tallied run of short bars: bars run together until they add up to three quarter notes.

func resolution(t *chartfile.TempoMap) int {
	if t == nil || t.Resolution <= 0 {
		return 480
	}
	return t.Resolution
}

// tally is CueLead.Tally.
func tally(bars []int, res int) []int {
	var lines []int
	least := 3 * res
	for _, b := range bars {
		if len(lines) == 0 || b-lines[len(lines)-1] >= least {
			lines = append(lines, b)
		}
	}
	if len(lines) < 2 {
		lines = append(lines, lines[0]+4*res)
	}
	return lines
}

// tallied is the bar lines covering a tick and the 400 beats after it, rebuilt when that runs out.
func (s *Settings) tallied(at int) []int {
	res := resolution(s.Tempo)
	if s.barsTempo != s.Tempo || len(s.bars) == 0 || at+res >= s.bars[len(s.bars)-1] {
		s.bars = tally(barTicks(s.Tempo, 0, at+res*400, 1), res)
		s.barsTempo = s.Tempo
	}
	return s.bars
}

// barsAt is CueLead.BarsAt: the bar a tick is in (its length li and the tick's offset into it) and the bar
// `count` bars before (its start bj and length lj; before the first bar it carries on at the first bar's length).
func (s *Settings) barsAt(at, count int) (li, offset, bj, lj float64, ok bool) {
	bars := s.tallied(at)
	i := barOf(bars, at)
	if i+1 >= len(bars) {
		return
	}
	li = float64(bars[i+1] - bars[i])
	offset = float64(at - bars[i])
	j := i - count
	if j >= 0 {
		bj, lj = float64(bars[j]), float64(bars[j+1]-bars[j])
	} else {
		lj = float64(bars[1] - bars[0])
		bj = float64(bars[0]) + float64(j)*lj
	}
	return li, offset, bj, lj, true
}

// timeAt is a tick's time, which may be before the first tick: the first tempo carries on.
func (s *Settings) timeAt(tick float64) float64 {
	res := float64(resolution(s.Tempo))
	if tick >= 0 {
		return s.Tempo.Time(int(math.Round(tick)))
	}
	perTick := (s.Tempo.Time(int(res)) - s.Tempo.Time(0)) / res
	return s.Tempo.Time(0) + tick*perTick
}

// barLead is CueLead.BarBefore: the seconds before time t that its sound plays.
func (s *Settings) barLead(t float64, count int) float64 {
	if s.Tempo == nil || len(s.Tempo.Tempos) == 0 {
		return 2.0 * float64(count)
	}
	at := s.Tempo.TickAt(t)
	li, offset, bj, lj, ok := s.barsAt(at, count)
	if !ok {
		return 2.0 * float64(count)
	}
	keep := li <= lj || s.LargerBars == "clip"
	cue := bj + offset
	if !keep {
		cue = bj + offset*lj/li
	}
	return math.Max(0.0, s.Tempo.Time(at)-s.timeAt(cue))
}

// barClips is CueLead.BarClips: with Clip, whether the note at a tick does not fit, because its bar is
// longer than the bar `count` bars before and it falls past the end of that bar.
func (s *Settings) barClips(at, count int) bool {
	li, offset, bj, lj, ok := s.barsAt(at, count)
	if !ok || bj < 0 {
		return false
	}
	return li > lj && offset >= lj
}

// clipCount is the bars of the Look-ahead to clip with for this part, or 0 for none: Clip is on and the
// part's Look-ahead is a number of bars.
func (s *Settings) clipCount(drums bool) int {
	note, count := s.noteAndCount(drums)
	if note != "bar" || s.LargerBars != "clip" || s.Tempo == nil || len(s.Tempo.Tempos) == 0 {
		return 0
	}
	return count
}

func (s *Settings) clipKeep(ticks []int, bre []bool, count int) ([]bool, bool) {
	keep := make([]bool, len(ticks))
	dropped := false
	for i, tick := range ticks {
		keep[i] = bre[i] || !s.barClips(tick, count)
		dropped = dropped || !keep[i]
	}
	return keep, dropped
}

// ClipNotes takes out of a five-fret part the notes Clip drops (the mod's ListenRepeat.ClipBars), with
// star power flags moved as when Listen and Repeat cuts. The same notes when none is dropped.
func (s *Settings) ClipNotes(notes []*chartfile.Note) []*chartfile.Note {
	count := s.clipCount(false)
	if count == 0 {
		return notes
	}
	ticks, bre, f := make([]int, len(notes)), make([]bool, len(notes)), make([]flags, len(notes))
	for i, x := range notes {
		ticks[i], bre[i], f[i] = x.Tick, x.BRE, flags{x.Star, x.StarStart, x.StarEnd, false}
	}
	keep, dropped := s.clipKeep(ticks, bre, count)
	if !dropped {
		return notes
	}
	nf := moveFlags(f, keep)
	var kept []*chartfile.Note
	for i, x := range notes {
		if keep[i] {
			cp := *x
			cp.StarStart, cp.StarEnd = nf[i].start, nf[i].end
			kept = append(kept, &cp)
		}
	}
	return kept
}

// ClipDrums is ClipNotes for drums, which use the Drums Look-ahead.
func (s *Settings) ClipDrums(notes []*chartfile.DrumNote) []*chartfile.DrumNote {
	count := s.clipCount(true)
	if count == 0 {
		return notes
	}
	ticks, bre, f := make([]int, len(notes)), make([]bool, len(notes)), make([]flags, len(notes))
	for i, x := range notes {
		ticks[i], bre[i], f[i] = x.Tick, x.BRE, flags{x.Star, x.StarStart, x.StarEnd, x.Activator}
	}
	keep, dropped := s.clipKeep(ticks, bre, count)
	if !dropped {
		return notes
	}
	nf := moveFlags(f, keep)
	var kept []*chartfile.DrumNote
	for i, x := range notes {
		if keep[i] {
			cp := *x
			cp.Hits = append([]chartfile.DrumHit(nil), x.Hits...)
			cp.StarStart, cp.StarEnd, cp.Activator = nf[i].start, nf[i].end, nf[i].act
			kept = append(kept, &cp)
		}
	}
	return kept
}

// ClipKeys is ClipNotes for pro keys, which use the Look-ahead.
func (s *Settings) ClipKeys(notes []*chartfile.KeyNote) []*chartfile.KeyNote {
	count := s.clipCount(false)
	if count == 0 {
		return notes
	}
	ticks, bre, f := make([]int, len(notes)), make([]bool, len(notes)), make([]flags, len(notes))
	for i, x := range notes {
		ticks[i], bre[i], f[i] = x.Tick, x.BRE, flags{x.Star, x.StarStart, x.StarEnd, false}
	}
	keep, dropped := s.clipKeep(ticks, bre, count)
	if !dropped {
		return notes
	}
	nf := moveFlags(f, keep)
	var kept []*chartfile.KeyNote
	for i, x := range notes {
		if keep[i] {
			cp := *x
			cp.StarStart, cp.StarEnd = nf[i].start, nf[i].end
			kept = append(kept, &cp)
		}
	}
	return kept
}
