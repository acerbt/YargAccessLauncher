package ui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/lxn/walk"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/preview"
)

// The beat tick editor: the mod's Beat Tick Sound profiles, laid out like a DAW's metronome settings. Each profile is
// a file in UserData\YargAccessBeatTicks in the game folder (its WAV samples in UserData\YargAccessBeatSamples\<name>),
// which the mod lists after its stock sounds and the chart preview reads for the same setting.

// Same order as cuesynth.BeatWaves.
var beatWaveLabels = []string{"Sine", "Triangle", "Square", "Sine/Square", "Sawtooth", "Noise", "Woodblock"}

// beatPresets are the templates: every sound the launcher can start a profile from. The first five are the mod's stock sounds.
var beatPresets = []struct{ id, label string }{
	{"woodblock", "Woodblock"}, {"click", "Click"}, {"hihat", "Hi-hat tick"}, {"beep", "Beep"}, {"square", "Square click"}, {"logic", "Logic-style click"}, {"reaper", "Reaper-style click"}, {"analog", "Mechanical metronome"}, {"analogyamaha", "Mechanical metronome (Yamaha-style)"}, {"xg", "XG-style metronome"}, {"gs", "GS-style metronome"},
}

var (
	beatMultLabels = []string{"1/4x", "1/2x", "1x", "2x", "4x"}
	beatMultValues = []float64{0.25, 0.5, 1, 2, 4}
	beatSigChoices = []string{"Default", "2/4", "3/4", "4/4", "5/4", "6/4", "7/4", "3/8", "5/8", "6/8", "7/8", "9/8", "12/8", "2/2", "3/2"}
	sigPattern     = regexp.MustCompile(`^(\d{1,2})\s*/\s*(\d{1,2})$`)
)

type beatTickRow struct {
	source    *walk.ComboBox
	hzLabel   *walk.Label
	hz        *walk.NumberEdit
	gainLabel *walk.Label
	gain      *walk.NumberEdit
	fileLabel *walk.Label
	file      *walk.LineEdit
	browse    *walk.PushButton
	noteBtn   *walk.PushButton
	analogBtn *walk.PushButton
	analog    cuesynth.BeatAnalog
}

type beatEditor struct {
	w       *MainWindow
	dlg     *walk.Dialog
	gameDir string
	p       *cuesynth.BeatProfile
	saved   string

	// name is the profile being edited; names are all the profiles, as the Profile list shows them.
	name    string
	names   []string
	loading bool
	profile *walk.ComboBox

	preset                   *walk.ComboBox
	wave, envelope           *walk.ComboBox
	length, volume, relative *walk.NumberEdit
	tick                     [4]beatTickRow
	prevRelative             float64
	sig                      *walk.ComboBox
	letters                  *walk.LineEdit
	mult                     *walk.ComboBox
	list                     *ReportList
}

// openBeatFolder opens the folder of the profile files, making it first so there is a folder to open.
func (w *MainWindow) openBeatFolder() {
	folder := cuesynth.BeatProfileFolder(w.cfg.ResolvedGameDir())
	if err := os.MkdirAll(folder, 0o755); err != nil {
		errorBox(w, "Cannot make the beat tick folder: "+err.Error(), "Beat tick profiles")
		return
	}
	w.OpenFolder(folder)
}

func (w *MainWindow) openBeatEditor() {
	e := &beatEditor{w: w, gameDir: w.cfg.ResolvedGameDir()}
	// The single file of the first builds becomes the profile Custom, as the mod does when it starts.
	if len(cuesynth.ListBeatProfiles(e.gameDir)) == 0 {
		if err := cuesynth.MigrateLegacyBeatFile(e.gameDir); err != nil {
			errorBox(w, "Cannot move the old beat tick file to a profile: "+err.Error(), "Beat tick editor")
		}
	}
	e.names = cuesynth.ListBeatProfiles(e.gameDir)
	if len(e.names) == 0 {
		// The first profile: the stock sounds cannot be edited, so start from one.
		name, from, ok := e.askProfile("Make your first beat tick profile", false, false)
		if !ok {
			return
		}
		if from == nil {
			return
		}
		from.Name = name
		if err := from.Save(e.gameDir); err != nil {
			errorBox(w, "Cannot save the profile: "+err.Error(), "Beat tick editor")
			return
		}
		e.names = cuesynth.ListBeatProfiles(e.gameDir)
	}
	e.name = e.names[0]
	for _, n := range e.names {
		if n == "Custom" {
			e.name = n
		}
	}
	e.p = cuesynth.LoadBeatProfile(e.gameDir, cuesynth.BeatFilePrefix+e.name)
	e.p.Name = e.name
	e.saved = e.p.Describe()
	e.run()
}

