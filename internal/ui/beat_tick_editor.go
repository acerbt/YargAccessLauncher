package ui

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/lxn/walk"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/bass"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/sound"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
)

// The beat tick editor: the mod's Beat Tick Sound profiles, laid out like a DAW's metronome settings. Each profile is a file in
// UserData\YargAccessBeatTicks in the game folder (its WAV samples in the Samples folder there), which the mod lists in its
// Beat Tick Sound setting after the stock woodblock, and the song preview reads for the same setting.

// Each tick is a frequency or a sample, as in a DAW's metronome settings; every frequency has the one waveform and length. The
// waveform names are in the order of cuesynth.TickWaves.
var (
	tickKindNames = []string{"Frequency", "Sample file"}
	tickWaveNames = []string{"Woodblock", "Sine wave", "Square wave", "Triangle wave", "Triangle plus square wave"}
)

const tickSampleKind = 1

// The place of the sine wave in the waveforms.
const tickSineWave = 1

var (
	tickSigChoices = []string{"Default", "2/4", "3/4", "4/4", "5/4", "6/4", "7/4", "3/8", "5/8", "6/8", "7/8", "9/8", "12/8", "2/2", "3/2"}
	tickSigPattern = regexp.MustCompile(`^(\d{1,2})\s*/\s*(\d{1,2})$`)
)

// The notes of the Logic style's selectors, and what each tick is for there.
var (
	tickNotes     = cuesynth.TickNotes()
	tickNoteRoles = []string{"Down beat note, tick A", "Beat note, tick B", "Semi-strong beat note, tick C", "Extra note, tick D"}
)

func tickNoteNames() []string {
	names := make([]string, len(tickNotes))
	for i, n := range tickNotes {
		names[i] = n.Name
	}
	return names
}

type tickRow struct {
	sourceRow *walk.Composite
	valueRow  *walk.Composite
	noteRow   *walk.Composite
	note      *walk.ComboBox
	source    *walk.ComboBox
	hzLabel   *walk.Label
	hz        *walk.NumberEdit
	noteBtn   *walk.PushButton
	fileLabel *walk.Label
	file      *walk.LineEdit
	browse    *walk.PushButton
}

type tickEditor struct {
	w       *MainWindow
	dlg     *walk.Dialog
	gameDir string
	dir     string
	set     *cuesynth.TickSet // the profile being edited: its patterns are kept here, its sounds are read from the boxes
	saved   string

	// name is the profile being edited; names are all the profiles, as the Profile list shows them.
	name    string
	names   []string
	loading bool
	profile *walk.ComboBox
	mode    *walk.ComboBox

	tick    [cuesynth.TickSlots]tickRow
	waveRow *walk.Composite
	wave    *walk.ComboBox
	msRow   *walk.Composite
	ms      *walk.NumberEdit
	toneRow *walk.Composite
	tone    *walk.NumberEdit
	voices  *walk.ComboBox
	vol     *walk.NumberEdit
	rel     *walk.NumberEdit
	sig     *walk.ComboBox
	letters *walk.LineEdit
	list    *ReportList
}

// openFolder opens the folder of the profile files, making it first so there is a folder to open.
func (e *tickEditor) openFolder() {
	if err := os.MkdirAll(filepath.Join(e.dir, "Samples"), 0o755); err != nil {
		errorBox(e.dlg, "Cannot make the beat tick folder: "+err.Error(), "Beat tick editor")
		return
	}
	e.w.OpenFolder(e.dir)
}

func (w *MainWindow) openBeatEditor() {
	e := &tickEditor{w: w, gameDir: w.cfg.ResolvedGameDir()}
	e.dir = cuesynth.TickDirFor(e.gameDir)
	e.names = cuesynth.TickNames(e.dir)
	if len(e.names) == 0 {
		// The first profile: the stock woodblock cannot be edited, so start from a copy of it.
		name, from, ok := e.askProfile("Make your first beat tick profile", false, false)
		if !ok || from == nil {
			return
		}
		from.Name = name
		if err := cuesynth.SaveTickSet(e.dir, from); err != nil {
			errorBox(w, "Cannot save the profile: "+err.Error(), "Beat tick editor")
			return
		}
		e.names = cuesynth.TickNames(e.dir)
	}
	e.name = e.names[0]
	e.set, _ = cuesynth.LoadTickSet(e.dir, e.name)
	e.set.Name = e.name
	e.saved = e.set.Text()
	e.run()
}

func (e *tickEditor) numberRow(parent walk.Container, text string, lo, hi float64, decimals int) *walk.NumberEdit {
	r := row(parent)
	label(r, text)
	n := must(walk.NewNumberEdit(r))
	n.SetDecimals(decimals)
	n.SetRange(lo, hi)
	n.SetSpinButtonsVisible(true)
	name(n, text)
	nameChild(n, "Edit", text)
	r.Layout().(*walk.BoxLayout).SetStretchFactor(n, 1)
	return n
}

