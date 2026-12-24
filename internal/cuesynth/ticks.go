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

// A tick set is the mod's beat tick sound (Metronome.cs): four sounds, A to D, and for each time signature a pattern of letters
// that says which of them plays on each count of a bar. ABBB is a bar of four with the high tick first, ABCBCBC a bar of seven,
// and a dash is a count with no tick. A pattern shorter than the bar starts again from its first letter; a longer one is cut off at
// the end of the bar. A time signature with no pattern of its own uses the default pattern, and with no default either it is an A
// and then B on every other count, which is how Beat Ticks always sounded.
//
// A set is a small text file, UserData\YargAccessBeatTicks\<name>.txt, written and read by the mod and by this launcher:
//
//	wave=sine
//	ms=20
//	volume=0
//	relative=-6
//	A=frequency hz=1050
//	B=frequency hz=700
//	C=sample file=click.wav
//	default=AB
//	7/8=ABCBCBC
//
// As in a DAW's metronome settings, each of the four sounds is a frequency or a sample, and every frequency has the one wave and
// the one length.
//
// The resonant wave is one impulse through a very narrow filter, so it rings as a sine and dies away: tone=0 to 1 sets how long it
// rings, and a higher note dies away sooner. With voices=poly, the beat note B sounds on every count, under A and C (voices=poly3
// puts C on the bar's first count too); with voices=mono a count plays only its own sound.
//
// Sample files are looked for in the Samples folder beside it.

// TickLogic is the name of the built-in click in the style of Logic's. A file of that name is used instead.
const TickLogic = "logic"

// TickSlots is the number of sounds in a set.
const TickSlots = 4

// TickBuiltin is the name of the stock woodblock set, which is not a file.
const TickBuiltin = "woodblock"

// TickWaves are the waves a set's frequencies can have.
var TickWaves = []string{"woodblock", "sine", "square", "triangle", "trisquare", "resonant"}

// MaxTickPattern is the longest pattern.
const MaxTickPattern = 32

// TickSound is one slot's sound.
type TickSound struct {
	Sample bool // a WAV file, not a frequency
	Hz     float64
	File   string
}

// TickSet is a beat tick sound.
type TickSet struct {
	Name string
	// Wave is the wave of every frequency sound, and Ms their length in milliseconds (a woodblock has a length of its own).
	Wave string
	Ms   float64
	// Volume is the whole set's level in dB, and Relative the gain in dB that B, C and D have relative to A, as in a DAW's metronome
	// settings: with 0 and -6, B, C and D are always 6 dB below A.
	Volume, Relative float64
	Tone             float64 // how long the resonant wave rings, 0 to 1
	Poly             bool    // the beat note sounds under the others
	Three            bool    // with Poly, the bar's first count has C as well: three notes
	Sounds           [TickSlots]TickSound
	Logic            bool // the editor shows it as Logic does: a note for each tick
	Default          string
	Patterns         map[string]string // "7/8" -> "ABCBCBC"
}

// WoodblockSet is the stock set: A is the bar's block and B the beat's, as Beat Ticks always sounded, and C and D are two more
// blocks, lower and higher, for patterns that use them.
func WoodblockSet() *TickSet {
	t := &TickSet{Name: TickBuiltin, Wave: "woodblock", Ms: 20, Tone: 0.7, Patterns: map[string]string{}}
	t.Sounds[0] = TickSound{false, 1050, ""}
	t.Sounds[1] = TickSound{false, 700, ""}
	t.Sounds[2] = TickSound{false, 850, ""}
	t.Sounds[3] = TickSound{false, 500, ""}
	t.Relative = -3.3
	return t
}

// LogicClickSet is the built-in click: the resonant wave, G5 for the bar, C5 for every beat and D#5 for the other strong beats,
// sounding together where they meet. Logic numbers middle C as C3, so these are 1568, 1047 and 1245 Hz.
func LogicClickSet() *TickSet {
	t := WoodblockSet()
	t.Name, t.Wave, t.Poly, t.Logic = TickLogic, "resonant", true, true
	for i, hz := range []float64{1567.98, 1046.5, 1244.51, 1046.5} {
		t.Sounds[i] = TickSound{false, hz, ""}
	}
	for k, p := range map[string]string{"2/2": "AB", "2/4": "AB", "3/4": "ABB", "4/4": "ABCB", "5/4": "ABBCB", "6/4": "ABBCBB",
		"3/8": "ABB", "5/8": "ABBCB", "6/8": "ABBCBB", "7/8": "ABCBCBB", "9/8": "ABBCBBCBB", "12/8": "ABBCBBCBBCBB"} {
		t.Patterns[k] = p
	}
	return t
}