func (e *beatEditor) numberRow(parent walk.Container, text string, lo, hi float64, decimals int) *walk.NumberEdit {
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

func (e *beatEditor) run() {
	dlg := must(walk.NewDialog(e.w))
	e.dlg = dlg
	dlg.SetTitle("Beat tick editor")
	dlg.SetLayout(vbox(8, 8))
	wrapLabel(dlg, "Each profile is a Beat Tick Sound of your own. Save, then in the game pick it in Beat Tick Sound, after the stock sounds; "+
		"a new profile shows when the game next starts. The chart preview plays the same sound. The first tick of a bar is tick A.")

	cols := row(dlg)
	left := must(walk.NewComposite(cols))
	left.SetLayout(vbox(0, 6))
	right := must(walk.NewComposite(cols))
	right.SetLayout(vbox(0, 6))
	cols.Layout().(*walk.BoxLayout).SetStretchFactor(left, 1)
	cols.Layout().(*walk.BoxLayout).SetStretchFactor(right, 1)

	// Left: the profile, then its sound.
	r := row(left)
	e.profile = dropDown(r, "Profile:", e.names)
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.profile, 1)
	e.profile.CurrentIndexChanged().Attach(e.onProfileChosen)
	button(r, "&New profile...", e.onNewProfile)
	button(r, "Rena&me...", e.onRenameProfile)
	button(r, "&Delete profile", e.onDeleteProfile)

	r = row(left)
	var presetLabels []string
	for _, p := range beatPresets {
		presetLabels = append(presetLabels, p.label)
	}
	e.preset = dropDown(r, "Template:", presetLabels)
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.preset, 1)
	button(r, "&Load template", e.onPreset)

	r = row(left)
	e.wave = dropDown(r, "Waveform:", beatWaveLabels)
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.wave, 1)
	r = row(left)
	e.envelope = dropDown(r, "Envelope:", []string{"Flat (holds its level)", "Decay (dies away)"})
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.envelope, 1)
	e.length = e.numberRow(left, "Length in milliseconds:", 2, 250, 0)
	e.volume = e.numberRow(left, "Volume in dB:", -60, 3, 1)
	e.relative = e.numberRow(left, "Relative gain of ticks B, C and D in dB:", -24, 6, 1)
	e.prevRelative = e.relative.Value()
	e.relative.ValueChanged().Attach(e.onRelativeChanged)

	for i := 0; i < 4; i++ {
		i := i
		letter := string(rune('A' + i))
		t := &e.tick[i]
		r = row(left)
		t.source = dropDown(r, "Tick "+letter+" sound:", []string{"Frequency", "Sample", "Analog"})
		r.Layout().(*walk.BoxLayout).SetStretchFactor(t.source, 1)
		t.source.CurrentIndexChanged().Attach(func() { e.showTick(i) })

		r = row(left)
		t.hzLabel = label(r, "Tick "+letter+" frequency in hertz:")
		t.hz = must(walk.NewNumberEdit(r))
		t.hz.SetDecimals(2)
		t.hz.SetRange(20, 20000)
		t.hz.SetSpinButtonsVisible(true)
		name(t.hz, "Tick "+letter+" frequency in hertz")
		nameChild(t.hz, "Edit", "Tick "+letter+" frequency in hertz")
		r.Layout().(*walk.BoxLayout).SetStretchFactor(t.hz, 1)
		t.noteBtn = button(r, "Note...", func() {
			e.pickNote(e.dlg, "Tick "+letter+" note", 20, 20000, t.hz.Value(), func(hz float64) { t.hz.SetValue(hz) })
		})
		t.noteBtn.Accessibility().SetName("Pick a note for tick " + letter + " frequency")
		t.fileLabel = label(r, "Tick "+letter+" sample file:")
		t.file = must(walk.NewLineEdit(r))
		t.file.SetReadOnly(true)
		name(t.file, "Tick "+letter+" sample file")
		r.Layout().(*walk.BoxLayout).SetStretchFactor(t.file, 1)
		t.browse = button(r, "Browse...", func() { e.browseSample(i) })
		t.browse.Accessibility().SetName("Browse for tick " + letter + " sample")
		t.analogBtn = button(r, "Analog settings...", func() { e.editAnalog(i) })
		t.analogBtn.Accessibility().SetName("Tick " + letter + " analog settings")

		if i > 0 {
			r = row(left)
			t.gainLabel = label(r, "Tick "+letter+" gain in dB:")
			t.gain = must(walk.NewNumberEdit(r))
			t.gain.SetDecimals(1)
			t.gain.SetRange(-24, 6)
			t.gain.SetSpinButtonsVisible(true)
			name(t.gain, "Tick "+letter+" gain in dB")
			nameChild(t.gain, "Edit", "Tick "+letter+" gain in dB")
			r.Layout().(*walk.BoxLayout).SetStretchFactor(t.gain, 1)
		}
	}

	// Right: the patterns.
	label(right, "Patterns (a tick for each count of the bar):")
	e.list = NewReportList(right, []Column{{"Time signature", 120}, {"Pattern", 200}, {"Multiplier", 90}}, "Patterns")
	e.list.SetMinMaxSize(walk.Size{Height: 150}, walk.Size{})
	e.list.OnSelected(e.onListSelected)

	r = row(right)
	label(r, "Time signature, or Default for the rest:")
	e.sig = must(walk.NewComboBox(r))
	e.sig.SetModel(beatSigChoices)
	e.sig.SetCurrentIndex(0)
	name(e.sig, "Time signature, or Default for the rest")
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.sig, 1)
	e.sig.CurrentIndexChanged().Attach(e.onSigChosen)

	r = row(right)
	label(r, "Pattern letters, A to D, or - for no tick:")
	e.letters = must(walk.NewLineEdit(r))
	e.letters.SetMaxLength(64)
	name(e.letters, "Pattern letters, A to D, or - for no tick")
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.letters, 1)

	r = row(right)
	e.mult = dropDown(r, "Multiplier:", beatMultLabels)
	e.mult.SetCurrentIndex(2)
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.mult, 1)

	r = row(right)
	button(r, "&Set this pattern", e.onSetPattern)
	button(r, "&Remove this pattern", e.onRemovePattern)
	hspacer(r)

	wrapLabel(right, "A bar with no pattern of its own uses Default, cut off or filled out with its last letter. A pattern "+
		"shorter than the bar repeats. Each bar starts the pattern again. 2x puts two ticks in each count, 1/2x one in every two.")

	buttons := row(dlg)
	button(buttons, "&Play test", e.onPlay)
	button(buttons, "&Save", e.onSave)
	button(buttons, "Open the &folder", func() { e.w.openBeatFolder() })
	hspacer(buttons)
	closeBtn := button(buttons, "&Close", func() { dlg.Cancel() })
	dlg.SetCancelButton(closeBtn)
	// Closing in any way, Escape and the close button too, asks first when there is something unsaved.
	dlg.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if e.collect().Describe() != e.saved &&
			!confirm(dlg, "Close without saving your changes?", "Beat tick editor", walk.MsgBoxIconQuestion) {
			*canceled = true
		}
	})
	enterActivates(dlg, nil)

	e.fill(e.p)
	e.selectProfile(e.name)
	dlg.SetMinMaxSize(walk.Size{Width: 960, Height: 640}, walk.Size{})
	dlg.Starting().Attach(func() { e.profile.SetFocus() })
	dlg.Run()
}

