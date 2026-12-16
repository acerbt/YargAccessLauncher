package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/lxn/walk"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/preview"
)

// The beat tick editor: the mod's Custom Beat Tick Sound, laid out like a DAW's metronome settings. It edits
// UserData\YargAccessBeatTicks.txt in the game folder, which the mod reads when Beat Tick Sound is Custom and the
// chart preview reads for the same setting.

// Same order as cuesynth.BeatWaves.
var beatWaveLabels = []string{"Sine", "Triangle", "Square", "Sine/Square", "Sawtooth", "Noise", "Woodblock"}

var beatPresets = []struct{ id, label string }{
	{"woodblock", "Woodblock"}, {"click", "Click"}, {"hihat", "Hi-hat tick"}, {"beep", "Beep"}, {"square", "Square click"}, {"logic", "Logic-style click"}, {"reaper", "Reaper-style click"}, {"analog", "Mechanical metronome"},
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
	analogBtn *walk.PushButton
	analog    cuesynth.BeatAnalog
}

type beatEditor struct {
	w       *MainWindow
	dlg     *walk.Dialog
	gameDir string
	p       *cuesynth.BeatProfile
	saved   string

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

// ensureBeatFile makes the custom file if there is none (from the Square click preset), and says whether it did.
func ensureBeatFile(gameDir string) (created bool, err error) {
	if _, e := os.Stat(cuesynth.BeatFilePath(gameDir)); e == nil {
		return false, nil
	}
	return true, cuesynth.BeatPreset("square").Save(gameDir)
}

// openBeatFolder opens the folder of the custom file, making the file first so there is something to edit.
func (w *MainWindow) openBeatFolder() {
	gameDir := w.cfg.ResolvedGameDir()
	if created, err := ensureBeatFile(gameDir); err != nil {
		errorBox(w, "Cannot make the beat tick file: "+err.Error(), "Beat tick file")
		return
	} else if created {
		w.announce("Made the beat tick file from the Square click sound.", false)
	}
	w.OpenFolder(filepath.Dir(cuesynth.BeatFilePath(gameDir)))
}

func (w *MainWindow) openBeatEditor() {
	e := &beatEditor{w: w, gameDir: w.cfg.ResolvedGameDir()}
	e.p = cuesynth.LoadBeatProfile(e.gameDir, "custom")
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
	wrapLabel(dlg, "These are the mod's Custom Beat Tick Sound. Save, then in the game set Beat Tick Sound to Custom (if it already "+
		"is, pick another sound and then Custom again). The chart preview plays the same sound. The first tick of a bar is tick A.")

	cols := row(dlg)
	left := must(walk.NewComposite(cols))
	left.SetLayout(vbox(0, 6))
	right := must(walk.NewComposite(cols))
	right.SetLayout(vbox(0, 6))
	cols.Layout().(*walk.BoxLayout).SetStretchFactor(left, 1)
	cols.Layout().(*walk.BoxLayout).SetStretchFactor(right, 1)

	// Left: the sound.
	r := row(left)
	var presetLabels []string
	for _, p := range beatPresets {
		presetLabels = append(presetLabels, p.label)
	}
	e.preset = dropDown(r, "Preset:", presetLabels)
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.preset, 1)
	button(r, "&Load preset", e.onPreset)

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
		t.hz.SetDecimals(1)
		t.hz.SetRange(20, 20000)
		t.hz.SetSpinButtonsVisible(true)
		name(t.hz, "Tick "+letter+" frequency in hertz")
		nameChild(t.hz, "Edit", "Tick "+letter+" frequency in hertz")
		r.Layout().(*walk.BoxLayout).SetStretchFactor(t.hz, 1)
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
	dlg.SetMinMaxSize(walk.Size{Width: 960, Height: 640}, walk.Size{})
	dlg.Starting().Attach(func() { e.preset.SetFocus() })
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
	t.fileLabel.SetVisible(sample)
	t.file.SetVisible(sample)
	t.browse.SetVisible(sample)
	t.analogBtn.SetVisible(analog)
}

// collect is the profile as the controls show it.
func (e *beatEditor) collect() *cuesynth.BeatProfile {
	p := e.p.Clone()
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
	// A preset is a sound: it keeps the patterns.
	cur := e.collect()
	np := cuesynth.BeatPreset(beatPresets[i].id)
	cur.Wave, cur.Envelope, cur.LengthMs, cur.VolumeDb, cur.RelativeDb, cur.Ticks = np.Wave, np.Envelope, np.LengthMs, np.VolumeDb, np.RelativeDb, np.Ticks
	cur.Gain, cur.HasGain = np.Gain, np.HasGain
	// A preset that has patterns of its own (the Logic-style click, the Mechanical metronome) brings them.
	withPatterns := len(np.Signatures) > 0 || np.Default.Letters != "ABBB"
	if withPatterns {
		cur.Default, cur.Signatures = np.Default, np.Signatures
	}
	e.fill(cur)
	msg := "Loaded the " + beatPresets[i].label + " sound."
	if withPatterns {
		msg = "Loaded the " + beatPresets[i].label + " sound and its patterns."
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
	wrapLabel(dlg, "A pendulum metronome's tick: a click of noise and wood, with a bell that can ring on after it. The click "+
		"length and the bell ring time are separate, so a short click can sit under a long bell. The test and the game use the "+
		"tick's gain as for any other tick.")
	click := e.numberRow(dlg, "Click length in milliseconds:", 1, 100, 0)
	body := e.numberRow(dlg, "Click body pitch in hertz:", 100, 8000, 0)
	noise := e.numberRow(dlg, "Noise in the click, from 0 (a pure tone) to 1 (all noise):", 0, 1, 2)
	bell := e.numberRow(dlg, "Bell pitch in hertz, or 0 for no bell:", 0, 8000, 1)
	ring := e.numberRow(dlg, "Bell ring time in milliseconds:", 50, 3000, 0)
	level := e.numberRow(dlg, "Bell level in dB under the click:", -24, 6, 1)
	a := t.analog
	click.SetValue(a.ClickMs)
	body.SetValue(a.BodyHz)
	noise.SetValue(a.Noise)
	bell.SetValue(a.BellHz)
	ring.SetValue(a.BellMs)
	level.SetValue(a.BellDb)
	b := row(dlg)
	ok := button(b, "OK", func() {
		bh := bell.Value()
		if bh > 0 && bh < 50 {
			bh = 50
		}
		t.analog = cuesynth.BeatAnalog{ClickMs: click.Value(), BodyHz: body.Value(), Noise: noise.Value(), BellHz: bh, BellMs: ring.Value(), BellDb: level.Value()}
		dlg.Accept()
	})
	hspacer(b)
	cancel := button(b, "Cancel", func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cancel)
	dlg.Starting().Attach(func() { click.SetFocus() })
	dlg.Run()
}

func (e *beatEditor) browseSample(i int) {
	letter := string(rune('A' + i))
	dlg := &walk.FileDialog{Title: "WAV file for tick " + letter, Filter: "WAV files (*.wav)|*.wav"}
	ok, err := dlg.ShowOpen(e.dlg)
	if err != nil || !ok {
		return
	}
	folder := cuesynth.BeatSampleFolder(e.gameDir)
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
		errorBox(e.dlg, "Cannot save the beat tick file: "+err.Error(), "Beat tick editor")
		return
	}
	e.p = p
	e.saved = p.Describe()
	e.w.announce("Saved. In the game, set Beat Tick Sound to Custom; if it already is, pick another sound and then Custom again.", true)
}