// IsTickPattern is whether text is a pattern: one to 32 of A to D and dashes.
func IsTickPattern(p string) bool {
	if p == "" || len(p) > MaxTickPattern {
		return false
	}
	for _, c := range p {
		if (c < 'A' || c > 'D') && c != '-' {
			return false
		}
	}
	return true
}

// GroupPattern turns group notation, such as 3+2+2, into a pattern: A on the bar's first count, C on the first count of each later
// group and B on the rest (3+2+2 is ABBCBCB). The numbers are joined by +. ok is false for anything else.
func GroupPattern(text string) (pattern string, ok bool) {
	var b strings.Builder
	for i, part := range strings.Split(strings.ReplaceAll(text, " ", ""), "+") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 || n > MaxTickPattern || b.Len()+n > MaxTickPattern {
			return "", false
		}
		first := "C"
		if i == 0 {
			first = "A"
		}
		b.WriteString(first + strings.Repeat("B", n-1))
	}
	return b.String(), true
}

// TickNote is a note a tick can have in the Logic style: its name as Logic numbers it (middle C is C3) and its frequency.
type TickNote struct {
	Name string
	Hz   float64
}

// TickNotes are the notes within a tick's 40 to 12000 Hz, lowest first.
func TickNotes() []TickNote {
	names := []string{"C", "C sharp", "D", "D sharp", "E", "F", "F sharp", "G", "G sharp", "A", "A sharp", "B"}
	var notes []TickNote
	for m := 0; m <= 135; m++ {
		hz := math.Round(440*math.Pow(2, float64(m-69)/12)*100) / 100
		if hz >= 40 && hz <= 12000 {
			notes = append(notes, TickNote{fmt.Sprintf("%s %d", names[m%12], m/12-2), hz})
		}
	}
	return notes
}

// NearestTickNote is the place in TickNotes of the note closest to a frequency.
func NearestTickNote(notes []TickNote, hz float64) int {
	best := 0
	for i, n := range notes {
		if math.Abs(math.Log(n.Hz/math.Max(1, hz))) < math.Abs(math.Log(notes[best].Hz/math.Max(1, hz))) {
			best = i
		}
	}
	return best
}

// TickKey is the key of a time signature in Patterns.
func TickKey(num, den int) string { return fmt.Sprintf("%d/%d", num, den) }

// PatternFor is the pattern for a time signature: its own, else the default, else "" (A then B on every other count).
func (t *TickSet) PatternFor(num, den int) string {
	if p, ok := t.Patterns[TickKey(num, den)]; ok {
		return p
	}
	return t.Default
}

// SlotAt is which sound plays on a count of a bar (the first count is 0): 0 to 3 for A to D, or -1 for none.
func (t *TickSet) SlotAt(num, den, count int) int {
	p := t.PatternFor(num, den)
	if p == "" {
		if count == 0 {
			return 0
		}
		return 1
	}
	c := p[max(0, count)%len(p)]
	if c == '-' {
		return -1
	}
	return int(c - 'A')
}

func parseTickSignature(key string) (num, den int, ok bool) {
	n, d, found := strings.Cut(key, "/")
	if !found {
		return 0, 0, false
	}
	num, err1 := strconv.Atoi(n)
	den, err2 := strconv.Atoi(d)
	if err1 != nil || err2 != nil || n == "" || d == "" || n[0] == '+' || d[0] == '+' {
		return 0, 0, false
	}
	return num, den, num >= 1 && num <= 99 && den >= 1 && den <= 64
}