// fill shows a profile in the controls.
func (e *beatEditor) fill(p *cuesynth.BeatProfile) {
	e.p = p
	for i, w := range cuesynth.BeatWaves {
		if w == p.Wave {
			e.wave.SetCurrentIndex(i)
		}
	}
	if p.Envelope == "decay" {
		e.envelope.SetCurrentIndex(1)
	} else {
		e.envelope.SetCurrentIndex(0)
	}
	e.length.SetValue(p.LengthMs)
	e.volume.SetValue(p.VolumeDb)
	e.relative.SetValue(p.RelativeDb)
	e.prevRelative = p.RelativeDb
	for i := range e.tick {
		t := &e.tick[i]
		t.hz.SetValue(p.Ticks[i].Hz)
		if t.gain != nil {
			t.gain.SetValue(p.GainOf(i))
		}
		t.file.SetText(p.Ticks[i].Sample)
		t.analog = *cuesynth.NewBeatAnalog()
		if a := p.Ticks[i].Analog; a != nil {
			t.analog = *a
		}
		switch {
		case p.Ticks[i].Sample != "":
			t.source.SetCurrentIndex(1)
		case p.Ticks[i].Analog != nil:
			t.source.SetCurrentIndex(2)
		default:
			t.source.SetCurrentIndex(0)
		}
		e.showTick(i)
	}
	e.refreshList()
	e.loadPattern("Default")
}

