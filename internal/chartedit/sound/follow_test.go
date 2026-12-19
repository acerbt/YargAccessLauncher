package sound_test

import (
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/sound"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
)

// The editor's sounds follow the settings the mod saved in the game, with its own Play Style and Call Length.
func TestVoiceFollowsGameSettings(t *testing.T) {
	game := cuesynth.DefaultSettings()
	game.FollowSongKey, game.ToneHolds, game.Mono = true, true, true
	game.ListenRepeat, game.CallLength = true, 4
	game.LookAheadNote, game.LookAheadCount = "eighth", 2
	game.Volumes = map[string]float64{"hit": 0}
	v := sound.NewVoice(game)
	b := v.Base()
	if !b.FollowSongKey || !b.ToneHolds || !b.Mono || b.Volume("hit") != 0 || b.LookAheadNote != "eighth" || b.LookAheadCount != 2 {
		t.Fatalf("game settings not followed: %+v", b)
	}
	if b.ListenRepeat || b.CallLength != 2 {
		t.Fatalf("the editor keeps its own Play Style and Call Length: %+v", b)
	}
	// A look-ahead chosen in the editor's settings is in milliseconds and replaces a note value.
	s := sound.Apply(b, sound.PlayOptions{LeadMs: 250})
	if s.LookAheadMs != 250 || s.LookAheadNote != "" {
		t.Fatalf("lead %d %q", s.LookAheadMs, s.LookAheadNote)
	}
	if sound.Apply(b, sound.PlayOptions{}).LookAheadNote != "eighth" {
		t.Fatal("the game's note value was lost")
	}
	// Without a game: the mod's defaults, with Cue Repeated Notes on.
	d := sound.NewVoice(nil).Base()
	if d.FollowSongKey || d.ToneHolds || !d.CueRepeats || d.LookAheadMs != 300 {
		t.Fatalf("defaults: %+v", d)
	}
}

// With Follow the song's key the voice remakes its banks only when the song's keys change.
func TestVoiceSetKeys(t *testing.T) {
	game := cuesynth.DefaultSettings()
	game.FollowSongKey = true
	v := sound.NewVoice(game)
	segs := []chartfile.KeySegment{{Start: 0, Tonic: 2, Minor: false}}
	v.SetKeys(segs)
	v.SetKeys(segs)
	v.SetKeys(nil)
	off := sound.NewVoice(cuesynth.DefaultSettings())
	off.SetKeys(segs)
}