func (e *tickEditor) run() {
	dlg := must(walk.NewDialog(e.w))
	e.dlg = dlg
	dlg.SetTitle("Beat tick editor")
	dlg.SetLayout(vbox(8, 8))
	wrapLabel(dlg, "Each profile is a Beat Tick Sound of your own. Save, then in the game pick it in Beat Tick Sound, after the stock woodblock; "+
		"a new profile shows when the game next starts. The chart preview plays the same sound. Four ticks, A to D, and a pattern for each "+
		"time signature says which plays on each count of a bar. The first tick of a bar is usually A.")

	cols := row(dlg)
	left := must(walk.NewComposite(cols))
	left.SetLayout(vbox(0, 6))
	right := must(walk.NewComposite(cols))
	right.SetLayout(vbox(0, 6))
	cols.Layout().(*walk.BoxLayout).SetStretchFactor(left, 1)
	cols.Layout().(*walk.BoxLayout).SetStretchFactor(right, 1)

	// Left: the profile, then its four ticks.
	r := row(left)
	e.profile = dropDown(r, "Profile:", e.names)
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.profile, 1)
	e.profile.CurrentIndexChanged().Attach(e.onProfileChosen)
	button(r, "&New profile...", e.onNewProfile)
	button(r, "Rena&me...", e.onRenameProfile)
	button(r, "&Delete profile", e.onDeleteProfile)

	r = row(left)
	e.mode = dropDown(r, "Editor mode:", []string{"Standard", "Logic style, a note for each tick"})
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.mode, 1)
	e.mode.CurrentIndexChanged().Attach(e.onModeChosen)

	for i := 0; i < cuesynth.TickSlots; i++ {
		i := i
		letter := string(rune('A' + i))
		t := &e.tick[i]
		r = row(left)
		t.sourceRow = r
		t.source = dropDown(r, "Tick "+letter+" is a:", tickKindNames)
		r.Layout().(*walk.BoxLayout).SetStretchFactor(t.source, 1)
		t.source.CurrentIndexChanged().Attach(func() { e.showTick(i) })

		r = row(left)
		t.valueRow = r
		t.hzLabel = label(r, "Tick "+letter+" frequency in hertz:")
		t.hz = must(walk.NewNumberEdit(r))
		t.hz.SetDecimals(2)
		t.hz.SetRange(40, 12000)
		t.hz.SetSpinButtonsVisible(true)
		name(t.hz, "Tick "+letter+" frequency in hertz")
		nameChild(t.hz, "Edit", "Tick "+letter+" frequency in hertz")
		r.Layout().(*walk.BoxLayout).SetStretchFactor(t.hz, 1)
		t.noteBtn = button(r, "Note...", func() {
			e.pickNote(e.dlg, "Tick "+letter+" note", 40, 12000, t.hz.Value(), func(hz float64) { t.hz.SetValue(hz) })
		})
		t.noteBtn.Accessibility().SetName("Pick a note for tick " + letter + " frequency")
		t.fileLabel = label(r, "Tick "+letter+" sample file:")
		t.file = must(walk.NewLineEdit(r))
		t.file.SetReadOnly(true)
		name(t.file, "Tick "+letter+" sample file")
		r.Layout().(*walk.BoxLayout).SetStretchFactor(t.file, 1)
		t.browse = button(r, "Browse...", func() { e.browseSample(i) })
		t.browse.Accessibility().SetName("Browse for tick " + letter + " sample")

		t.noteRow = row(left)
		t.note = dropDown(t.noteRow, tickNoteRoles[i]+":", tickNoteNames())
		t.noteRow.Layout().(*walk.BoxLayout).SetStretchFactor(t.note, 1)
	}

	// After the last tick, the waveform and length of every tick that is a frequency; they show only when one is.
	e.waveRow = row(left)
	e.wave = dropDown(e.waveRow, "Waveform of the frequencies:", tickWaveNames)
	e.waveRow.Layout().(*walk.BoxLayout).SetStretchFactor(e.wave, 1)
	e.wave.CurrentIndexChanged().Attach(e.showWave)
	e.msRow = row(left)
	label(e.msRow, "Length of the frequencies in milliseconds:")
	e.ms = must(walk.NewNumberEdit(e.msRow))
	e.ms.SetDecimals(0)
	e.ms.SetRange(2, 250)
	e.ms.SetSpinButtonsVisible(true)
	name(e.ms, "Length of the frequencies in milliseconds")
	nameChild(e.ms, "Edit", "Length of the frequencies in milliseconds")
	e.msRow.Layout().(*walk.BoxLayout).SetStretchFactor(e.ms, 1)
	e.toneRow = row(left)
	label(e.toneRow, "Tone, how long the click rings, 0 to 1:")
	e.tone = must(walk.NewNumberEdit(e.toneRow))
	e.tone.SetDecimals(2)
	e.tone.SetRange(0, 1)
	e.tone.SetIncrement(0.05)
	e.tone.SetSpinButtonsVisible(true)
	name(e.tone, "Tone, how long the click rings, 0 to 1")
	nameChild(e.tone, "Edit", "Tone, how long the click rings, 0 to 1")
	e.toneRow.Layout().(*walk.BoxLayout).SetStretchFactor(e.tone, 1)
	pr := row(left)
	e.voices = dropDown(pr, "Voices:", []string{"Mono, only the count's own sound", "Poly, the beat note on every count, two notes on the down beat", "Poly, three notes on the down beat"})
	pr.Layout().(*walk.BoxLayout).SetStretchFactor(e.voices, 1)

	// The volume of the whole metronome, and what B, C and D are relative to A, so that they are always that much quieter.
	vr := row(left)
	label(vr, "Volume of the metronome in dB:")
	e.vol = must(walk.NewNumberEdit(vr))
	e.vol.SetDecimals(1)
	e.vol.SetRange(-60, 3)
	e.vol.SetSpinButtonsVisible(true)
	name(e.vol, "Volume of the metronome in dB")
	nameChild(e.vol, "Edit", "Volume of the metronome in dB")
	vr.Layout().(*walk.BoxLayout).SetStretchFactor(e.vol, 1)
	rr := row(left)
	label(rr, "Volume of ticks B, C and D relative to A in dB:")
	e.rel = must(walk.NewNumberEdit(rr))
	e.rel.SetDecimals(1)
	e.rel.SetRange(-60, 12)
	e.rel.SetSpinButtonsVisible(true)
	name(e.rel, "Volume of ticks B, C and D relative to A in dB")
	nameChild(e.rel, "Edit", "Volume of ticks B, C and D relative to A in dB")
	rr.Layout().(*walk.BoxLayout).SetStretchFactor(e.rel, 1)

	// Right: the patterns.
	label(right, "Patterns (a tick for each count of the bar):")
	e.list = NewReportList(right, []Column{{"Time signature", 120}, {"Pattern", 280}}, "Patterns")
	e.list.SetMinMaxSize(walk.Size{Height: 150}, walk.Size{})
	e.list.OnSelected(e.onListSelected)

	r = row(right)
	label(r, "Time signature, or Default for the rest:")
	e.sig = must(walk.NewComboBox(r))
	e.sig.SetModel(tickSigChoices)
	e.sig.SetCurrentIndex(0)
	name(e.sig, "Time signature, or Default for the rest")
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.sig, 1)
	e.sig.CurrentIndexChanged().Attach(e.onSigChosen)

	r = row(right)
	label(r, "Pattern letters A to D and -, or groups like 3+2+2:")
	e.letters = must(walk.NewLineEdit(r))
	e.letters.SetMaxLength(2 * cuesynth.MaxTickPattern)
	name(e.letters, "Pattern letters A to D and -, or groups like 3+2+2")
	e.letters.EditingFinished().Attach(e.convertGroups)
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.letters, 1)

	r = row(right)
	button(r, "&Set this pattern", e.onSetPattern)
	button(r, "&Remove this pattern", e.onRemovePattern)
	hspacer(r)

	wrapLabel(right, "A bar with no pattern of its own uses Default, and with no default either it is an A and then B on every other "+
		"count. A pattern shorter than the bar starts again from its first letter; a longer one is cut off. Each bar starts the pattern again. "+
		"Groups become letters: A starts the bar, C starts each later group and B is every other count, so 3+2+2 is ABBCBCB.")

	buttons := row(dlg)
	button(buttons, "&Play test", e.onPlay)
	button(buttons, "Play the &four sounds", e.onPlaySounds)
	button(buttons, "&Save", e.onSave)
	button(buttons, "Open the f&older", e.openFolder)
	hspacer(buttons)
	closeBtn := button(buttons, "&Close", func() { dlg.Cancel() })
	dlg.SetCancelButton(closeBtn)
	// Closing in any way, Escape and the close button too, asks first when there is something unsaved.
	dlg.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if e.dirty() && !confirm(dlg, "Close without saving your changes?", "Beat tick editor", walk.MsgBoxIconQuestion) {
			*canceled = true
		}
	})
	enterActivates(dlg, nil)

	e.fill(e.set)
	e.selectProfile(e.name)
	dlg.SetMinMaxSize(walk.Size{Width: 960, Height: 640}, walk.Size{})
	dlg.Starting().Attach(func() { e.profile.SetFocus() })
	dlg.Run()
	bass.StopStream()
}