func (e *beatEditor) showTick(i int) {
	t := &e.tick[i]
	sample, analog := t.source.CurrentIndex() == 1, t.source.CurrentIndex() == 2
	t.hzLabel.SetVisible(!sample && !analog)
	t.hz.SetVisible(!sample && !analog)
	t.noteBtn.SetVisible(!sample && !analog)
	t.fileLabel.SetVisible(sample)
	t.file.SetVisible(sample)
	t.browse.SetVisible(sample)
	t.analogBtn.SetVisible(analog)
}

// collect is the profile as the controls show it.
func (e *beatEditor) collect() *cuesynth.BeatProfile {
	p := e.p.Clone()
	p.Name = e.name
	if i := e.wave.CurrentIndex(); i >= 0 && i < len(cuesynth.BeatWaves) {
		p.Wave = cuesynth.BeatWaves[i]
	}
	p.Envelope = "flat"
	if e.envelope.CurrentIndex() == 1 {
		p.Envelope = "decay"
	}
	p.LengthMs, p.VolumeDb, p.RelativeDb = e.length.Value(), e.volume.Value(), e.relative.Value()
	for i := range e.tick {
		t := &e.tick[i]
		if t.source.CurrentIndex() == 1 && strings.TrimSpace(t.file.Text()) != "" {
			p.Ticks[i].Sample = strings.TrimSpace(t.file.Text())
		} else {
			p.Ticks[i].Sample = ""
		}
		p.Ticks[i].Analog = nil
		if t.source.CurrentIndex() == 2 && p.Ticks[i].Sample == "" {
			a := t.analog
			p.Ticks[i].Analog = &a
		}
		p.Ticks[i].Hz = t.hz.Value()
		// A gain that is not the relative gain is the tick's own.
		p.HasGain[i] = false
		if t.gain != nil && t.gain.Value() != p.RelativeDb {
			p.Gain[i], p.HasGain[i] = t.gain.Value(), true
		}
	}
	return p
}

// onRelativeChanged moves the gains that followed the relative gain along with it; a gain set apart stays.
func (e *beatEditor) onRelativeChanged() {
	now := e.relative.Value()
	for i := 1; i < 4; i++ {
		if g := e.tick[i].gain; g != nil && g.Value() == e.prevRelative {
			g.SetValue(now)
		}
	}
	e.prevRelative = now
}

func (e *beatEditor) onPreset() {
	i := e.preset.CurrentIndex()
	if i < 0 {
		return
	}
	// A template is a sound: it keeps the patterns.
	cur := e.collect()
	np := cuesynth.BeatPreset(beatPresets[i].id)
	cur.Wave, cur.Envelope, cur.LengthMs, cur.VolumeDb, cur.RelativeDb, cur.Ticks = np.Wave, np.Envelope, np.LengthMs, np.VolumeDb, np.RelativeDb, np.Ticks
	cur.Gain, cur.HasGain = np.Gain, np.HasGain
	// A template that has patterns of its own (the Logic-style click, the Mechanical metronome) brings them.
	withPatterns := len(np.Signatures) > 0 || np.Default.Letters != "ABBB"
	if withPatterns {
		cur.Default, cur.Signatures = np.Default, np.Signatures
	}
	e.fill(cur)
	msg := "Loaded the " + beatPresets[i].label + " sound. Save to keep it in the profile " + e.name + "."
	if withPatterns {
		msg = "Loaded the " + beatPresets[i].label + " sound and its patterns. Save to keep them in the profile " + e.name + "."
	}
	e.w.announce(msg, true)
}