// ParseTickSet reads a set from its file's text. Lines it does not understand are left out, and what is missing is the stock
// woodblock's.
func ParseTickSet(name, text string) *TickSet {
	t := WoodblockSet()
	t.Name = name
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || line[0] == '#' {
			continue
		}
		k, v, found := strings.Cut(line, "=")
		if !found || strings.TrimSpace(k) == "" {
			continue
		}
		key, val := strings.ToUpper(strings.TrimSpace(k)), strings.TrimSpace(v)
		switch {
		case len(key) == 1 && key[0] >= 'A' && key[0] <= 'D':
			parseTickSound(&t.Sounds[key[0]-'A'], val)
		case key == "WAVE":
			for _, w := range TickWaves {
				if strings.EqualFold(w, val) {
					t.Wave = w
				}
			}
		case key == "TONE":
			if f, err := strconv.ParseFloat(val, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
				t.Tone = math.Max(0, math.Min(1, f))
			}
		case key == "MODE":
			t.Logic = strings.EqualFold(val, "logic")
		case key == "VOICES":
			t.Three = strings.EqualFold(val, "poly3")
			t.Poly = t.Three || strings.EqualFold(val, "poly")
		case key == "MS":
			if f, err := strconv.ParseFloat(val, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
				t.Ms = math.Max(2, math.Min(250, f))
			}
		case key == "VOLUME" || key == "RELATIVE":
			if f, err := strconv.ParseFloat(val, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
				if key == "VOLUME" {
					t.Volume = math.Max(-60, math.Min(3, f))
				} else {
					t.Relative = math.Max(-60, math.Min(12, f))
				}
			}
		case key == "DEFAULT":
			val = strings.ToUpper(val)
			if IsTickPattern(val) {
				t.Default = val
			} else {
				t.Default = ""
			}
		default:
			num, den, ok := parseTickSignature(key)
			val = strings.ToUpper(val)
			if ok && IsTickPattern(val) {
				t.Patterns[TickKey(num, den)] = val
			}
		}
	}
	// The resonant wave is the Logic style's, and only its editor mode has it.
	if t.Wave == "resonant" {
		t.Logic = true
	}
	return t
}

// parseTickSound reads a sound's line: frequency or sample, then hz=. The file name is last and runs to the end
// of the line.
func parseTickSound(s *TickSound, val string) {
	file := ""
	if i := strings.Index(strings.ToLower(val), "file="); i >= 0 {
		file = strings.TrimSpace(val[i+5:])
		val = val[:i]
	}
	parts := strings.Fields(val)
	if len(parts) == 0 {
		return
	}
	kind := strings.ToLower(parts[0])
	if kind != "frequency" && kind != "sample" {
		return
	}
	s.Sample, s.File = kind == "sample", file
	for _, p := range parts[1:] {
		k, v, found := strings.Cut(p, "=")
		if !found || k == "" {
			continue
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			continue
		}
		switch strings.ToLower(k) {
		case "hz":
			s.Hz = math.Max(40, math.Min(12000, f))
		}
	}
}

func tickNum(f float64) string { return strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64) }

// Text is the set as the text of its file.
func (t *TickSet) Text() string {
	var b strings.Builder
	b.WriteString("# A beat tick sound: four sounds, A to D, and which plays on each count of a bar.\n")
	if t.Logic {
		b.WriteString("mode=logic\n")
	}
	b.WriteString("wave=" + t.Wave + "\n")
	b.WriteString("ms=" + tickNum(t.Ms) + "\n")
	b.WriteString("volume=" + tickNum(t.Volume) + "\n")
	b.WriteString("relative=" + tickNum(t.Relative) + "\n")
	if t.Wave == "resonant" {
		b.WriteString("tone=" + tickNum(t.Tone) + "\n")
	}
	if t.Poly && t.Three {
		b.WriteString("voices=poly3\n")
	} else if t.Poly {
		b.WriteString("voices=poly\n")
	}
	for i, s := range t.Sounds {
		kind := "frequency"
		if s.Sample {
			kind = "sample"
		}
		fmt.Fprintf(&b, "%c=%s", 'A'+i, kind)
		if !s.Sample {
			b.WriteString(" hz=" + tickNum(s.Hz))
		}
		if s.Sample {
			b.WriteString(" file=" + s.File)
		}
		b.WriteString("\n")
	}
	if t.Default != "" {
		b.WriteString("default=" + t.Default + "\n")
	}
	b.WriteString(t.PatternText("\n"))
	return b.String()
}

// ---- the files ----

// TickValidName is a name that is safe as a file name and as a setting value.
func TickValidName(name string) bool {
	if name == "" || len(name) > 60 || name != strings.TrimSpace(name) || strings.Contains(name, "..") || strings.EqualFold(name, TickBuiltin) {
		return false
	}
	for _, c := range name {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == ' ', c == '-', c == '_', c == '.', c == '(', c == ')':
		case c > 127:
		default:
			return false
		}
	}
	return true
}

