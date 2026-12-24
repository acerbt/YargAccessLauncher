package cuesynth

import "testing"

func TestGroupPattern(t *testing.T) {
	for in, want := range map[string]string{"3+2+2": "ABBCBCB", "3)2)2": "ABBCBCB", "2 + 2 + 3": "ABCBCBB", "2+2": "ABCB", "3+3": "ABBCBB", "4": "ABBB"} {
		if got, ok := GroupPattern(in); !ok || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "3+", "0+2", "20+20", "AB+2", "-3"} {
		if got, ok := GroupPattern(in); ok {
			t.Errorf("%q should not convert, got %q", in, got)
		}
	}
}

func TestLogicMode(t *testing.T) {
	set := LogicClickSet()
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