// editAnalog is the dialog for a tick's analog settings: the click and the bell have times of their own.
func (e *beatEditor) editAnalog(i int) {
	t := &e.tick[i]
	letter := string(rune('A' + i))
	dlg := must(walk.NewDialog(e.dlg))
	dlg.SetTitle("Tick " + letter + " analog settings")
	dlg.SetLayout(vbox(8, 8))
	wrapLabel(dlg, "A pendulum metronome's tick: a short click of noise, like the guitar hit bar's, with a bell that can ring on "+
		"after it. The click length and the bell ring time are separate, so a short click can sit under a long bell.")
	click := e.numberRow(dlg, "Click length in milliseconds:", 1, 100, 0)
	body := e.numberRow(dlg, "Click pitch in hertz, the centre of the noise:", 100, 8000, 0)
	e.noteFor(dlg, body, "click pitch", 100, 8000)
	noise := e.numberRow(dlg, "Noise in the click, 1 for all noise, less to mix in a tone:", 0, 1, 2)
	noiseHz := e.numberRow(dlg, "Noise centre in hertz, or 0 to centre it on the click pitch:", 0, 16000, 0)
	e.noteFor(dlg, noiseHz, "noise centre", 100, 16000)
	sharp := e.numberRow(dlg, "Noise sharpness, 0.3 a wide hiss to 10 a narrow ring, or 0 for the usual 2:", 0, 10, 1)
	bell := e.numberRow(dlg, "Bell pitch in hertz, or 0 for no bell:", 0, 8000, 2)
	e.noteFor(dlg, bell, "bell pitch", 50, 8000)
	bell2 := e.numberRow(dlg, "Second bell pitch in hertz, or 0 for the bell's usual overtones:", 0, 12000, 2)
	e.noteFor(dlg, bell2, "second bell pitch", 50, 12000)
	level2 := e.numberRow(dlg, "Second bell pitch's level in dB under the first:", -24, 6, 1)
	ring := e.numberRow(dlg, "Bell ring time in milliseconds:", 50, 3000, 0)
	level := e.numberRow(dlg, "Bell level in dB under the click:", -24, 6, 1)
	a := t.analog
	click.SetValue(a.ClickMs)
	body.SetValue(a.PitchHz)
	noise.SetValue(a.Noise)
	bell.SetValue(a.BellHz)
	ring.SetValue(a.BellMs)
	level.SetValue(a.BellDb)
	noiseHz.SetValue(a.NoiseHz)
	sharp.SetValue(a.NoiseQ)
	bell2.SetValue(a.Bell2Hz)
	level2.SetValue(a.Bell2Db)
	b := row(dlg)
	ok := button(b, "OK", func() {
		bh := bell.Value()
		if bh > 0 && bh < 50 {
			bh = 50
		}
		nh := noiseHz.Value()
		if nh > 0 && nh < 100 {
			nh = 100
		}
		nq := sharp.Value()
		if nq > 0 && nq < 0.3 {
			nq = 0.3
		}
		b2 := bell2.Value()
		if b2 > 0 && b2 < 50 {
			b2 = 50
		}
		t.analog = cuesynth.BeatAnalog{ClickMs: click.Value(), PitchHz: body.Value(), Noise: noise.Value(), BellHz: bh, BellMs: ring.Value(), BellDb: level.Value(), Bell2Hz: b2, Bell2Db: level2.Value(), NoiseHz: nh, NoiseQ: nq}
		dlg.Accept()
	})
	hspacer(b)
	cancel := button(b, "Cancel", func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cancel)
	dlg.Starting().Attach(func() { click.SetFocus() })
	dlg.Run()
}

// noteFor puts a Note button after a frequency box, in its row.
func (e *beatEditor) noteFor(owner walk.Form, n *walk.NumberEdit, what string, lo, hi float64) {
	b := button(n.Parent(), "Note...", func() {
		e.pickNote(owner, "Note for the "+what, lo, hi, n.Value(), func(hz float64) { n.SetValue(hz) })
	})
	b.Accessibility().SetName("Pick a note for the " + what)
}

