package cuesynth

import (
	"reflect"
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

func TestKeyedBankFollowsKeyChanges(t *testing.T) {
	segs := []chartfile.KeySegment{{Start: 0, Tonic: 9, Minor: true}, {Start: 30, Tonic: 0, Minor: false}}
	b := NewKeyedBank(segs, 0.3, false, false)
	early, late := b.At(5), b.At(40)
	if early == late {
		t.Fatal("same bank for both keys")
	}
	if b.At(30) != late || b.At(29.99) != early || b.At(-1) != early {
		t.Fatal("segments are picked by their start")
	}
	// A minor and C major have different note sounds.
	if reflect.DeepEqual(early.Strike[2], late.Strike[2]) {
		t.Fatal("the key did not change the sounds")
	}
	// One key (or none): the bank itself.
	one := NewKeyedBank(segs[:1], 0.3, false, false)
	if one.At(100) != one {
		t.Fatal("one key")
	}
	same := NewKeyedBank(nil, 0.3, false, false)
	if !reflect.DeepEqual(same.Strike[2], NewBank(9, true, 0.3, false).Strike[2]) {
		t.Fatal("no key is A minor")
	}
}

func TestToneHoldsAreAPitchNotAHiss(t *testing.T) {
	noise := NewBank(9, true, 0.3, false)
	tone := NewKeyedBank(nil, 0.3, false, true)
	if reflect.DeepEqual(noise.Hold[1], tone.Hold[1]) {
		t.Fatal("tone holds sound like noise holds")
	}
	if reflect.DeepEqual(NewKeyBank().Hold(60), NewToneKeyBank().Hold(60)) {
		t.Fatal("tone key holds sound like noise key holds")
	}
}

func TestKeyAndHoldSettingsRead(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir, "[YargAccess]\nCueKey = \"song\"\nHoldSound = \"tone\"\n")
	s := ReadSettings(dir)
	if !s.FollowSongKey || !s.ToneHolds {
		t.Fatalf("%+v", s)
	}
	writeCfg(t, dir, "[YargAccess]\nCueKey = \"other\"\n")
	if s := ReadSettings(dir); s.FollowSongKey || s.ToneHolds {
		t.Fatal("defaults are the same key and noise")
	}
}
