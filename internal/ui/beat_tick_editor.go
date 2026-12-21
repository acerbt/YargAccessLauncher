package ui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lxn/walk"
	"github.com/lxn/win"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/bass"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/sound"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/speech"
)

const beatTickHelp = "A beat tick sound has four sounds, A to D. For each time signature a pattern says which of them plays on each " +
	"count of a bar: ABBB for 4/4, ABCBCBC for 7/8, and a dash for a count with no tick. A time signature with no pattern below uses " +
	"the default pattern, and with none of those it is an A and then B on every other count, as Beat Ticks always sounded. A pattern " +
	"shorter than the bar starts again; a longer one is cut off. Choose the sound with Beat Tick Sound in the mod's settings or in a " +
	"preset. The stock woodblock can't be changed, so Save asks for a name."

// tickSourceNames are the kinds of sound a slot can have, in the order of cuesynth.TickSources.
var tickSourceNames = []string{"Woodblock", "Sine wave", "Square wave", "Triangle wave", "Triangle plus square wave", "Sample file"}

// tickEditor is the Beat tick sounds window: one set at a time, as the files in UserData\YargAccessBeatTicks.
type tickEditor struct {
	dlg      *walk.Dialog
	gameDir  string
	dir      string
	files    []string // the sets on disk; the list in the window has the stock woodblock first
	pick     *walk.ComboBox
	current  string // the set shown: cuesynth.TickBuiltin or a file's name
	source   [cuesynth.TickSlots]*walk.ComboBox
	hz       [cuesynth.TickSlots]*walk.LineEdit
	db       [cuesynth.TickSlots]*walk.LineEdit
	ms       [cuesynth.TickSlots]*walk.LineEdit
	file     [cuesynth.TickSlots]*walk.LineEdit
	def      *walk.LineEdit
	patterns *walk.TextEdit
	barSig   *walk.LineEdit
	loading  bool
}

// tickField is a label and a small text box after it.
func tickField(r walk.Container, shown, accessible string, width int) *walk.LineEdit {
	label(r, shown)
	ed := must(walk.NewLineEdit(r))
	name(ed, accessible)
	if width > 0 {
		ed.SetMinMaxSize(walk.Size{Width: width}, walk.Size{Width: width})
	}
	return ed
}

// openBeatTickEditor makes and edits the beat tick sounds the mod's Beat Tick Sound setting names.
func openBeatTickEditor(w *MainWindow) {
	gameDir := w.cfg.ResolvedGameDir()
	e := &tickEditor{gameDir: gameDir, dir: cuesynth.TickDirFor(gameDir), current: cuesynth.TickBuiltin}
	dlg := must(walk.NewDialog(w))
	e.dlg = dlg
	dlg.SetTitle("Beat tick sounds")
	dlg.SetLayout(vbox(8, 6))
	wrapLabel(dlg, beatTickHelp)

	r := row(dlg)
	label(r, "Beat tick sound:")
	e.pick = must(walk.NewDropDownBox(r))
	name(e.pick, "Beat tick sound")
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.pick, 1)
	e.pick.CurrentIndexChanged().Attach(func() {
		if !e.loading {
			e.showIndex(e.pick.CurrentIndex())
		}
	})

	for i := 0; i < cuesynth.TickSlots; i++ {
		letter := string(rune('A' + i))
		r = row(dlg)
		e.source[i] = dropDown(r, "Sound "+letter+" source:", tickSourceNames)
		e.hz[i] = tickField(r, "pitch Hz:", "Sound "+letter+" pitch in hertz", 70)
		e.db[i] = tickField(r, "volume dB:", "Sound "+letter+" volume in decibels", 60)
		e.ms[i] = tickField(r, "length ms:", "Sound "+letter+" length in milliseconds", 60)
		e.file[i] = tickField(r, "sample file:", "Sound "+letter+" sample file", 0)
		r.Layout().(*walk.BoxLayout).SetStretchFactor(e.file[i], 1)
		slot := i
		button(r, "Choose sample for "+letter+"...", func() { e.chooseSample(slot) })
	}

	r = row(dlg)
	e.def = tickField(r, "Default pattern:", "Default pattern", 0)
	r.Layout().(*walk.BoxLayout).SetStretchFactor(e.def, 1)

	label(dlg, "Patterns, one line for each time signature, like 7/8=ABCBCBC:")
	e.patterns = must(walk.NewTextEditWithStyle(dlg, win.WS_VSCROLL))
	name(e.patterns, "Patterns, one line for each time signature")
	e.patterns.SetMinMaxSize(walk.Size{Width: 300, Height: 90}, walk.Size{})
	dlg.Layout().(*walk.BoxLayout).SetStretchFactor(e.patterns, 1)

	r = row(dlg)
	e.barSig = tickField(r, "Play a bar of:", "Time signature to play a bar of", 70)
	e.barSig.SetText("4/4")
	button(r, "Play &bar", e.playBar)
	button(r, "Play the &four sounds", e.playSounds)
	hspacer(r)

	b := row(dlg)
	hspacer(b)
	button(b, "&Save", e.save)
	button(b, "Save &as...", e.saveAs)
	button(b, "&Delete", e.remove)
	closeButton := button(b, "&Close", func() { dlg.Accept() })
	dlg.SetCancelButton(closeButton)

	dlg.SetMinMaxSize(walk.Size{Width: 900, Height: 640}, walk.Size{})
	e.refresh(cuesynth.TickBuiltin)
	dlg.Starting().Attach(func() { e.pick.SetFocus() })
	dlg.Run()
	bass.StopStream()
}