// TickSamplePath is a sample's path by its file name, or "" for a name that is not a plain file name.
func TickSamplePath(dir, file string) string {
	if file == "" || file != filepath.Base(file) || strings.ContainsAny(file, `\/:*?"<>|`) {
		return ""
	}
	return filepath.Join(dir, "Samples", file)
}

// TickNames is the names of the sets in a folder, in order; the stock woodblock is not a file and is not in the list.
func TickNames(dir string) []string {
	var names []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		n, ok := strings.CutSuffix(e.Name(), ".txt")
		if e.IsDir() || !ok || !TickValidName(n) {
			continue
		}
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	return names
}

// LoadTickSet is a set by name: the stock woodblock, or the file's. ok is false when there is no such file (the set is the
// woodblock then, as in the mod).
func LoadTickSet(dir, name string) (set *TickSet, ok bool) {
	if name == "" || strings.EqualFold(name, TickBuiltin) {
		return WoodblockSet(), true
	}
	if !TickValidName(name) {
		return WoodblockSet(), false
	}
	raw, err := os.ReadFile(filepath.Join(dir, name+".txt"))
	if err != nil {
		if strings.EqualFold(name, TickLogic) && os.IsNotExist(err) {
			return LogicClickSet(), true
		}
		return WoodblockSet(), false
	}
	return ParseTickSet(name, string(raw)), true
}

// SaveTickSet writes a set as <name>.txt in a folder, making the folder.
func SaveTickSet(dir string, t *TickSet) error {
	if !TickValidName(t.Name) {
		return fmt.Errorf("%q is not a name that can be used", t.Name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, t.Name+".txt"), []byte(t.Text()), 0o644)
}

// ---- the sounds ----

// Render is one slot's sound. A sample that cannot be read is the stock woodblock's sound in that place, so a set is never silent.
func (t *TickSet) Render(slot int, dir string) []float64 {
	d := t.one(slot, dir)
	if !t.Poly || slot == 1 || t.Sounds[slot] == t.Sounds[1] {
		return d
	}
	// The beat note (B) is under every other sound, and with three notes the group note (C) is under the bar's (A) too.
	if slot == 0 && t.Three {
		d = mixTicks(d, t.one(2, dir))
	}
	d = mixTicks(d, t.one(1, dir))
	maxv := 0.0
	for _, v := range d {
		maxv = math.Max(maxv, math.Abs(v))
	}
	if maxv > 0.98 {
		for i := range d {
			d[i] *= 0.98 / maxv
		}
	}
	return d
}

func mixTicks(a, b []float64) []float64 {
	d := make([]float64, max(len(a), len(b)))
	copy(d, a)
	for i, v := range b {
		d[i] += v
	}
	return d
}

func (t *TickSet) one(slot int, dir string) []float64 {
	s := t.Sounds[slot]
	peak := t.peak(slot)
	var d []float64
	switch {
	case s.Sample:
		if p := TickSamplePath(dir, s.File); p != "" {
			d = readTickWav(p, peak)
		}
	case t.Wave == "woodblock":
		d = woodblock(s.Hz, peak, int64(63+slot))
	case t.Wave == "resonant":
		d = resonantTick(s.Hz, t.Tone, peak)
	default:
		d = tickWave(t.Wave, s.Hz, t.Ms/1000, peak)
	}
	if d != nil {
		return d
	}
	w := WoodblockSet().Sounds[slot]
	return woodblock(w.Hz, peak, int64(63+slot))
}

// peak is a slot's level: 0 dB is 0.8, and no sound goes above 0.98.
func (t *TickSet) peak(slot int) float64 {
	db := t.Volume
	if slot > 0 {
		db += t.Relative
	}
	return math.Min(0.98, 0.8*math.Pow(10, db/20))
}

