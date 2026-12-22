package cuesynth

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// Settings is the mod's sound options that change the preview.
type Settings struct {
	// Look-ahead and Drums Look-ahead in milliseconds.
	LookAheadMs, DrumLookAheadMs int
	// LookAheadNote and DrumLookAheadNote are the mod's Look-ahead and Drums Look-ahead as saved: "150" to
	// "300" milliseconds, or "sixteenth", "eighth", "quarter" or "bar". Empty means the
	// milliseconds above.
	LookAheadNote, DrumLookAheadNote string
	// LookAheadCount and DrumLookAheadCount are the multipliers, 1 to 8.
	LookAheadCount, DrumLookAheadCount int
	// Tempo is the chart's tempo map, which a note value follows. Without it a note value is
	// taken at 120 beats per minute.
	Tempo *chartfile.TempoMap
	// BeatTicks is Beat Ticks (on by default) and BeatBySignature Beat Tick Interval: Time signature based.
	BeatTicks, BeatBySignature bool
	// BeatTickSound is the name of the beat tick sound (a file in TickDir, or the stock woodblock), and TickDir the folder
	// UserData/YargAccessBeatTicks it is looked for in; ticks is the sounds made from them.
	BeatTickSound, TickDir string
	ticks                  *tickSounds
	// FollowSongKey is Note Sound Key: Follow the song's key, not the same key for every song (A minor).
	FollowSongKey bool
	// ToneHolds is Held Note Sound: Tone, not Noise.
	ToneHolds bool
	// LargerBars is Larger Bar Handling: "compress" or "clip". Only a bar Look-ahead uses it.
	LargerBars string
	// SmartBarMode is Smart Bar Handling: "off", "strict" or "broad". A single odd bar between bars of the same
	// length keeps the main bar's look-ahead (see oneOff). Only a bar Look-ahead uses it.
	SmartBarMode string
	// SmartBarStretch is Smart Bar Stretch: the most bars in one odd stretch, 1 or 2.
	SmartBarStretch int
	bars            []int
	barsTempo       *chartfile.TempoMap
	CueRepeats      bool
	Mono            bool    // Mono Sound: every cue in the centre
	ListenRepeat    bool    // Play Style: Listen and Repeat (false: Play What You Hear)
	CallLength      int     // Listen and Repeat: bars in each pattern, 1, 2 or 4
	Master          float64 // 0..1
	Volumes         map[string]float64
}

// DefaultSettings is the mod's defaults.
func DefaultSettings() *Settings {
	return &Settings{LookAheadMs: 300, DrumLookAheadMs: 200, LookAheadCount: 1, DrumLookAheadCount: 1, LargerBars: "compress", SmartBarMode: "broad", SmartBarStretch: 1, BeatTicks: true, BeatTickSound: TickBuiltin, CallLength: 2,
		Master: 1.0, Volumes: map[string]float64{}}
}

// Volume is one cue's volume, 0..1 (1 when it was never set).
func (s *Settings) Volume(cueID string) float64 {
	if v, ok := s.Volumes[cueID]; ok {
		return v
	}
	return 1.0
}

var sectionRe = regexp.MustCompile(`^\[(.+)\]$`)

// ReadSettings reads the [YargAccess] section of the game's UserData/MelonPreferences.cfg. Defaults
// when it is missing.
func ReadSettings(gameDir string) *Settings {
	s := DefaultSettings()
	raw, err := os.ReadFile(filepath.Join(gameDir, "UserData", "MelonPreferences.cfg"))
	if err != nil {
		s.CueRepeats = true // the mod starts with Cue Repeated Notes on (0.1.11)
		return s
	}
	section := ""
	values := map[string]string{}
	var order []string
	for _, line := range pySplitLines(decodeUTF8Sig(raw)) {
		line = pyStrip(line)
		if m := sectionRe.FindStringSubmatch(line); m != nil {
			section = m[1]
			continue
		}
		if section != "YargAccess" || !strings.Contains(line, "=") || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, _ := strings.Cut(line, "=")
		k = pyStrip(k)
		if _, seen := values[k]; !seen {
			order = append(order, k)
		}
		values[k] = strings.Trim(pyStrip(v), `"`)
	}
	num := func(key string, def float64) float64 {
		v, ok := values[key]
		if !ok {
			return def
		}
		if f, ok := pyFloat(v); ok {
			return f
		}
		return def
	}
	get := func(key, def string) string {
		if v, ok := values[key]; ok {
			return v
		}
		return def
	}
	clamp := func(v float64) float64 { return pmax(0.0, pmin(100.0, v)) / 100 }

	s.LookAheadMs = msChoice(get("LookAheadMs", "300"), 300)
	s.DrumLookAheadMs = msChoice(get("DrumLookAheadMs", "200"), 200)
	// The mod saves the Look-ahead as LookAheadNote: a time in milliseconds or a note value.
	s.LookAheadNote, s.LookAheadMs = lookAheadChoice(get("LookAheadNote", ""), s.LookAheadMs)
	s.DrumLookAheadNote, s.DrumLookAheadMs = lookAheadChoice(get("DrumLookAheadNote", ""), s.DrumLookAheadMs)
	s.BeatTicks = strings.ToLower(get("BeatTicks", "true")) != "false"
	s.BeatBySignature = get("BeatTickInterval", "chart") == "signature"
	s.BeatTickSound = get("BeatTickSound", TickBuiltin)
	s.TickDir = filepath.Join(gameDir, "UserData", "YargAccessBeatTicks")
	s.FollowSongKey = get("CueKey", "fixed") == "song"
	s.ToneHolds = get("HoldSound", "noise") == "tone"
	switch m := strings.ToLower(get("SmartBarMode", "broad")); m {
	case "off", "strict", "broad":
		s.SmartBarMode = m
	default:
		s.SmartBarMode = "broad"
	}
	s.SmartBarStretch = 1
	if get("SmartBarStretch", "1") == "2" {
		s.SmartBarStretch = 2
	}
	if get("LargerBars", "compress") == "clip" {
		s.LargerBars = "clip"
	}
	s.LookAheadCount = countChoice(get("LookAheadCount", "1"))
	s.DrumLookAheadCount = countChoice(get("DrumLookAheadCount", "1"))
	s.CueRepeats = strings.ToLower(get("CueRepeats", "true")) == "true"
	s.Mono = strings.ToLower(get("MonoCues", "false")) == "true"
	// ModSettings: PlayMode is "repeat" or "hear" (anything else is put back to "hear"); CallLength
	// is "1", "2" or "4" (anything else is put back to "2"). Without CallLengthBars the saved value
	// counts notes, not bars, and the mod resets it to 2.
	s.ListenRepeat = get("PlayMode", "hear") == "repeat"
	length := get("CallLength", "2")
	if strings.ToLower(get("CallLengthBars", "false")) != "true" {
		length = "2"
	}
	switch length {
	case "1":
		s.CallLength = 1
	case "4":
		s.CallLength = 4
	default:
		s.CallLength = 2
	}
	s.Master = clamp(num("CueVolume", 100))
	for _, k := range order {
		if strings.HasPrefix(k, "Volume_") {
			s.Volumes[k[7:]] = clamp(num(k, 100))
		}
	}
	return s
}

