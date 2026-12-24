package cuesynth

import (
	"slices"
	"testing"
)

// The built-in click: it survives its own file text, and its stacked and single sounds are as long as the mod's.
func TestLogicClickSet(t *testing.T) {
	set, ok := LoadTickSet(t.TempDir(), "logic")
	if !ok || !set.Poly || set.Wave != "resonant" {
		t.Fatalf("logic did not load as the built-in click: %v %+v", ok, set)
	}
	if again := ParseTickSet("x", set.Text()); again.Text() != set.Text() {
		t.Fatalf("text changed:\n%s\n%s", set.Text(), again.Text())
	}
	for slot := range TickSlots {
		if n := len(set.Render(slot, "")); n < 3270 || n > 3340 {
			t.Errorf("slot %d is %d samples, want about 76 ms", slot, n)
		}
	}
	got := ""
	for c := range 7 {
		got += string(rune('A' + set.SlotAt(7, 8, c)))
	}
	if got != "ABCBCBB" {
		t.Errorf("7/8 = %s", got)
	}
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
	if w := WoodblockSet().Text(); ParseTickSet("y", w).Poly {
		t.Error("the woodblock became layered")
	}
}