// tickWave is a plain wave at a flat level for its length, with a short fade in and out against clicks, as a DAW's metronome beep
// is. The levels are roughly matched to the ear: a square wave is much louder than a sine at the same peak.
func tickWave(shape string, hz, seconds, peak float64) []float64 {
	n := max(8, int(math.Round(seconds*RATE)))
	d := make([]float64, n)
	gain := 1.0
	switch shape {
	case "square":
		gain = 0.7
	case "trisquare":
		gain = 0.8
	}
	attack := max(1, min(n/4, RATE/1000))
	release := max(1, min(n/2, RATE/250))
	for i := range d {
		sine := math.Sin(2 * math.Pi * hz * float64(i) / RATE)
		tri := 2 / math.Pi * math.Asin(sine)
		sq := 1.0
		if sine < 0 {
			sq = -1
		}
		var v float64
		switch shape {
		case "square":
			v = sq
		case "triangle":
			v = tri
		case "trisquare":
			v = 0.5*tri + 0.5*sq
		default:
			v = sine
		}
		env := 1.0
		if i < attack {
			env = float64(i) / float64(attack)
		} else if i >= n-release {
			env = float64(n-1-i) / float64(release)
		}
		d[i] = v * gain * peak * env
	}
	return d
}

// resonantTick is one impulse through a resonant filter, as Metronome.cs makes it: a sine that dies away, in 0.2 ms (to 1/e) at
// tone 0 to 60 ms at tone 1 for C5 and half as long an octave up, rendered until it is 60 dB down, half a second at most.
func resonantTick(hz, tone, peak float64) []float64 {
	tau := 0.0002 * math.Pow(300, tone) * 1046.5 / hz
	n := max(8, int(math.Min(RATE/2, math.Ceil(tau*6.9*RATE))))
	d := make([]float64, n)
	maxv := 0.0
	for i := range d {
		d[i] = math.Sin(2*math.Pi*hz*float64(i)/RATE) * math.Exp(-float64(i)/(tau*RATE))
		maxv = math.Max(maxv, math.Abs(d[i]))
	}
	fade := min(n/4, RATE/500)
	for i := range d {
		d[i] *= peak / math.Max(1e-9, maxv)
	}
	for i := 0; i < fade; i++ {
		d[n-1-i] *= float64(i) / float64(fade)
	}
	return d
}

const tickMaxSampleSeconds = 2

// readTickWav reads a WAV (8, 16, 24 or 32 bit PCM, or 32 bit float; any channels, mixed to mono; any rate), at most two seconds,
// at the cue rate and set to the given peak. nil when it cannot be used.
func readTickWav(path string, peak float64) []float64 {
	info, err := os.Stat(path)
	if err != nil || info.Size() > 16*1024*1024 {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) < 44 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil
	}
	pos := 12
	tag, ch, rate, bits, dataAt, dataLen := 0, 0, 0, 0, -1, 0
	for pos+8 <= len(b) {
		id := string(b[pos : pos+4])
		l := int(int32(binary.LittleEndian.Uint32(b[pos+4:])))
		body := pos + 8
		if l < 0 {
			break
		}
		if id == "fmt " && body+16 <= len(b) {
			tag = int(binary.LittleEndian.Uint16(b[body:]))
			ch = int(binary.LittleEndian.Uint16(b[body+2:]))
			rate = int(binary.LittleEndian.Uint32(b[body+4:]))
			bits = int(binary.LittleEndian.Uint16(b[body+14:]))
			if tag == 0xFFFE && l >= 26 && body+26 <= len(b) {
				tag = int(binary.LittleEndian.Uint16(b[body+24:]))
			}
		} else if id == "data" {
			dataAt = body
			dataLen = min(l, len(b)-body)
			break
		}
		pos = body + l + (l & 1)
	}
	if dataAt < 0 || ch < 1 || rate < 1000 || (tag != 1 && tag != 3) {
		return nil
	}
	bytes := bits / 8
	if bytes < 1 || bytes > 4 || (tag == 3 && bytes != 4) {
		return nil
	}
	frames := dataLen / (bytes * ch)
	if frames < 1 {
		return nil
	}
	mono := make([]float64, frames)
	for f := 0; f < frames; f++ {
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
				v = float64(int32(uint32(b[at])<<8|uint32(b[at+1])<<16|uint32(b[at+2])<<24)>>8) / 8388608
			default:
				v = float64(int32(binary.LittleEndian.Uint32(b[at:]))) / 2147483648
			}
			sum += v
		}
		mono[f] = sum / float64(ch)
	}
	outLen := min(frames*RATE/rate, RATE*tickMaxSampleSeconds)
	if outLen < 8 {
		return nil
	}
	d := make([]float64, outLen)
	maxv := 0.0
	for i := range d {
		src := float64(i) * float64(rate) / RATE
		i0 := int(src)
		fr := src - float64(i0)
		s0, s1 := mono[min(i0, frames-1)], mono[min(i0+1, frames-1)]
		d[i] = s0 + (s1-s0)*fr
		maxv = math.Max(maxv, math.Abs(d[i]))
	}
	if maxv <= 0 {
		return nil
	}
	k := peak / maxv
	fade := min(outLen/2, RATE/200)
	for i := range d {
		d[i] *= k
	}
	for i := 0; i < fade; i++ {
		d[outLen-1-i] *= float64(i) / float64(fade)
	}
	return d
}

