package cuesynth

import (
	"slices"
	"testing"
)

func TestGroupPattern(t *testing.T) {
	for in, want := range map[string]string{"3+2+2": "ABBCBCB", "2 + 2 + 3": "ABCBCBB", "2+2": "ABCB", "3+3": "ABBCBB", "4": "ABBB"} {
		if got, ok := GroupPattern(in); !ok || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "3+", "0+2", "20+20", "AB+2", "-3", "3)2)2"} {
		if got, ok := GroupPattern(in); ok {
			t.Errorf("%q should not convert, got %q", in, got)
		}
	}
}

func TestLogicMode(t *testing.T) {
	set := ParseTickSet("mine", logicText)
	if !ParseTickSet("x", set.Text()).Logic || ParseTickSet("y", WoodblockSet().Text()).Logic {
		t.Fatal("mode is not kept")
	}
	notes := TickNotes()
	for i, want := range []string{"G 5", "C 5", "D sharp 5", "C 5"} {
		n := notes[NearestTickNote(notes, set.Sounds[i].Hz)]
		if n.Name != want || n.Hz != set.Sounds[i].Hz {
			t.Errorf("slot %d: %v", i, n)
		}
	}
}

// A profile as the editor saves one in the Logic mode, with no patterns.
const logicText = "mode=logic\nwave=resonant\nvoices=poly\nA=frequency hz=1567.98\nB=frequency hz=1046.5\nC=frequency hz=1244.51\nD=frequency hz=1046.5\n"

func pattern(set *TickSet, num, den int) string {
	s := ""
	for c := range num {
		s += string(rune('A' + set.SlotAt(num, den, c)))
	}
	return s
}

func TestLogicDefaults(t *testing.T) {
	set := ParseTickSet("mine", logicText)
	for sig, want := range map[[2]int]string{{4, 4}: "ABBB", {3, 4}: "ABB", {7, 8}: "ABBBBBB", {6, 8}: "ABBCBB", {9, 8}: "ABBCBBCBB"} {
		if got := pattern(set, sig[0], sig[1]); got != want {
			t.Errorf("%v: %s, want %s", sig, got, want)
		}
	}
	if got := pattern(WoodblockSet(), 6, 8); got != "ABBBBB" {
		t.Errorf("the woodblock's 6/8 changed: %s", got)
	}
}

func TestLogicSounds(t *testing.T) {
	set := ParseTickSet("mine", logicText)
	if !ParseTickSet("h", "wave=resonant\n").Logic {
		t.Error("a resonant set is not in the Logic mode")
	}
	short, long := resonantTick(1046.5, 0, 0.8), resonantTick(1046.5, 1, 0.8)
	if len(short) > 100 || len(long) < 15000 {
		t.Errorf("tone runs from %d to %d samples", len(short), len(long))
	}
	two := set.Render(0, "")
	set.Three = true
	if !ParseTickSet("z", set.Text()).Three || slices.Equal(two, set.Render(0, "")) {
		t.Error("three notes on the down beat is not kept or does not sound")
	}
}