// pickNote is a list of the notes of standard tuning (A4 is 440 Hz) that fit lo to hi hertz, for filling a frequency.
// The list is a real list, so typing a note's name ("c4", "f sharp") jumps to it, and Enter chooses it.
func (e *beatEditor) pickNote(owner walk.Form, title string, lo, hi, current float64, apply func(hz float64)) {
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
		if i := strings.Index(n, " "); i > 0 {
			n = n[:i] + " " + n[i+1:] // "C sharp / D flat"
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

func (e *beatEditor) browseSample(i int) {
	letter := string(rune('A' + i))
	dlg := &walk.FileDialog{Title: "WAV file for tick " + letter, Filter: "WAV files (*.wav)|*.wav"}
	ok, err := dlg.ShowOpen(e.dlg)
	if err != nil || !ok {
		return
	}
	// A profile's samples are in a folder of its name, so a profile and its samples can be shared together.
	folder := filepath.Join(cuesynth.BeatSampleFolder(e.gameDir), e.name)
	base := filepath.Base(dlg.FilePath)
	if filepath.Clean(filepath.Dir(dlg.FilePath)) != filepath.Clean(folder) {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			errorBox(e.dlg, "Cannot make the samples folder: "+err.Error(), "Beat tick sample")
			return
		}
		data, err := os.ReadFile(dlg.FilePath)
		if err == nil {
			err = os.WriteFile(filepath.Join(folder, base), data, 0o644)
		}
		if err != nil {
			errorBox(e.dlg, "Cannot copy the file: "+err.Error(), "Beat tick sample")
			return
		}
	}
	e.tick[i].file.SetText(base)
	e.w.announce("Tick "+letter+" uses "+base+".", true)
}

// ---- patterns ----

func multIndex(m float64) int {
	best := 2
	for i, v := range beatMultValues {
		if v == m {
			best = i
		}
	}
	return best
}

func (e *beatEditor) refreshList() {
	e.list.DeleteAll()
	e.list.Add("Default", e.p.Default.Letters, beatMultLabels[multIndex(e.p.Default.Multiplier)])
	for _, s := range e.p.Signatures {
		e.list.Add(s.Sig, s.Letters, beatMultLabels[multIndex(s.Multiplier)])
	}
}

// loadPattern shows the pattern a signature has (the default's when it has none of its own).
func (e *beatEditor) loadPattern(sig string) {
	pat := e.p.Default
	for _, s := range e.p.Signatures {
		if s.Sig == sig {
			pat = s.BeatPattern
		}
	}
	e.letters.SetText(pat.Letters)
	e.mult.SetCurrentIndex(multIndex(pat.Multiplier))
}

func (e *beatEditor) onListSelected() {
	i := e.list.Selected()
	if i < 0 {
		return
	}
	sig := "Default"
	if i > 0 && i-1 < len(e.p.Signatures) {
		sig = e.p.Signatures[i-1].Sig
	}
	e.sig.SetText(sig)
	e.loadPattern(sig)
}

func (e *beatEditor) onSigChosen() {
	if i := e.sig.CurrentIndex(); i >= 0 && i < len(beatSigChoices) {
		e.loadPattern(beatSigChoices[i])
	}
}

// readSig is the time signature the box holds: "Default", or "6/8" with its numbers.
func (e *beatEditor) readSig() (sig string, num, den int, err error) {
	text := strings.TrimSpace(e.sig.Text())
	if strings.EqualFold(text, "default") || text == "" {
		return "Default", 4, 4, nil
	}
	m := sigPattern.FindStringSubmatch(text)
	if m == nil {
		return "", 0, 0, fmt.Errorf("Type a time signature such as 6/8, or Default.")
	}
	fmt.Sscan(m[1], &num)
	fmt.Sscan(m[2], &den)
	if num < 1 || den < 1 || den > 64 || den&(den-1) != 0 {
		return "", 0, 0, fmt.Errorf("A time signature has a bottom number of 1, 2, 4, 8, 16, 32 or 64.")
	}
	return fmt.Sprintf("%d/%d", num, den), num, den, nil
}

// readPattern is the pattern the letters and multiplier hold.
func (e *beatEditor) readPattern() (cuesynth.BeatPattern, error) {
	var sb strings.Builder
	for _, c := range strings.ToUpper(strings.TrimSpace(e.letters.Text())) {
		switch {
		case c >= 'A' && c <= 'D', c == '-':
			sb.WriteRune(c)
		case c == ' ':
		default:
			return cuesynth.BeatPattern{}, fmt.Errorf("A pattern has only the letters A to D, and - for no tick.")
		}
	}
	if sb.Len() == 0 {
		return cuesynth.BeatPattern{}, fmt.Errorf("Type the pattern, a letter for each count, such as ABBB.")
	}
	m := 1.0
	if i := e.mult.CurrentIndex(); i >= 0 && i < len(beatMultValues) {
		m = beatMultValues[i]
	}
	return cuesynth.BeatPattern{Letters: sb.String(), Multiplier: m}, nil
}

func (e *beatEditor) onSetPattern() {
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
		e.p.Default = pat
	} else {
		e.p.SetSignature(sig, pat)
	}
	e.refreshList()
	e.w.announce(fmt.Sprintf("Pattern for %s: %s, %s.", sig, pat.Letters, beatMultLabels[multIndex(pat.Multiplier)]), true)
}

