package cuesynth

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// This is the mod's Audio/BeatSound.cs: what Beat Ticks sound like and which tick plays on which count.
// Four ticks, A to D, share one waveform and one length (as in a DAW's metronome settings); each is a
// frequency or a WAV sample. B, C and D sit RelativeDb under A. A pattern of letters for each time signature,
// with a multiplier, says which tick plays on each count. The mod's Beat Tick Sound setting picks one of a few stock
// sounds or a profile, a file in UserData\YargAccessBeatTicks; the launcher's editor writes the same files. The other
// presets are templates here: a profile can be made from one. Change this and the mod's BeatSound.cs together.

// BeatWaves are the waves a tick can have, as written in the file.
var BeatWaves = []string{"sine", "triangle", "square", "sinesquare", "saw", "noise", "woodblock"}

// BeatStockIDs are the sounds built into the mod, as the setting saves them.
var BeatStockIDs = []string{"woodblock", "click", "hihat", "square", "analog"}

// BeatTemplateIDs are every sound BeatPreset knows: the stock ones, and the ones a profile can only be made from.
var BeatTemplateIDs = []string{"woodblock", "click", "hihat", "beep", "square", "logic", "reaper", "analog", "analogyamaha", "xg", "gs"}

// BeatFilePrefix starts the setting's value for a profile file, as in "file:Marimba click".
const BeatFilePrefix = "file:"

const (
	beatMinLength   = 2.0
	beatMaxLength   = 250.0
	beatMinVolume   = -60.0
	beatMaxVolume   = 3.0
	beatMinRelative = -24.0
	beatMaxRelative = 6.0
	beatMaxSampleS  = 2
	beatFileName    = "YargAccessBeatTicks.txt"
	beatProfileDir  = "YargAccessBeatTicks"
	beatSampleDir   = "YargAccessBeatSamples"
)

// BeatAnalog is a pendulum metronome's tick: a short click of band-passed noise, like the guitar hit bar's click, with a bell that
// rings on under it when BellHz is above 0. Each of its times is its own.
type BeatAnalog struct {
	ClickMs, PitchHz, Noise, BellHz, BellMs, BellDb float64
	// A second bell partial, for bells that are really two pitches (Bell2Hz above 0): its pitch and its level under the
	// first. With none, the bell has a few inharmonic partials of a small bell.
	Bell2Hz, Bell2Db float64
	// Where the noise is centred when that is not the pitch (above 0), so a click can be a low tone with bright noise on it.
	NoiseHz float64
	// NoiseQ is how narrow the noise band is: a low number is a wide hiss, a high one a narrow ring that sounds pitched. 0 is the usual 2.
	NoiseQ float64
}

// NewBeatAnalog is an analog tick with the defaults: a 10 ms click and no bell.
func NewBeatAnalog() *BeatAnalog {
	return &BeatAnalog{ClickMs: 10, PitchHz: 2400, Noise: 1, BellMs: 800, BellDb: -6, Bell2Db: -6}
}

// BeatTick is one of the four ticks: a frequency, a WAV file in the samples folder when Sample is set, or analog when
// Analog is set. A sample wins over analog, which wins over the frequency.
type BeatTick struct {
	Hz     float64
	Sample string
	Analog *BeatAnalog
}

// BeatPattern is a letter for each count of a bar (A to D, - for no tick) and how many ticks fall in each count.
type BeatPattern struct {
	Letters    string
	Multiplier float64
}

// SigPattern is a time signature's own pattern, as "6/8".
type SigPattern struct {
	Sig string
	BeatPattern
}

// BeatProfile is one Beat Tick Sound.
type BeatProfile struct {
	Wave string
	// Envelope is "flat": the tone holds its level for the whole length, as a DAW's metronome beep does, or "decay":
	// it dies away, as a click does. Noise and the woodblock always decay.
	Envelope                       string
	LengthMs, VolumeDb, RelativeDb float64
	Ticks                          [4]BeatTick
	// Gain is a tick's own gain under A in dB, for B, C and D when HasGain is set; otherwise RelativeDb applies.
	Gain       [4]float64
	HasGain    [4]bool
	Default    BeatPattern
	Signatures []SigPattern
	// Name is the profile's name when it came from a file; its samples are in the folder of that name.
	Name string

	sounds    [4]*Sound
	soundsDir string
	built     bool
}

// BeatProfileFolder is the folder of the profile files, one file for each sound the player made.
func BeatProfileFolder(gameDir string) string {
	return filepath.Join(gameDir, "UserData", beatProfileDir)
}

// BeatProfilePath is the file of the profile with this name.
func BeatProfilePath(gameDir, name string) string {
	return filepath.Join(BeatProfileFolder(gameDir), name+".txt")
}

