package cuesynth

// Metronome is the chart editor's beat sounds: the woodblock metronome (Beat 700 Hz, Measure 1050 Hz and
// louder), the same sounds as the Beat Ticks in Bank (woodblock, in beats.go). Only the chart editor uses it.
type Metronome struct {
	Beat, Measure *Sound
}

// NewMetronome builds the two woodblocks.
func NewMetronome() *Metronome {
	return &Metronome{Beat: snd(woodblock(700, 0.55, 63)), Measure: snd(woodblock(1050, 0.8, 64))}
}