func (e *beatEditor) onRemovePattern() {
	sig, _, _, err := e.readSig()
	if err != nil {
		errorBox(e.dlg, err.Error(), "Beat tick pattern")
		e.sig.SetFocus()
		return
	}
	if sig == "Default" {
		e.p.Default = cuesynth.BeatPattern{Letters: "ABBB", Multiplier: 1}
		e.refreshList()
		e.loadPattern("Default")
		e.w.announce("The default pattern is ABBB, 1x again.", true)
		return
	}
	for _, s := range e.p.Signatures {
		if s.Sig == sig {
			e.p.RemoveSignature(sig)
			e.refreshList()
			e.loadPattern(sig)
			e.w.announce(sig+" uses the default pattern again.", true)
			return
		}
	}
	e.w.announce(sig+" has no pattern of its own.", true)
}

// ---- play, save, close ----

func (e *beatEditor) onPlay() {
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
		} else {
			test.SetSignature(sig, pat)
		}
	}
	if sig == "Default" {
		// A bar with no pattern of its own: the first of these that has none.
		num, den = 4, 4
		for _, c := range [][2]int{{4, 4}, {3, 4}, {5, 4}, {7, 4}, {6, 4}} {
			own := false
			for _, s := range test.Signatures {
				own = own || s.Sig == fmt.Sprintf("%d/%d", c[0], c[1])
			}
			if !own {
				num, den = c[0], c[1]
				break
			}
		}
	}
	bars := 2
	for 2.0*float64(num)/float64(den)*float64(bars) < 4 {
		bars++
	}
	if err := preview.PlayBeatTest(e.gameDir, test, cuesynth.BeatSampleFolder(e.gameDir), num, den, bars); err != nil {
		errorBox(e.dlg, "Cannot play the test: "+err.Error()+"\n\nThe test needs YARG installed, for its audio library.", "Beat tick test")
		return
	}
	e.w.announce(fmt.Sprintf("Playing %d bars of %d/%d.", bars, num, den), true)
}

func (e *beatEditor) onSave() {
	p := e.collect()
	if err := p.Save(e.gameDir); err != nil {
		errorBox(e.dlg, "Cannot save the beat tick profile: "+err.Error(), "Beat tick editor")
		return
	}
	e.p = p
	e.saved = p.Describe()
	e.w.announce("Saved "+e.name+". In the game, pick it in Beat Tick Sound; a new profile shows when the game next starts.", true)
}

// ---- profiles ----

// selectProfile shows name as the chosen profile of the Profile list, without acting on the change.
func (e *beatEditor) selectProfile(name string) {
	e.loading = true
	defer func() { e.loading = false }()
	e.names = cuesynth.ListBeatProfiles(e.gameDir)
	_ = e.profile.SetModel(e.names)
	for i, n := range e.names {
		if n == name {
			e.profile.SetCurrentIndex(i)
		}
	}
}

func (e *beatEditor) dirty() bool { return e.collect().Describe() != e.saved }

// openProfile shows a profile's file in the controls.
func (e *beatEditor) openProfile(name string) {
	p := cuesynth.LoadBeatProfile(e.gameDir, cuesynth.BeatFilePrefix+name)
	e.name = name
	p.Name = name
	e.fill(p)
	e.saved = e.collect().Describe()
	e.selectProfile(name)
}