// fill shows a profile in the controls.
func (e *tickEditor) fill(p *cuesynth.TickSet) {
	e.set = p.Clone()
	for i := range e.tick {
		t := &e.tick[i]
		s := p.Sounds[i]
		if s.Sample {
			t.source.SetCurrentIndex(tickSampleKind)
		} else {
			t.source.SetCurrentIndex(0)
		}
		t.hz.SetValue(s.Hz)
		t.file.SetText(s.File)
		t.note.SetCurrentIndex(cuesynth.NearestTickNote(tickNotes, s.Hz))
		e.showTick(i)
	}
	// A Logic style profile has no waveform of the standard list: it gets a sine if the mode is changed.
	e.wave.SetCurrentIndex(tickSineWave)
	for k, w := range cuesynth.TickWaves[:len(tickWaveNames)] {
		if w == p.Wave {
			e.wave.SetCurrentIndex(k)
		}
	}
	e.ms.SetValue(p.Ms)
	e.tone.SetValue(p.Tone)
	if p.Poly && p.Three {
		e.voices.SetCurrentIndex(2)
	} else if p.Poly {
		e.voices.SetCurrentIndex(1)
	} else {
		e.voices.SetCurrentIndex(0)
	}
	e.vol.SetValue(p.Volume)
	e.rel.SetValue(p.Relative)
	// Showing a profile's mode is not choosing one: nothing is carried across.
	was := e.loading
	e.loading = true
	if p.Logic {
		e.mode.SetCurrentIndex(1)
	} else {
		e.mode.SetCurrentIndex(0)
	}
	e.loading = was
	e.showMode()
	e.refreshList()
	e.loadPattern("Default")
}