func say(text string) { speech.Speak(text, true) }

func tickNumber(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// refresh lists the sets on disk and shows one.
func (e *tickEditor) refresh(show string) {
	e.files = cuesynth.TickNames(e.dir)
	shown := []string{"Woodblock (stock)"}
	pick := 0
	for i, n := range e.files {
		shown = append(shown, n)
		if strings.EqualFold(n, show) {
			pick = i + 1
		}
	}
	e.loading = true
	e.pick.SetModel(shown)
	e.pick.SetCurrentIndex(pick)
	e.loading = false
	e.showIndex(pick)
}

func (e *tickEditor) showIndex(i int) {
	if i > 0 && i-1 < len(e.files) {
		e.showSet(e.files[i-1])
		return
	}
	e.showSet(cuesynth.TickBuiltin)
}

// showSet puts a set's values in the boxes.
func (e *tickEditor) showSet(setName string) {
	set, _ := cuesynth.LoadTickSet(e.dir, setName)
	e.current = set.Name
	if set.Name == "" || strings.EqualFold(setName, cuesynth.TickBuiltin) {
		e.current = cuesynth.TickBuiltin
	}
	e.loading = true
	defer func() { e.loading = false }()
	for i, s := range set.Sounds {
		idx := 0
		for k, src := range cuesynth.TickSources {
			if src == s.Source {
				idx = k
			}
		}
		e.source[i].SetCurrentIndex(idx)
		e.hz[i].SetText(tickNumber(s.Hz))
		e.db[i].SetText(tickNumber(s.Db))
		e.ms[i].SetText(tickNumber(s.Ms))
		e.file[i].SetText(s.File)
	}
	e.def.SetText(set.Default)
	e.patterns.SetText(set.PatternText("\r\n"))
}

// number reads a box that holds a number in a range; it says what is wrong and returns false otherwise.
func number(box *walk.LineEdit, what string, lo, hi float64) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(box.Text()), 64)
	if err != nil || f < lo || f > hi {
		say(fmt.Sprintf("Type %s from %s to %s.", what, tickNumber(lo), tickNumber(hi)))
		box.SetFocus()
		return 0, false
	}
	return f, true
}

// read makes a set from the boxes. It says what is wrong and returns false when something is.
func (e *tickEditor) read() (*cuesynth.TickSet, bool) {
	set := cuesynth.WoodblockSet()
	set.Name = e.current
	for i := range set.Sounds {
		letter := string(rune('A' + i))
		idx := e.source[i].CurrentIndex()
		if idx < 0 || idx >= len(cuesynth.TickSources) {
			idx = 0
		}
		s := &set.Sounds[i]
		s.Source = cuesynth.TickSources[idx]
		var ok bool
		if s.Hz, ok = number(e.hz[i], "a pitch for sound "+letter, 40, 12000); !ok {
			return nil, false
		}
		if s.Db, ok = number(e.db[i], "a volume for sound "+letter+" in decibels", -60, 3); !ok {
			return nil, false
		}
		if s.Ms, ok = number(e.ms[i], "a length for sound "+letter+" in milliseconds", 2, 250); !ok {
			return nil, false
		}
		s.File = strings.TrimSpace(e.file[i].Text())
		if s.Source == "sample" && s.File == "" {
			say("Sound " + letter + " is a sample. Choose its file.")
			e.file[i].SetFocus()
			return nil, false
		}
	}
	def := strings.ToUpper(strings.TrimSpace(e.def.Text()))
	if def != "" && !cuesynth.IsTickPattern(def) {
		say("The default pattern is one to 32 of A, B, C, D and dashes, or empty.")
		e.def.SetFocus()
		return nil, false
	}
	set.Default = def
	if err := set.SetPatternText(e.patterns.Text()); err != nil {
		say(err.Error())
		e.patterns.SetFocus()
		return nil, false
	}
	return set, true
}