func (e *beatEditor) onProfileChosen() {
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

// askProfile asks for a name, and for what the profile starts from: the current settings (when there are any to copy) or
// one of the templates. With rename set it asks for the name only, and from is nil.
func (e *beatEditor) askProfile(title string, allowCurrent, rename bool) (name string, from *cuesynth.BeatProfile, ok bool) {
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
	edit.SetMaxLength(64)
	name0 := "Name"
	if rename {
		name0 = "New name"
		edit.SetText(e.name)
	}
	edit.Accessibility().SetName(name0)
	r.Layout().(*walk.BoxLayout).SetStretchFactor(edit, 1)
	var starts []string
	var combo *walk.ComboBox
	if !rename {
		if allowCurrent {
			starts = append(starts, "The current settings")
		}
		for _, t := range beatPresets {
			starts = append(starts, "Template: "+t.label)
		}
		r = row(dlg)
		combo = dropDown(r, "Start from:", starts)
		r.Layout().(*walk.BoxLayout).SetStretchFactor(combo, 1)
		if !allowCurrent {
			// The first profile starts from the Click sound unless there is a reason not to.
			for i, t := range beatPresets {
				if t.id == "click" {
					combo.SetCurrentIndex(i)
				}
			}
		}
	}
	accept := func() {
		n := strings.TrimSpace(edit.Text())
		if !cuesynth.ValidBeatProfileName(n) {
			errorBox(dlg, "A profile name can have letters, digits, spaces and most punctuation, but not any of \\ / : * ? \" < > | and not ..", title)
			return
		}
		for _, have := range cuesynth.ListBeatProfiles(e.gameDir) {
			if strings.EqualFold(have, n) && !(rename && have == e.name) {
				errorBox(dlg, "There is already a profile called "+have+".", title)
				return
			}
		}
		name = n
		if combo != nil {
			k := combo.CurrentIndex()
			if allowCurrent {
				k--
			}
			if k < 0 {
				from = e.collect()
			} else if k < len(beatPresets) {
				from = cuesynth.BeatPreset(beatPresets[k].id)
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

func (e *beatEditor) onNewProfile() {
	name, from, ok := e.askProfile("New beat tick profile", true, false)
	if !ok {
		return
	}
	// A new profile from a template drops what is unsaved in this one, so ask first; from the current settings it carries it along.
	if e.dirty() && !e.copiesCurrent(from) &&
		!confirm(e.dlg, "Start the new profile without saving your changes to "+e.name+"?", "Beat tick editor", walk.MsgBoxIconQuestion) {
		return
	}
	if from == nil {
		return
	}
	from.Name = name
	if err := from.Save(e.gameDir); err != nil {
		errorBox(e.dlg, "Cannot save the profile: "+err.Error(), "Beat tick editor")
		return
	}
	e.openProfile(name)
	e.w.announce("Made the profile "+name+".", true)
}

// copiesCurrent says whether a new profile was started from the controls as they are (a copy of the profile being edited).
func (e *beatEditor) copiesCurrent(from *cuesynth.BeatProfile) bool {
	return from != nil && from.Describe() == e.collect().Describe()
}

func (e *beatEditor) onRenameProfile() {
	name, _, ok := e.askProfile("Rename the profile "+e.name, false, true)
	if !ok || name == e.name {
		return
	}
	old := e.name
	if err := os.Rename(cuesynth.BeatProfilePath(e.gameDir, old), cuesynth.BeatProfilePath(e.gameDir, name)); err != nil {
		// Not saved yet is fine: only the name changes.
		if !os.IsNotExist(err) {
			errorBox(e.dlg, "Cannot rename the profile: "+err.Error(), "Beat tick editor")
			return
		}
	}
	samples := cuesynth.BeatSampleFolder(e.gameDir)
	if _, err := os.Stat(filepath.Join(samples, old)); err == nil {
		if err := os.Rename(filepath.Join(samples, old), filepath.Join(samples, name)); err != nil {
			errorBox(e.dlg, "The profile is renamed, but its samples folder could not be: "+err.Error(), "Beat tick editor")
		}
	}
	e.name = name
	e.selectProfile(name)
	e.w.announce(old+" is now called "+name+". A game setting that used the old name needs to be picked again.", true)
}

func (e *beatEditor) onDeleteProfile() {
	if !confirm(e.dlg, "Delete the profile "+e.name+"? Its file is removed; its samples folder is kept.", "Delete profile", walk.MsgBoxIconWarning) {
		return
	}
	if err := cuesynth.DeleteBeatProfile(e.gameDir, e.name); err != nil && !os.IsNotExist(err) {
		errorBox(e.dlg, "Cannot delete the profile: "+err.Error(), "Delete profile")
		return
	}
	gone := e.name
	rest := cuesynth.ListBeatProfiles(e.gameDir)
	if len(rest) == 0 {
		// A profile list that is empty has nothing to edit: close, with nothing left unsaved to ask about.
		e.saved = e.collect().Describe()
		e.w.announce("Deleted the profile "+gone+". There are no profiles left.", true)
		e.dlg.Cancel()
		return
	}
	e.openProfile(rest[0])
	e.w.announce("Deleted the profile "+gone+". Editing "+e.name+".", true)
}