// logicMode is whether the editor shows the Logic style's controls.
func (e *tickEditor) logicMode() bool { return e.mode != nil && e.mode.CurrentIndex() == 1 }

// showMode shows the controls of the editor's mode.
func (e *tickEditor) showMode() {
	logic := e.logicMode()
	for i := range e.tick {
		t := &e.tick[i]
		if t.note == nil {
			return
		}
		t.sourceRow.SetVisible(!logic)
		t.valueRow.SetVisible(!logic)
		t.noteRow.SetVisible(logic)
	}
	e.showWave()
}

// onModeChosen carries the frequencies across to the notes, and the notes back.
func (e *tickEditor) onModeChosen() {
	if e.loading || e.tick[0].note == nil {
		return
	}
	logic := e.logicMode()
	for i := range e.tick {
		t := &e.tick[i]
		if logic {
			t.note.SetCurrentIndex(cuesynth.NearestTickNote(tickNotes, t.hz.Value()))
		} else if k := t.note.CurrentIndex(); k >= 0 {
			t.hz.SetValue(tickNotes[k].Hz)
			t.source.SetCurrentIndex(0)
		}
	}
	if !logic && e.wave.CurrentIndex() < 0 {
		e.wave.SetCurrentIndex(tickSineWave)
	}
	e.showMode()
}

// showTick shows the boxes a tick's kind has: a frequency, or a file for a sample.
func (e *tickEditor) showTick(i int) {
	t := &e.tick[i]
	sample := t.source.CurrentIndex() == tickSampleKind
	t.hzLabel.SetVisible(!sample)
	t.hz.SetVisible(!sample)
	t.noteBtn.SetVisible(!sample)
	t.fileLabel.SetVisible(sample)
	t.file.SetVisible(sample)
	t.browse.SetVisible(sample)
	e.showWave()
}

// showWave shows the waveform when any tick is a frequency, and the length too unless the waveform is the woodblock, which has a
// length of its own.
func (e *tickEditor) showWave() {
	if e.wave == nil || e.msRow == nil || e.toneRow == nil {
		return
	}
	anyFreq := false
	for i := range e.tick {
		if e.tick[i].source != nil && e.tick[i].source.CurrentIndex() != tickSampleKind {
			anyFreq = true
		}
	}
	if e.logicMode() {
		e.waveRow.SetVisible(false)
		e.msRow.SetVisible(false)
		e.toneRow.SetVisible(true)
		return
	}
	e.waveRow.SetVisible(anyFreq)
	e.msRow.SetVisible(anyFreq && e.wave.CurrentIndex() > 0)
	e.toneRow.SetVisible(false)
}