// chooseSample copies a WAV into the Samples folder and names it for a sound.
func (e *tickEditor) chooseSample(slot int) {
	fd := &walk.FileDialog{Title: "Choose a WAV sample for sound " + string(rune('A'+slot)), Filter: "WAV files (*.wav)|*.wav"}
	if ok, _ := fd.ShowOpen(e.dlg); !ok {
		return
	}
	base := filepath.Base(fd.FilePath)
	target := cuesynth.TickSamplePath(e.dir, base)
	if target == "" {
		errorBox(e.dlg, "That file's name can't be used. Rename it with letters and digits and try again.", "Beat tick sounds")
		return
	}
	if err := copyTickSample(fd.FilePath, target); err != nil {
		errorBox(e.dlg, "The sample could not be copied.\n\n"+err.Error(), "Beat tick sounds")
		return
	}
	e.file[slot].SetText(base)
	e.source[slot].SetCurrentIndex(len(cuesynth.TickSources) - 1)
	say(base + " copied to the samples folder.")
	e.file[slot].SetFocus()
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

func (e *tickEditor) play(plays []*cuesynth.Play, end float64) {
	mix := &sound.Mix{Track: cuesynth.NewCueTrack(plays, end)}
	bass.StopCurrent()
	if _, err := bass.PlayStream(e.gameDir, mix.Source(0, end), 0, 1, 1); err != nil {
		say(err.Error())
	}
}

func (e *tickEditor) playSounds() {
	if set, ok := e.read(); ok {
		plays, end := set.SoundsPlays(e.dir)
		e.play(plays, end)
	}
}

// playBar plays two bars of the typed time signature at 120 beats a minute.
func (e *tickEditor) playBar() {
	set, ok := e.read()
	if !ok {
		return
	}
	var num, den int
	if n, err := fmt.Sscanf(strings.TrimSpace(e.barSig.Text()), "%d/%d", &num, &den); err != nil || n != 2 {
		say("Type a time signature like 7/8.")
		e.barSig.SetFocus()
		return
	}
	plays, end := set.BarPlays(e.dir, num, den, 120, 2)
	if plays == nil {
		say("That time signature can't be played.")
		e.barSig.SetFocus()
		return
	}
	e.play(plays, end)
}

func (e *tickEditor) save() {
	if e.current == cuesynth.TickBuiltin {
		e.saveAs()
		return
	}
	set, ok := e.read()
	if !ok {
		return
	}
	if err := cuesynth.SaveTickSet(e.dir, set); err != nil {
		errorBox(e.dlg, "It could not be saved.\n\n"+err.Error(), "Beat tick sounds")
		return
	}
	say("Saved. The game uses it from the next song.")
}

func (e *tickEditor) saveAs() {
	set, ok := e.read()
	if !ok {
		return
	}
	suggestion := e.current
	if suggestion == cuesynth.TickBuiltin {
		suggestion = "My beat ticks"
	}
	newName, ok := promptText(e.dlg, "Save beat tick sound as", "Name:", suggestion)
	if !ok {
		return
	}
	newName = strings.TrimSpace(newName)
	if !cuesynth.TickValidName(newName) {
		warningBox(e.dlg, "That name can't be used. Use letters, digits, spaces, dashes and underscores, up to 60, and not \"woodblock\".", "Beat tick sounds")
		return
	}
	for _, n := range e.files {
		if strings.EqualFold(n, newName) && !strings.EqualFold(n, e.current) &&
			!confirm(e.dlg, n+" already exists. Replace it?", "Beat tick sounds", walk.MsgBoxIconQuestion) {
			return
		}
	}
	set.Name = newName
	if err := cuesynth.SaveTickSet(e.dir, set); err != nil {
		errorBox(e.dlg, "It could not be saved.\n\n"+err.Error(), "Beat tick sounds")
		return
	}
	e.refresh(newName)
	say("Saved as " + newName + ". The game uses it from the next song.")
	e.pick.SetFocus()
}

func (e *tickEditor) remove() {
	if e.current == cuesynth.TickBuiltin {
		say("The stock woodblock can't be deleted.")
		return
	}
	if !confirm(e.dlg, "Delete "+e.current+"? A preset that names it plays the woodblock instead.", "Beat tick sounds", walk.MsgBoxIconQuestion) {
		return
	}
	if err := os.Remove(filepath.Join(e.dir, e.current+".txt")); err != nil {
		errorBox(e.dlg, "It could not be deleted.\n\n"+err.Error(), "Beat tick sounds")
		return
	}
	e.refresh(cuesynth.TickBuiltin)
	say("Deleted.")
	e.pick.SetFocus()
}

// promptText asks for one line of text.
func promptText(owner walk.Form, title, labelText, initial string) (string, bool) {
	dlg := must(walk.NewDialog(owner))
	dlg.SetTitle(title)
	dlg.SetLayout(vbox(8, 6))
	r := row(dlg)
	label(r, labelText)
	ed := must(walk.NewLineEdit(r))
	name(ed, labelText)
	ed.SetText(initial)
	r.Layout().(*walk.BoxLayout).SetStretchFactor(ed, 1)
	got := ""
	buttons := row(dlg)
	hspacer(buttons)
	ok := button(buttons, "OK", func() {
		got = ed.Text()
		dlg.Accept()
	})
	cancel := button(buttons, "Cancel", func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cancel)
	enterActivates(dlg, dlg.DefaultButton)
	dlg.SetMinMaxSize(walk.Size{Width: 420, Height: 120}, walk.Size{})
	dlg.Starting().Attach(func() {
		ed.SetFocus()
		ed.SetTextSelection(0, len(initial))
	})
	return got, dlg.Run() == walk.DlgCmdOK
}