// ValidBeatProfileName says whether a name can be a profile file's name.
func ValidBeatProfileName(name string) bool {
	if name == "" || name != strings.TrimSpace(name) || len(name) > 64 || strings.Contains(name, "..") || strings.HasSuffix(name, ".") {
		return false
	}
	return !strings.ContainsAny(name, "\\/:*?\"<>|") && !strings.ContainsFunc(name, func(r rune) bool { return r < 32 })
}

// ListBeatProfiles are the names of the profile files, in order.
func ListBeatProfiles(gameDir string) []string {
	entries, _ := os.ReadDir(BeatProfileFolder(gameDir))
	var names []string
	for _, e := range entries {
		n, ok := strings.CutSuffix(e.Name(), ".txt")
		if ok && !e.IsDir() && ValidBeatProfileName(n) {
			names = append(names, n)
		}
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	return names
}

// DeleteBeatProfile removes a profile's file (its samples folder stays).
func DeleteBeatProfile(gameDir, name string) error {
	if !ValidBeatProfileName(name) {
		return fmt.Errorf("not a profile name: %q", name)
	}
	return os.Remove(BeatProfilePath(gameDir, name))
}

// MigrateLegacyBeatFile makes the profile Custom of the single file from the first builds, as the mod does when it
// starts, unless there is already a profile by that name or no such file. The old file stays where it is.
func MigrateLegacyBeatFile(gameDir string) error {
	raw, err := os.ReadFile(beatLegacyPath(gameDir))
	if err != nil {
		return nil
	}
	if _, err := os.Stat(BeatProfilePath(gameDir, "Custom")); err == nil {
		return nil
	}
	p := ParseBeatProfile(decodeUTF8Sig(raw))
	p.Name = "Custom"
	return p.Save(gameDir)
}

// beatLegacyPath is the single custom file from before there were profiles.
func beatLegacyPath(gameDir string) string {
	return filepath.Join(gameDir, "UserData", beatFileName)
}

// BeatSampleFolder is the folder of the profiles' WAV files: each profile's are in a folder of its name.
func BeatSampleFolder(gameDir string) string {
	return filepath.Join(gameDir, "UserData", beatSampleDir)
}

// BeatPreset is one of the sounds (BeatTemplateIDs): the stock ones, and the templates. Anything unknown is "woodblock".
func BeatPreset(id string) *BeatProfile {
	switch id {
	case "click":
		// The classic studio and stage click: a very short, barely tonal sine (Reaper's own frequencies).
		p := makeBeat("sine", 4, -6, 1760, 880, 660, 440)
		p.VolumeDb = -6
		return p
	case "hihat":
		return makeBeat("noise", 25, -6, 9000, 7000, 8000, 6000, "decay")
	case "beep":
		return makeBeat("sine", 80, -6, 1000, 700, 850, 600)
	case "square":
		return makeBeat("square", 15, -6, 800, 400, 600, 300)
	case "reaper":
		// Reaper's stock metronome: a 4 ms flat sine, 1760, 880, 660 and 440 Hz, 6 dB under A for B to D, volume -12 dB.
		p := makeBeat("sine", 4, -6, 1760, 880, 660, 440)
		p.VolumeDb = -12
		return p
	case "analog":
		return mechanicalBeat(1046.5, 24, 0.9, 1.2, 1500, 1050, 1500, 2000)
	case "analogyamaha":
		return mechanicalBeat(739.99, 6, 1, 1.2, 4200, 3000, 4200, 5200)
	case "xg":
		// Measured from a recording of a Yamaha XG module's metronome: the bell is very bright, two partials near 3.1 and
		// 8.0 kHz that ring for about half a second; the click is a short ping near 2.1 kHz with noise on it.
		p := makeBeat("woodblock", 20, 0, 6000, 2150, 2150, 2150)
		p.Ticks[0].Analog = &BeatAnalog{ClickMs: 10, PitchHz: 6000, Noise: 1, BellHz: 3094, BellMs: 600, BellDb: -3, Bell2Hz: 7974, Bell2Db: 3}
		for i := 1; i < 4; i++ {
			p.Ticks[i].Analog = &BeatAnalog{ClickMs: 85, PitchHz: 2150, Noise: 1, NoiseHz: 2500, NoiseQ: 1.8, BellMs: 800, BellDb: -6, Bell2Db: -6}
		}
		return p
	case "gs":
		// Measured from a recording of a Roland GS module's metronome: the bell is mostly a partial near 5.5 kHz with a
		// weaker one near 2.05 kHz, ringing for about 1.3 seconds; the click is duller, with a woody body near 1.1 kHz.
		p := makeBeat("woodblock", 20, 0, 4300, 1150, 1150, 1150)
		p.Ticks[0].Analog = &BeatAnalog{ClickMs: 10, PitchHz: 4300, Noise: 1, BellHz: 5476, BellMs: 1200, BellDb: -8, Bell2Hz: 2053, Bell2Db: -15}
		for i := 1; i < 4; i++ {
			p.Ticks[i].Analog = &BeatAnalog{ClickMs: 65, PitchHz: 1150, Noise: 1, NoiseHz: 1400, NoiseQ: 1, BellMs: 800, BellDb: -6, Bell2Db: -6}
		}
		return p
	case "logic":
		// A short sine click in C minor: G on the first beat, C on the others, and E flat, a little stronger, on each
		// group of three in 6/8, 9/8 and 12/8. D is the C an octave up, for a division.
		p := makeBeat("sine", 40, -4, 783.99, 523.25, 622.25, 1046.5, "decay")
		p.Gain[2], p.HasGain[2] = -2, true
		p.SetSignature("6/8", BeatPattern{"ABBCBB", 1})
		p.SetSignature("9/8", BeatPattern{"ABBCBBCBB", 1})
		p.SetSignature("12/8", BeatPattern{"ABBCBBCBBCBB", 1})
		return p
	}
	return makeBeat("woodblock", 20, -3.25, 1050, 700, 880, 525)
}

// mechanicalBeat is a pendulum metronome: A is a tick with a bell on it, B a tock a little lower, C a tick, D a softer tick
// with a bell for a division. The pattern alternates tick and tock. The bell is C6 as on a Roland metronome (1046.5 Hz), or
// F sharp 5 as on a Yamaha (739.99 Hz). A Roland's clicks are duller and ring a little, like an odd woodblock (a longer
// click at a lower pitch with a little tone mixed in); a Yamaha's are brighter and shorter, all noise. The noise is a wide
// band rather than a narrow ring, so the clicks do not sound like notes.
func mechanicalBeat(bellHz, clickMs, noise, q, a, b, c, d float64) *BeatProfile {
	p := makeBeat("woodblock", 20, -3, a, b, c, d)
	for i, hz := range []float64{a, b, c, d} {
		an := NewBeatAnalog()
		an.ClickMs, an.PitchHz, an.Noise, an.NoiseQ = clickMs, hz, noise, q
		if i == 3 {
			an.ClickMs = clickMs * 2 / 3
		}
		p.Ticks[i].Analog = an
	}
	p.Ticks[0].Analog.BellHz, p.Ticks[0].Analog.BellMs, p.Ticks[0].Analog.BellDb = bellHz, 900, -8
	p.Default = BeatPattern{"ABCB", 1}
	return p
}

func makeBeat(wave string, ms, rel, a, b, c, d float64, envelope ...string) *BeatProfile {
	p := &BeatProfile{Wave: wave, Envelope: "flat", LengthMs: ms, RelativeDb: rel, Default: BeatPattern{"ABBB", 1}}
	if len(envelope) > 0 {
		p.Envelope = envelope[0]
	}
	for i, hz := range []float64{a, b, c, d} {
		p.Ticks[i].Hz = hz
	}
	return p
}

// Clone is a copy that shares no sounds with p.
func (p *BeatProfile) Clone() *BeatProfile {
	c := *p
	c.Signatures = append([]SigPattern(nil), p.Signatures...)
	for i, t := range p.Ticks {
		if t.Analog != nil {
			a := *t.Analog
			c.Ticks[i].Analog = &a
		}
	}
	c.sounds, c.built, c.soundsDir = [4]*Sound{}, false, ""
	return &c
}

// LoadBeatProfile is the profile the mod would use for the saved Beat Tick Sound: a stock sound, or "file:Name" for the
// profile file of that name (Woodblock when there is none or it cannot be read). A sound the mod has since retired is
// still a template here, and the old "custom" is the profile Custom, or failing that the old single file.
func LoadBeatProfile(gameDir, id string) *BeatProfile {
	name, isFile := strings.CutPrefix(id, BeatFilePrefix)
	if id == "custom" {
		name, isFile = "Custom", true
	}
	if !isFile {
		return BeatPreset(id)
	}
	raw, err := os.ReadFile(BeatProfilePath(gameDir, name))
	if err != nil && id == "custom" {
		raw, err = os.ReadFile(beatLegacyPath(gameDir))
	}
	if err != nil || !ValidBeatProfileName(name) {
		return BeatPreset("woodblock")
	}
	p := ParseBeatProfile(decodeUTF8Sig(raw))
	p.Name = name
	return p
}

func clampBeat(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func beatNumber(s string) (float64, bool) {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// ParseBeatProfile reads the file's text; what it cannot read is left as in the Square click preset.
func ParseBeatProfile(text string) *BeatProfile {
	p := BeatPreset("square")
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || line[0] == '#' {
			continue
		}
		w := strings.Fields(line)
		key := strings.ToLower(w[0])
		switch {
		case key == "wave" && len(w) > 1:
			name := strings.ToLower(w[1])
			switch name {
			case "sawtooth":
				name = "saw"
			case "sine/square", "sine-square":
				name = "sinesquare"
			}
			for _, k := range BeatWaves {
				if k == name {
					p.Wave = name
				}
			}
		case key == "envelope" && len(w) > 1 && (strings.EqualFold(w[1], "flat") || strings.EqualFold(w[1], "decay")):
			p.Envelope = strings.ToLower(w[1])
		case key == "length" && len(w) > 1:
			if v, ok := beatNumber(w[1]); ok {
				p.LengthMs = clampBeat(v, beatMinLength, beatMaxLength)
			}
		case key == "volume" && len(w) > 1:
			if v, ok := beatNumber(w[1]); ok {
				p.VolumeDb = clampBeat(v, beatMinVolume, beatMaxVolume)
			}
		case key == "relative" && len(w) > 1:
			if v, ok := beatNumber(w[1]); ok {
				p.RelativeDb = clampBeat(v, beatMinRelative, beatMaxRelative)
			}
		case key == "gain" && len(w) > 2 && len(w[1]) == 1 && strings.ToUpper(w[1])[0] >= 'B' && strings.ToUpper(w[1])[0] <= 'D':
			if v, ok := beatNumber(w[2]); ok {
				i := strings.ToUpper(w[1])[0] - 'A'
				p.Gain[i], p.HasGain[i] = clampBeat(v, beatMinRelative, beatMaxRelative), true
			}
		case len(key) == 1 && key[0] >= 'a' && key[0] <= 'd' && len(w) > 1:
			t := &p.Ticks[key[0]-'a']
			second := strings.ToLower(w[1])
			if second == "sample" && len(w) > 2 {
				name := strings.TrimSpace(line[strings.Index(strings.ToLower(line), "sample")+6:])
				if name != "" && !strings.ContainsAny(name, `\/:`) && !strings.Contains(name, "..") {
					t.Sample = name
				}
				t.Analog = nil
			} else if second == "analog" {
				a := NewBeatAnalog()
				for _, kv := range w[2:] {
					k, val, found := strings.Cut(kv, "=")
					v, ok := beatNumber(val)
					if !found || !ok {
						continue
					}
					switch strings.ToLower(k) {
					case "click":
						a.ClickMs = clampBeat(v, 1, 100)
					case "pitch", "body":
						a.PitchHz = clampBeat(v, 100, 8000)
					case "noise":
						a.Noise = clampBeat(v, 0, 1)
					case "bell":
						a.BellHz = 0
						if v > 0 {
							a.BellHz = clampBeat(v, 50, 8000)
						}
					case "noisehz":
						a.NoiseHz = 0
						if v > 0 {
							a.NoiseHz = clampBeat(v, 100, 16000)
						}
					case "q":
						a.NoiseQ = 0
						if v > 0 {
							a.NoiseQ = clampBeat(v, 0.3, 10)
						}
					case "bell2":
						a.Bell2Hz = 0
						if v > 0 {
							a.Bell2Hz = clampBeat(v, 50, 12000)
						}
					case "bell2db":
						a.Bell2Db = clampBeat(v, beatMinRelative, beatMaxRelative)
					case "bellms":
						a.BellMs = clampBeat(v, 50, 3000)
					case "belldb":
						a.BellDb = clampBeat(v, beatMinRelative, beatMaxRelative)
					}
				}
				t.Analog, t.Sample = a, ""
			} else if second == "freq" && len(w) > 2 {
				if v, ok := beatNumber(w[2]); ok {
					t.Hz, t.Sample, t.Analog = clampBeat(v, 20, 20000), "", nil
				}
			} else if v, ok := beatNumber(w[1]); ok {
				t.Hz, t.Sample, t.Analog = clampBeat(v, 20, 20000), "", nil
			}
		case key == "pattern" && len(w) > 2:
			pat, ok := parseBeatPattern(w[2:])
			if !ok {
				continue
			}
			if strings.ToLower(w[1]) == "default" {
				p.Default = pat
			} else {
				p.SetSignature(w[1], pat)
			}
		}
	}
	return p
}

// parseBeatPattern reads "ABBB" and an optional multiplier: x2, 2x, x1/2, 0.5x.
func parseBeatPattern(w []string) (BeatPattern, bool) {
	var sb strings.Builder
	for _, c := range strings.ToUpper(w[0]) {
		if (c >= 'A' && c <= 'D') || c == '-' {
			sb.WriteRune(c)
		}
	}
	if sb.Len() == 0 {
		return BeatPattern{}, false
	}
	letters := sb.String()
	if len(letters) > 64 {
		letters = letters[:64]
	}
	pat := BeatPattern{letters, 1}
	if len(w) > 1 {
		m := strings.Trim(strings.ToLower(w[1]), "x")
		v := 1.0
		if i := strings.Index(m, "/"); i > 0 {
			a, ok1 := beatNumber(m[:i])
			b, ok2 := beatNumber(m[i+1:])
			if ok1 && ok2 && b != 0 {
				v = a / b
			}
		} else if f, ok := beatNumber(m); ok {
			v = f
		}
		pat.Multiplier = clampBeat(v, 0.125, 8)
	}
	return pat, true
}

// SetSignature sets or replaces a time signature's own pattern; the editor keeps them in the order added.
func (p *BeatProfile) SetSignature(sig string, pat BeatPattern) {
	for i := range p.Signatures {
		if p.Signatures[i].Sig == sig {
			p.Signatures[i].BeatPattern = pat
			return
		}
	}
	p.Signatures = append(p.Signatures, SigPattern{sig, pat})
}

// RemoveSignature drops a time signature's own pattern, so it uses the default.
func (p *BeatProfile) RemoveSignature(sig string) {
	for i := range p.Signatures {
		if p.Signatures[i].Sig == sig {
			p.Signatures = append(p.Signatures[:i], p.Signatures[i+1:]...)
			return
		}
	}
}

// BeatNumber is v with up to three decimals and no trailing zeros, as the mod writes numbers.
func BeatNumber(v float64) string {
	s := strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', 3, 64), "0"), ".")
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

// BeatMultiplierText is a multiplier as the file writes it: x2, x1/2.
func BeatMultiplierText(m float64) string {
	if m >= 1 {
		return "x" + BeatNumber(m)
	}
	return "x1/" + BeatNumber(1/m)
}

// Describe is the file's text, with the same header the mod writes.
func (p *BeatProfile) Describe() string {
	var sb strings.Builder
	sb.WriteString("# YargAccess beat ticks. Pick it in the game's Beat Tick Sound. Lines starting with # are ignored.\n")
	sb.WriteString(fmt.Sprintf("# wave: sine, triangle, square, sinesquare (half sine, half square), saw, noise or woodblock. length: milliseconds, %s to %s.\n", BeatNumber(beatMinLength), BeatNumber(beatMaxLength)))
	sb.WriteString("# envelope: flat holds the level for the whole length, decay dies away (noise and woodblock always decay).\n")
	sb.WriteString("# gain B, gain C or gain D (optional): that tick's own decibels under A, instead of relative.\n")
	sb.WriteString(fmt.Sprintf("# volume: decibels, %s to %s. relative: how many decibels B, C and D are under A, %s to %s.\n", BeatNumber(beatMinVolume), BeatNumber(beatMaxVolume), BeatNumber(beatMinRelative), BeatNumber(beatMaxRelative)))
	sb.WriteString("# A to D: a frequency in hertz (20 to 20000), or: sample name.wav (a WAV file in UserData\\YargAccessBeatSamples).\n")
	sb.WriteString("# pattern: a time signature or default, then a letter for each tick (A to D, - for none), then an optional multiplier\n")
	sb.WriteString("# (x1, x2, x4, x1/2, x1/4). Bars with no pattern of their own use default, cut off or filled with its last letter.\n")
	sb.WriteString("wave " + p.Wave + "\n")
	sb.WriteString("envelope " + p.Envelope + "\n")
	sb.WriteString("length " + BeatNumber(p.LengthMs) + "\n")
	sb.WriteString("volume " + BeatNumber(p.VolumeDb) + "\n")
	sb.WriteString("relative " + BeatNumber(p.RelativeDb) + "\n")
	for i := 1; i < 4; i++ {
		if p.HasGain[i] {
			sb.WriteString("gain " + string(rune('A'+i)) + " " + BeatNumber(p.Gain[i]) + "\n")
		}
	}
	for i, t := range p.Ticks {
		what := BeatNumber(t.Hz)
		if t.Sample != "" {
			what = "sample " + t.Sample
		} else if a := t.Analog; a != nil {
			what = "analog click=" + BeatNumber(a.ClickMs) + " pitch=" + BeatNumber(a.PitchHz) + " noise=" + BeatNumber(a.Noise) + noiseHzText(a) + noiseQText(a) +
				" bell=" + BeatNumber(a.BellHz) + " bellms=" + BeatNumber(a.BellMs) + " belldb=" + BeatNumber(a.BellDb)
			if a.Bell2Hz > 0 {
				what += " bell2=" + BeatNumber(a.Bell2Hz) + " bell2db=" + BeatNumber(a.Bell2Db)
			}
		}
		sb.WriteString(string(rune('A'+i)) + " " + what + "\n")
	}
	sb.WriteString("pattern default " + p.Default.Letters + " " + BeatMultiplierText(p.Default.Multiplier) + "\n")
	for _, s := range p.Signatures {
		sb.WriteString("pattern " + s.Sig + " " + s.Letters + " " + BeatMultiplierText(s.Multiplier) + "\n")
	}
	return sb.String()
}

// Save writes the profile to its file in the profile folder, making the folders if they are not there.
func (p *BeatProfile) Save(gameDir string) error {
	if !ValidBeatProfileName(p.Name) {
		return fmt.Errorf("not a profile name: %q", p.Name)
	}
	path := BeatProfilePath(gameDir, p.Name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(p.Describe()), 0o644)
}

// Letter is the tick for position idx of a bar of num/den (0 is the bar's first), 0 to 3 for A to D, or -1 for none.
// A pattern of the signature's own repeats when short and is cut off when long; the default pattern is filled
// out with its last letter.
func (p *BeatProfile) Letter(num, den, idx int) int {
	sig := fmt.Sprintf("%d/%d", num, den)
	var c byte
	found := false
	for _, s := range p.Signatures {
		if s.Sig == sig && s.Letters != "" {
			c, found = s.Letters[idx%len(s.Letters)], true
			break
		}
	}
	if !found {
		l := p.Default.Letters
		if l == "" {
			l = "ABBB"
		}
		if idx < len(l) {
			c = l[idx]
		} else {
			c = l[len(l)-1]
		}
	}
	if c == '-' {
		return -1
	}
	return int(c - 'A')
}

// MultiplierFor is the multiplier of the pattern a bar of num/den uses.
func (p *BeatProfile) MultiplierFor(num, den int) float64 {
	sig := fmt.Sprintf("%d/%d", num, den)
	for _, s := range p.Signatures {
		if s.Sig == sig {
			return s.Multiplier
		}
	}
	return p.Default.Multiplier
}

// ---- the sounds ----

// GainOf is tick i's gain under A in dB: its own when it has one, the relative gain for B, C and D, 0 for A.
func (p *BeatProfile) GainOf(i int) float64 {
	switch {
	case i == 0:
		return 0
	case p.HasGain[i]:
		return p.Gain[i]
	}
	return p.RelativeDb
}

// Sounds are the four ticks A to D, made once (again if the samples folder changes).
func (p *BeatProfile) Sounds(sampleDir string) [4]*Sound {
	if p.built && p.soundsDir == sampleDir {
		return p.sounds
	}
	for i := 0; i < 4; i++ {
		peak := 0.8
		if i > 0 {
			peak = math.Min(0.98, 0.8*math.Pow(10, p.GainOf(i)/20))
		}
		d := p.render(i, peak, sampleDir)
		if d == nil {
			d = BeatPreset("woodblock").render(i, peak, "")
		}
		p.sounds[i] = snd(d)
	}
	p.built, p.soundsDir = true, sampleDir
	return p.sounds
}

func tickSeed(i int) int64 {
	switch i {
	case 0:
		return 64
	case 1:
		return 63
	}
	return int64(63 + i)
}

// samplePath is a sample in the profile's own folder of samples, or failing that in the shared one the single file used.
func (p *BeatProfile) samplePath(sampleDir, sample string) string {
	if p.Name != "" {
		own := filepath.Join(sampleDir, p.Name, sample)
		if _, err := os.Stat(own); err == nil {
			return own
		}
	}
	return filepath.Join(sampleDir, sample)
}

func (p *BeatProfile) render(i int, peak float64, sampleDir string) []float64 {
	t := p.Ticks[i]
	if t.Sample != "" && sampleDir != "" {
		if d := readBeatWav(p.samplePath(sampleDir, t.Sample), peak); d != nil {
			return d
		}
	}
	if t.Analog != nil {
		return renderBeatAnalog(t.Analog, peak, tickSeed(i))
	}
	sec, hz := p.LengthMs/1000, t.Hz
	switch p.Wave {
	case "woodblock":
		return woodblockScaled(hz, peak, tickSeed(i), p.LengthMs/20)
	case "noise":
		return Noise(hz, sec, 0.0002, sec/4, peak, tickSeed(i))
	}
	return beatWave(p.Wave, hz, sec, peak, p.Envelope != "decay")
}

// woodblockScaled is woodblock with how long it rings stretched (1 is the original, 20 ms).
func woodblockScaled(f, peak float64, seed int64, scale float64) []float64 {
	body := Overlay(Tone(f, 0.08*scale, 0.0002, 0.018*scale, 0, 0.8), Tone(f*2.7, 0.05*scale, 0.0002, 0.008*scale, 0, 0.35), 0)
	return Level(Overlay(body, Noise(f*2.2, 0.012*scale, 0.0001, 0.003*scale, 0.5, seed), 0), peak)
}

// beatWave is a tone of a plain wave: flat, holding its level for the whole length with a half millisecond ramp each
// end, or decaying. Square, sine/square and saw are hard-edged, not the softened ones the other sounds use, so a click
// cuts through the mix. A decaying tone fades out over 5 ms, or 2 ms when hard-edged.
func beatWave(wave string, hz, sec, peak float64, flat bool) []float64 {
	n := frames(sec)
	d := make([]float64, n)
	decay, attack := sec/4, 0.0003
	ramp := 0
	if flat {
		attack = math.Min(sec/4, 0.0005)
		ramp = max(1, int(RATE*attack))
	}
	for i := range d {
		t := float64(i) / RATE
		x := t * hz
		x -= math.Floor(x)
		env := 1.0
		if !flat {
			env = math.Exp(-t / decay)
		}
		if t < attack {
			env *= t / attack
		}
		sq := -1.0
		if x < 0.5 {
			sq = 1.0
		}
		sine := math.Sin(2 * math.Pi * x)
		var w float64
		switch wave {
		case "square":
			w = sq
		case "sinesquare":
			w = 0.5*sq + 0.5*sine
		case "saw":
			w = 2*x - 1
		case "triangle":
			w = 1 - 4*math.Abs(x-0.5)
		default:
			w = sine
		}
		d[i] = w * env
	}
	normalize(d, peak)
	fadeLen := RATE / 200
	if flat {
		fadeLen = ramp
	} else if wave == "square" || wave == "sinesquare" || wave == "saw" {
		fadeLen = RATE / 500
	}
	fade := min(n/2, fadeLen)
	for i := 0; i < fade; i++ {
		d[n-1-i] *= float64(i) / float64(fade)
	}
	return d
}

// readBeatWav reads a WAV (8, 16, 24 or 32 bit PCM, or 32 bit float; any channels, mixed to mono; any rate), at
// most two seconds, at RATE and set to the peak. Nil when it cannot be used.
func readBeatWav(path string, peak float64) []float64 {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() > 16*1024*1024 {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) < 44 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil
	}
	pos, tag, ch, rate, bits, dataAt, dataLen := 12, 0, 0, 0, 0, -1, 0
	for pos+8 <= len(b) {
		id := string(b[pos : pos+4])
		ln := int(int32(binary.LittleEndian.Uint32(b[pos+4:])))
		body := pos + 8
		if ln < 0 {
			break
		}
		if id == "fmt " && body+16 <= len(b) {
			tag = int(binary.LittleEndian.Uint16(b[body:]))
			ch = int(binary.LittleEndian.Uint16(b[body+2:]))
			rate = int(binary.LittleEndian.Uint32(b[body+4:]))
			bits = int(binary.LittleEndian.Uint16(b[body+14:]))
			if tag == 0xFFFE && ln >= 26 && body+26 <= len(b) {
				tag = int(binary.LittleEndian.Uint16(b[body+24:]))
			}
		} else if id == "data" {
			dataAt, dataLen = body, min(ln, len(b)-body)
			break
		}
		pos = body + ln + (ln & 1)
	}
	if dataAt < 0 || ch < 1 || rate < 1000 || (tag != 1 && tag != 3) {
		return nil
	}
	bytes := bits / 8
	if bytes < 1 || bytes > 4 || (tag == 3 && bytes != 4) {
		return nil
	}
	frameCount := dataLen / (bytes * ch)
	mono := make([]float64, frameCount)
	for f := 0; f < frameCount; f++ {
		sum := 0.0
		for c := 0; c < ch; c++ {
			at := dataAt + (f*ch+c)*bytes
			var v float64
			switch {
			case tag == 3:
				v = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[at:])))
			case bytes == 1:
				v = (float64(b[at]) - 128) / 128
			case bytes == 2:
				v = float64(int16(binary.LittleEndian.Uint16(b[at:]))) / 32768
			case bytes == 3:
				v = float64((int32(b[at])<<8|int32(b[at+1])<<16|int32(b[at+2])<<24)>>8) / 8388608
			default:
				v = float64(int32(binary.LittleEndian.Uint32(b[at:]))) / 2147483648
			}
			sum += v
		}
		mono[f] = sum / float64(ch)
	}
	outLen := min(int(int64(frameCount)*RATE/int64(rate)), RATE*beatMaxSampleS)
	if outLen < 8 || frameCount == 0 {
		return nil
	}
	d := make([]float64, outLen)
	for i := range d {
		src := float64(i) * float64(rate) / RATE
		i0 := int(src)
		fr := src - float64(i0)
		s0 := mono[min(i0, frameCount-1)]
		s1 := mono[min(i0+1, frameCount-1)]
		d[i] = s0 + (s1-s0)*fr
	}
	mx := 0.0
	for _, v := range d {
		mx = math.Max(mx, math.Abs(v))
	}
	if mx <= 0 {
		return nil
	}
	k := peak / mx
	for i := range d {
		d[i] *= k
	}
	fade := min(outLen/2, RATE/200)
	for i := 0; i < fade; i++ {
		d[outLen-1-i] *= float64(i) / float64(fade)
	}
	return d
}