// TickDirFor is the folder of the beat tick sets in a game folder.
func TickDirFor(gameDir string) string {
	return filepath.Join(gameDir, "UserData", "YargAccessBeatTicks")
}

// SoundsPlays is the four sounds of a set one after another, a third of a second apart, and when it ends: what the mod plays when
// a Beat Tick Sound is chosen.
func (t *TickSet) SoundsPlays(dir string) (plays []*Play, end float64) {
	for i := 0; i < TickSlots; i++ {
		plays = append(plays, newPlay(0.1+0.33*float64(i), snd(t.Render(i, dir)), 0, 0.8))
	}
	return plays, 0.1 + 0.33*TickSlots + 0.4
}

// BarPlays is some bars of a time signature played with a set at a tempo, the ticks as the mod puts them with Beat Tick Interval:
// Time signature based, and when it ends. nil when the signature cannot be played.
func (t *TickSet) BarPlays(dir string, num, den int, bpm float64, bars int) (plays []*Play, end float64) {
	if num < 1 || den < 1 || bpm <= 0 || bars < 1 {
		return nil, 0
	}
	quarter := 60 / bpm
	barLen := quarter * 4 * float64(num) / float64(den)
	step := math.Min(quarter, quarter*4/float64(den))
	count := int(math.Round(barLen / step))
	var sounds [TickSlots]*Sound
	for i := range sounds {
		sounds[i] = snd(t.Render(i, dir))
	}
	for b := 0; b < bars; b++ {
		for c := 0; c < count; c++ {
			if slot := t.SlotAt(num, den, c); slot >= 0 {
				plays = append(plays, newPlay(0.1+float64(b)*barLen+float64(c)*step, sounds[slot], 0, 0.8))
			}
		}
	}
	return plays, 0.1 + float64(bars)*barLen + 0.4
}

// Clone is a copy of the set that can be changed without changing this one.
func (t *TickSet) Clone() *TickSet {
	c := *t
	c.Patterns = make(map[string]string, len(t.Patterns))
	for k, v := range t.Patterns {
		c.Patterns[k] = v
	}
	return &c
}

// Signatures is the time signatures that have a pattern of their own, in order ("4/4", "7/8", "12/8").
func (t *TickSet) Signatures() []string {
	keys := make([]string, 0, len(t.Patterns))
	for k := range t.Patterns {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		na, da, _ := parseTickSignature(keys[i])
		nb, db, _ := parseTickSignature(keys[j])
		if na != nb {
			return na < nb
		}
		return da < db
	})
	return keys
}

// PatternText is the time signature patterns, one line each (7/8=ABCBCBC), in order of signature, each line ended with eol.
func (t *TickSet) PatternText(eol string) string {
	var b strings.Builder
	for _, k := range t.Signatures() {
		b.WriteString(k + "=" + t.Patterns[k] + eol)
	}
	return b.String()
}

// SetPatternText replaces the time signature patterns with the lines of text (7/8=abcbcbc; blank lines are left out). The error
// names the first line that is not a time signature, an equals sign and a pattern, and nothing is changed then.
func (t *TickSet) SetPatternText(text string) error {
	patterns := map[string]string{}
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		k, v, found := strings.Cut(line, "=")
		num, den, ok := parseTickSignature(strings.TrimSpace(k))
		v = strings.ToUpper(strings.TrimSpace(v))
		if !found || !ok {
			return fmt.Errorf("%q is not a time signature and a pattern, like 7/8=ABCBCBC", line)
		}
		if !IsTickPattern(v) {
			return fmt.Errorf("The pattern for %d/%d must be one to %d of A, B, C, D and dashes", num, den, MaxTickPattern)
		}
		patterns[TickKey(num, den)] = v
	}
	t.Patterns = patterns
	return nil
}