// msChoice is a Look-ahead setting in milliseconds, as the mod: one of its choices, else the default.
func msChoice(v string, def int) int {
	// Up to 300 ms, as the mod: a longer saved value is 300.
	switch n, _ := strconv.Atoi(v); {
	case n > 300:
		return 300
	case n == 150 || n == 200 || n == 250 || n == 300:
		return n
	}
	return def
}

// lookAheadChoice reads a saved Look-ahead: a note value or "bar" is kept as it is (milliseconds stay
// what they were), a time in milliseconds is one of the mod's choices, anything else is ignored.
func lookAheadChoice(v string, ms int) (note string, outMs int) {
	switch v {
	case "sixteenth", "eighth", "quarter", "bar":
		return v, ms
	case "":
		return "", ms
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return "", msChoice(v, ms)
	}
	return "", ms
}

// countChoice is a Look-ahead Multiplier: 1 to 8, else 1.
func countChoice(v string) int {
	if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 1 && n <= 8 {
		return n
	}
	return 1
}

func (s *Settings) noteAndCount(drums bool) (string, int) {
	note, count := s.LookAheadNote, s.LookAheadCount
	if drums {
		note, count = s.DrumLookAheadNote, s.DrumLookAheadCount
	}
	if count < 1 {
		count = 1
	}
	return note, count
}

func noteDivision(note string) int {
	switch note {
	case "sixteenth":
		return 16
	case "eighth":
		return 8
	case "quarter":
		return 4
	}
	return 0
}

// Lead is how far ahead of a note its sound plays, in seconds, as the mod's CueLead: the Look-ahead
// (or Drums Look-ahead), times its multiplier. Milliseconds are real time. A note value is measured back
// from the note at time t along the chart's tempo map, so it is longer in a slow passage. A bar is
// the same place in the bar that many bars before (barLead).
func (s *Settings) Lead(t float64, drums bool) float64 {
	note, count := s.noteAndCount(drums)
	ms := s.LookAheadMs
	if drums {
		ms = s.DrumLookAheadMs
	}
	if note == "bar" {
		if s.Tempo == nil {
			return 2.0 * float64(count)
		}
		return s.barLead(t, count)
	}
	div := noteDivision(note)
	if div == 0 {
		return float64(ms) * float64(count) / 1000
	}
	if s.Tempo == nil || s.Tempo.Resolution <= 0 {
		return float64(count) * 2.0 / float64(div)
	}
	res := float64(s.Tempo.Resolution)
	at := s.Tempo.TickAt(t)
	pos := float64(at) - float64(count)*4.0*res/float64(div)
	var start float64
	if pos >= 0 {
		start = s.Tempo.Time(int(math.Round(pos)))
	} else {
		perTick := (s.Tempo.Time(int(res)) - s.Tempo.Time(0)) / res
		start = s.Tempo.Time(0) + pos*perTick
	}
	return math.Max(0.0, s.Tempo.Time(at)-start)
}

// LeadText is the look-ahead for the preview's summary: "300 millisecond", "2 eighth notes".
func (s *Settings) LeadText(drums bool) string {
	note, count := s.noteAndCount(drums)
	if note == "bar" {
		if count == 1 {
			return "bar"
		}
		return strconv.Itoa(count) + " bars"
	}
	if noteDivision(note) == 0 {
		return strconv.Itoa(int(s.Lead(0, drums)*1000+0.5)) + " millisecond"
	}
	if count == 1 {
		return note + " note"
	}
	return strconv.Itoa(count) + " " + note + " notes"
}