func noiseQText(a *BeatAnalog) string {
	if a.NoiseQ > 0 {
		return " q=" + BeatNumber(a.NoiseQ)
	}
	return ""
}

func noiseHzText(a *BeatAnalog) string {
	if a.NoiseHz > 0 {
		return " noisehz=" + BeatNumber(a.NoiseHz)
	}
	return ""
}

// renderBeatAnalog is the analog tick: the click is noise through a resonant band-pass centred on the pitch, with a very
// sharp attack (a Noise under 1 mixes in a damped sine at the pitch, for a tonal knock); the bell is a few partials, each dying away faster than the one below. Click
// and bell are each set to a peak of 1, the bell is put its own number of decibels under the click, and the sum is set
// to the peak. It follows the mod's RenderAnalog.
func renderBeatAnalog(a *BeatAnalog, peak float64, seed int64) []float64 {
	clickSec, bellSec := a.ClickMs/1000, 0.0
	if a.BellHz > 0 {
		bellSec = a.BellMs / 1000
	}
	n := max(1, int(RATE*(math.Max(clickSec, bellSec)+0.004)))
	click := make([]float64, n)
	cn := min(n, max(1, int(RATE*clickSec)))
	centre := a.PitchHz
	if a.NoiseHz > 0 {
		centre = a.NoiseHz
	}
	w0 := 2 * math.Pi * math.Min(centre, RATE*0.45) / RATE
	q := 2.0
	if a.NoiseQ > 0 {
		q = a.NoiseQ
	}
	alpha := math.Sin(w0) / (2 * q)
	a0 := 1 + alpha
	b0, b2, a1, a2 := alpha/a0, -alpha/a0, -2*math.Cos(w0)/a0, (1-alpha)/a0
	var x1, x2, y1, y2 float64
	rng := uint32(seed)*2654435761 + 12345
	tauN, tauS := math.Max(clickSec/5, 0.0002), math.Max(clickSec/3, 0.0003)
	for i := 0; i < cn; i++ {
		t := float64(i) / RATE
		rng = rng*1664525 + 1013904223
		x := float64(rng>>8)/float64(1<<24)*2 - 1
		y := b0*x + b2*x2 - a1*y1 - a2*y2
		x2, x1, y2, y1 = x1, x, y1, y
		att := 1.0
		if t < 0.0002 {
			att = t / 0.0002
		}
		click[i] = att * (a.Noise*4*y*math.Exp(-t/tauN) + (1-a.Noise)*math.Sin(2*math.Pi*a.PitchHz*t)*math.Exp(-t/tauS))
	}
	normalize(click, 1)
	if bellSec > 0 {
		bell := make([]float64, n)
		freq := []float64{a.BellHz, a.BellHz * 2.76, a.BellHz * 5.4, a.BellHz * 8.93}
		amp := []float64{1, 0.5, 0.25, 0.12}
		mul := []float64{1, 1.6, 2.2, 2.8}
		if a.Bell2Hz > 0 {
			freq, amp, mul = []float64{a.BellHz, a.Bell2Hz}, []float64{1, math.Pow(10, a.Bell2Db/20)}, []float64{1, 1}
		}
		tau := bellSec / 6.9
		for i := range bell {
			t := float64(i) / RATE
			sum := 0.0
			for k, f := range freq {
				if f >= RATE*0.45 {
					continue
				}
				sum += amp[k] * math.Sin(2*math.Pi*f*t) * math.Exp(-t*mul[k]/tau)
			}
			att := 1.0
			if t < 0.0003 {
				att = t / 0.0003
			}
			bell[i] = att * sum
		}
		normalize(bell, 1)
		g := math.Pow(10, a.BellDb/20)
		for i := range click {
			click[i] += bell[i] * g
		}
	}
	normalize(click, peak)
	fade := min(n/2, RATE/500)
	for i := 0; i < fade; i++ {
		click[n-1-i] *= float64(i) / float64(fade)
	}
	return click
}