// collect is the profile as the controls show it.
func (e *tickEditor) collect() *cuesynth.TickSet {
	p := e.set.Clone()
	p.Name = e.name
	if k := e.wave.CurrentIndex(); k >= 0 && k < len(cuesynth.TickWaves) {
		p.Wave = cuesynth.TickWaves[k]
	}
	p.Ms = e.ms.Value()
	p.Tone = e.tone.Value()
	p.Poly = e.voices.CurrentIndex() >= 1
	p.Three = e.voices.CurrentIndex() == 2
	p.Volume, p.Relative = e.vol.Value(), e.rel.Value()
	for i := range e.tick {
		t := &e.tick[i]
		s := &p.Sounds[i]
		s.Sample = t.source.CurrentIndex() == tickSampleKind
		s.Hz = t.hz.Value()
		s.File = ""
		if s.Sample {
			s.File = strings.TrimSpace(t.file.Text())
		}
	}
	p.Logic = e.logicMode()
	if p.Logic {
		p.Wave = "resonant"
		for i := range e.tick {
			hz := p.Sounds[i].Hz
			if k := e.tick[i].note.CurrentIndex(); k >= 0 {
				hz = tickNotes[k].Hz
			}
			p.Sounds[i] = cuesynth.TickSound{Hz: hz}
		}
	}
	return p
}

func (e *tickEditor) dirty() bool { return e.collect().Text() != e.saved }

// browseSample copies a WAV into the Samples folder and names it for a tick.
func (e *tickEditor) browseSample(i int) {
	letter := string(rune('A' + i))
	dlg := &walk.FileDialog{Title: "WAV file for tick " + letter, Filter: "WAV files (*.wav)|*.wav"}
	ok, err := dlg.ShowOpen(e.dlg)
	if err != nil || !ok {
		return
	}
	base := filepath.Base(dlg.FilePath)
	target := cuesynth.TickSamplePath(e.dir, base)
	if target == "" {
		errorBox(e.dlg, "That file's name can't be used. Rename it with letters and digits and try again.", "Beat tick sample")
		return
	}
	if err := copyTickSample(dlg.FilePath, target); err != nil {
		errorBox(e.dlg, "Cannot copy the file: "+err.Error(), "Beat tick sample")
		return
	}
	e.tick[i].file.SetText(base)
	e.w.announce("Tick "+letter+" uses "+base+".", true)
}

func copyTickSample(from, to string) error {
	if a, err := filepath.Abs(from); err == nil {
		if b, err := filepath.Abs(to); err == nil && strings.EqualFold(a, b) {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// pickNote is a list of the notes of standard tuning (A4 is 440 Hz) that fit lo to hi hertz, for filling a frequency. The list is
// a real list, so typing a note's name ("c4", "f sharp") jumps to it, and Enter chooses it.
func (e *tickEditor) pickNote(owner walk.Form, title string, lo, hi, current float64, apply func(hz float64)) {
	type note struct {
		name string
		hz   float64
	}
	names := []string{"C", "C sharp / D flat", "D", "D sharp / E flat", "E", "F", "F sharp / G flat", "G", "G sharp / A flat", "A", "A sharp / B flat", "B"}
	var notes []note
	for m := 12; m <= 135; m++ {
		hz := math.Round(440*math.Pow(2, float64(m-69)/12)*100) / 100
		if hz < lo || hz > hi {
			continue
		}
		n := names[m%12]
		octave := fmt.Sprint(m/12 - 1)
		if strings.Contains(n, " / ") {
			n = strings.Replace(n, " / ", " "+octave+" / ", 1) + " " + octave
		} else {
			n += octave
		}
		notes = append(notes, note{n, hz})
	}
	if len(notes) == 0 {
		return
	}
	dlg := must(walk.NewDialog(owner))
	dlg.SetTitle(title)
	dlg.SetLayout(vbox(8, 8))
	wrapLabel(dlg, "Notes in standard tuning, A4 = 440 Hz. Type a note's name to jump to it, for example C4, then press Enter to use its frequency.")
	list := NewReportList(dlg, []Column{{"Note", 240}, {"Frequency", 110}}, "Notes")
	list.SetMinMaxSize(walk.Size{Height: 260}, walk.Size{})
	best, bestDist := 0, math.MaxFloat64
	for i, n := range notes {
		list.Add(n.name, fmt.Sprintf("%.2f Hz", n.hz))
		if current > 0 {
			if d := math.Abs(math.Log(n.hz / current)); d < bestDist {
				best, bestDist = i, d
			}
		}
	}
	accept := func() {
		if i := list.Selected(); i >= 0 && i < len(notes) {
			apply(notes[i].hz)
			dlg.Accept()
		}
	}
	list.OnActivated(accept)
	b := row(dlg)
	ok := button(b, "OK", accept)
	hspacer(b)
	cancel := button(b, "Cancel", func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cancel)
	dlg.Starting().Attach(func() {
		list.FocusRow(best)
		list.SetFocus()
	})
	dlg.Run()
}

// ---- patterns ----

func (e *tickEditor) refreshList() {
	e.list.DeleteAll()
	e.list.Add("Default", e.set.Default)
	for _, k := range e.set.Signatures() {
		e.list.Add(k, e.set.Patterns[k])
	}
}

// loadPattern shows the pattern a signature has (the default's when it has none of its own).
func (e *tickEditor) loadPattern(sig string) {
	pat := e.set.Default
	if own, ok := e.set.Patterns[sig]; ok {
		pat = own
	}
	e.letters.SetText(pat)
}

func (e *tickEditor) onListSelected() {
	i := e.list.Selected()
	if i < 0 {
		return
	}
	sig := "Default"
	if keys := e.set.Signatures(); i > 0 && i-1 < len(keys) {
		sig = keys[i-1]
	}
	e.sig.SetText(sig)
	e.loadPattern(sig)
}

func (e *tickEditor) onSigChosen() {
	if i := e.sig.CurrentIndex(); i >= 0 && i < len(tickSigChoices) {
		e.loadPattern(tickSigChoices[i])
	}
}

// readSig is the time signature the box holds: "Default", or "6/8" with its numbers.
func (e *tickEditor) readSig() (sig string, num, den int, err error) {
	text := strings.TrimSpace(e.sig.Text())
	if strings.EqualFold(text, "default") || text == "" {
		return "Default", 4, 4, nil
	}
	m := tickSigPattern.FindStringSubmatch(text)
	if m == nil {
		return "", 0, 0, fmt.Errorf("Type a time signature such as 6/8, or Default.")
	}
	fmt.Sscan(m[1], &num)
	fmt.Sscan(m[2], &den)
	if num < 1 || den < 1 || den > 64 || den&(den-1) != 0 {
		return "", 0, 0, fmt.Errorf("A time signature has a top number of 1 to 99 and a bottom number of 1, 2, 4, 8, 16, 32 or 64.")
	}
	return cuesynth.TickKey(num, den), num, den, nil
}

// convertGroups turns group notation in the pattern box into its letters.
func (e *tickEditor) convertGroups() {
	text := e.letters.Text()
	if !strings.ContainsAny(text, "0123456789") {
		return
	}
	if pat, ok := cuesynth.GroupPattern(text); ok {
		e.letters.SetText(pat)
		e.w.announce(strings.TrimSpace(text)+" is "+pat+".", true)
	}
}

// readPattern is the pattern the box holds, as letters, which may be empty.
func (e *tickEditor) readPattern() (string, error) {
	if text := e.letters.Text(); strings.ContainsAny(text, "0123456789") {
		pat, ok := cuesynth.GroupPattern(text)
		if !ok {
			return "", fmt.Errorf("Write groups as numbers joined by +, such as 3+2+2, up to %d counts in all.", cuesynth.MaxTickPattern)
		}
		e.letters.SetText(pat)
		return pat, nil
	}
	if len(strings.ReplaceAll(strings.TrimSpace(e.letters.Text()), " ", "")) > cuesynth.MaxTickPattern {
		return "", fmt.Errorf("A pattern has at most %d counts.", cuesynth.MaxTickPattern)
	}
	var sb strings.Builder
	for _, c := range strings.ToUpper(strings.TrimSpace(e.letters.Text())) {
		switch {
		case c >= 'A' && c <= 'D', c == '-':
			sb.WriteRune(c)
		case c == ' ':
		default:
			return "", fmt.Errorf("A pattern has only the letters A to D, and - for no tick.")
		}
	}
	return sb.String(), nil
}

func (e *tickEditor) onSetPattern() {
	sig, _, _, err := e.readSig()
	if err != nil {
		errorBox(e.dlg, err.Error(), "Beat tick pattern")
		e.sig.SetFocus()
		return
	}
	pat, err := e.readPattern()
	if err != nil {
		errorBox(e.dlg, err.Error(), "Beat tick pattern")
		e.letters.SetFocus()
		return
	}
	if sig == "Default" {
		e.set.Default = pat
		e.refreshList()
		if pat == "" {
			e.w.announce("The default pattern is an A, then B on every other count.", true)
		} else {
			e.w.announce("The default pattern is "+pat+".", true)
		}
		return
	}
	if pat == "" {
		errorBox(e.dlg, "Type the pattern, a letter for each count, such as ABBB.", "Beat tick pattern")
		e.letters.SetFocus()
		return
	}
	e.set.Patterns[sig] = pat
	e.refreshList()
	e.w.announce(fmt.Sprintf("Pattern for %s: %s.", sig, pat), true)
}

func (e *tickEditor) onRemovePattern() {
	sig, _, _, err := e.readSig()
	if err != nil {
		errorBox(e.dlg, err.Error(), "Beat tick pattern")
		e.sig.SetFocus()
		return
	}
	if sig == "Default" {
		e.set.Default = ""
		e.refreshList()
		e.loadPattern("Default")
		e.w.announce("The default pattern is an A, then B on every other count again.", true)
		return
	}
	if _, ok := e.set.Patterns[sig]; !ok {
		e.w.announce(sig+" has no pattern of its own.", true)
		return
	}
	delete(e.set.Patterns, sig)
	e.refreshList()
	e.loadPattern(sig)
	e.w.announce(sig+" uses the default pattern again.", true)
}

// ---- play, save, close ----

func (e *tickEditor) play(plays []*cuesynth.Play, end float64) {
	mix := &sound.Mix{Track: cuesynth.NewCueTrack(plays, end)}
	bass.StopCurrent()
	if _, err := bass.PlayStream(e.gameDir, mix.Source(0, end), 0, 1, 1); err != nil {
		errorBox(e.dlg, "Cannot play the test: "+err.Error()+"\n\nThe test needs YARG installed, for its audio library.", "Beat tick test")
	}
}

func (e *tickEditor) onPlaySounds() {
	plays, end := e.collect().SoundsPlays(e.dir)
	e.play(plays, end)
}

func (e *tickEditor) onPlay() {
	sig, num, den, err := e.readSig()
	if err != nil {
		errorBox(e.dlg, err.Error(), "Beat tick test")
		e.sig.SetFocus()
		return
	}
	test := e.collect()
	// What is typed counts even if it was not set yet.
	if pat, err := e.readPattern(); err == nil {
		if sig == "Default" {
			test.Default = pat
		} else if pat != "" {
			test.Patterns[sig] = pat
		}
	}
	if sig == "Default" {
		// A bar with no pattern of its own: the first of these that has none.
		num, den = 4, 4
		for _, c := range [][2]int{{4, 4}, {3, 4}, {5, 4}, {7, 4}, {6, 4}} {
			if _, own := test.Patterns[cuesynth.TickKey(c[0], c[1])]; !own {
				num, den = c[0], c[1]
				break
			}
		}
	}
	bars := 2
	for 2.0*float64(num)/float64(den)*float64(bars) < 4 {
		bars++
	}
	plays, end := test.BarPlays(e.dir, num, den, 120, bars)
	if plays == nil {
		errorBox(e.dlg, "That time signature can't be played.", "Beat tick test")
		e.sig.SetFocus()
		return
	}
	e.play(plays, end)
	e.w.announce(fmt.Sprintf("Playing %d bars of %d/%d.", bars, num, den), true)
}

func (e *tickEditor) onSave() {
	p := e.collect()
	for i, s := range p.Sounds {
		if s.Sample && s.File == "" {
			errorBox(e.dlg, "Tick "+string(rune('A'+i))+" is a sample file. Browse for its WAV file first.", "Beat tick editor")
			e.tick[i].browse.SetFocus()
			return
		}
	}
	if err := cuesynth.SaveTickSet(e.dir, p); err != nil {
		errorBox(e.dlg, "Cannot save the beat tick profile: "+err.Error(), "Beat tick editor")
		return
	}
	e.set = p
	e.saved = p.Text()
	e.w.announce("Saved "+e.name+". In the game, pick it in Beat Tick Sound; a new profile shows when the game next starts.", true)
}

// ---- profiles ----

// selectProfile shows name as the chosen profile of the Profile list, without acting on the change.
func (e *tickEditor) selectProfile(name string) {
	e.loading = true
	defer func() { e.loading = false }()
	e.names = cuesynth.TickNames(e.dir)
	_ = e.profile.SetModel(e.names)
	for i, n := range e.names {
		if n == name {
			e.profile.SetCurrentIndex(i)
		}
	}
}

// openProfile shows a profile's file in the controls.
func (e *tickEditor) openProfile(name string) {
	p, _ := cuesynth.LoadTickSet(e.dir, name)
	e.name = name
	p.Name = name
	e.fill(p)
	e.saved = e.collect().Text()
	e.selectProfile(name)
}

func (e *tickEditor) onProfileChosen() {
	if e.loading {
		return
	}
	i := e.profile.CurrentIndex()
	if i < 0 || i >= len(e.names) || e.names[i] == e.name {
		return
	}
	if e.dirty() && !confirm(e.dlg, "Switch to another profile without saving your changes to "+e.name+"?", "Beat tick editor", walk.MsgBoxIconQuestion) {
		e.selectProfile(e.name)
		return
	}
	e.openProfile(e.names[i])
	e.w.announce("Editing "+e.name+".", true)
}

// askProfile asks for a name, and for what the profile starts from: the current settings (when there are any to copy) or the stock
// woodblock. With rename set it asks for the name only, and from is nil.
func (e *tickEditor) askProfile(title string, allowCurrent, rename bool) (name string, from *cuesynth.TickSet, ok bool) {
	owner := walk.Form(e.dlg)
	if e.dlg == nil {
		owner = e.w
	}
	dlg := must(walk.NewDialog(owner))
	dlg.SetTitle(title)
	dlg.SetLayout(vbox(8, 8))
	r := row(dlg)
	label(r, "Name:")
	edit := must(walk.NewLineEdit(r))
	edit.SetMaxLength(60)
	name0 := "Name"
	if rename {
		name0 = "New name"
		edit.SetText(e.name)
	}
	edit.Accessibility().SetName(name0)
	r.Layout().(*walk.BoxLayout).SetStretchFactor(edit, 1)
	var combo *walk.ComboBox
	var starts []string
	if !rename {
		if allowCurrent {
			starts = append(starts, "The current settings")
		}
		starts = append(starts, "The stock woodblock", "The Logic style click")
		r = row(dlg)
		combo = dropDown(r, "Start from:", starts)
		r.Layout().(*walk.BoxLayout).SetStretchFactor(combo, 1)
	}
	accept := func() {
		n := strings.TrimSpace(edit.Text())
		if !cuesynth.TickValidName(n) {
			errorBox(dlg, "A profile name can have letters, digits, spaces, dashes, underscores, dots and brackets, up to 60, and is not \"woodblock\".", title)
			return
		}
		for _, have := range cuesynth.TickNames(e.dir) {
			if strings.EqualFold(have, n) && !(rename && have == e.name) {
				errorBox(dlg, "There is already a profile called "+have+".", title)
				return
			}
		}
		name = n
		if combo != nil {
			if allowCurrent && combo.CurrentIndex() == 0 {
				from = e.collect()
			} else if combo.CurrentIndex() == len(starts)-1 {
				from = cuesynth.LogicClickSet()
			} else {
				from = cuesynth.WoodblockSet()
			}
		}
		ok = true
		dlg.Accept()
	}
	b := row(dlg)
	okBtn := button(b, "OK", accept)
	hspacer(b)
	cancel := button(b, "Cancel", func() { dlg.Cancel() })
	dlg.SetDefaultButton(okBtn)
	dlg.SetCancelButton(cancel)
	dlg.Starting().Attach(func() { edit.SetFocus() })
	dlg.Run()
	if from != nil {
		from = from.Clone()
	}
	return
}

func (e *tickEditor) onNewProfile() {
	name, from, ok := e.askProfile("New beat tick profile", true, false)
	if !ok || from == nil {
		return
	}
	// A new profile from the stock woodblock drops what is unsaved in this one, so ask first; from the current settings it carries it along.
	if e.dirty() && from.Text() != e.collect().Text() &&
		!confirm(e.dlg, "Start the new profile without saving your changes to "+e.name+"?", "Beat tick editor", walk.MsgBoxIconQuestion) {
		return
	}
	from.Name = name
	if err := cuesynth.SaveTickSet(e.dir, from); err != nil {
		errorBox(e.dlg, "Cannot save the profile: "+err.Error(), "Beat tick editor")
		return
	}
	e.openProfile(name)
	e.w.announce("Made the profile "+name+".", true)
}

func (e *tickEditor) onRenameProfile() {
	name, _, ok := e.askProfile("Rename the profile "+e.name, false, true)
	if !ok || name == e.name {
		return
	}
	old := e.name
	if err := os.Rename(filepath.Join(e.dir, old+".txt"), filepath.Join(e.dir, name+".txt")); err != nil {
		errorBox(e.dlg, "Cannot rename the profile: "+err.Error(), "Beat tick editor")
		return
	}
	e.name = name
	e.set.Name = name
	e.selectProfile(name)
	e.w.announce(old+" is now called "+name+". A game setting or preset that used the old name needs to be picked again.", true)
}

func (e *tickEditor) onDeleteProfile() {
	if !confirm(e.dlg, "Delete the profile "+e.name+"? Its file is removed; the samples are kept. A preset that names it plays the woodblock instead.", "Delete profile", walk.MsgBoxIconWarning) {
		return
	}
	if err := os.Remove(filepath.Join(e.dir, e.name+".txt")); err != nil && !os.IsNotExist(err) {
		errorBox(e.dlg, "Cannot delete the profile: "+err.Error(), "Delete profile")
		return
	}
	gone := e.name
	rest := cuesynth.TickNames(e.dir)
	if len(rest) == 0 {
		// A profile list that is empty has nothing to edit: close, with nothing left unsaved to ask about.
		e.saved = e.collect().Text()
		e.w.announce("Deleted the profile "+gone+". There are no profiles left.", true)
		e.dlg.Cancel()
		return
	}
	e.openProfile(rest[0])
	e.w.announce("Deleted the profile "+gone+". Editing "+e.name+".", true)
}
