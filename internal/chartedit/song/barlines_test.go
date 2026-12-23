package song

import (
	"slices"
	"testing"
)

// The source's bar lines are kept apart from the written BEAT track, which follows the time signatures.
func TestReadMidiKeepsBarLines(t *testing.T) {
	s := New()
	res := s.Res
	track := func(name string, notes ...int) []byte {
		events := []byte{0, 0xFF, 0x03, byte(len(name))}
		events = append(events, name...)
		last := 0
		for _, at := range notes {
			d := at - last
			last = at
			events = append(events, byte(0x80|d>>14&0x7F), byte(0x80|d>>7&0x7F), byte(d&0x7F), 0x90, 12, 100)
		}
		events = append(events, 0, 0xFF, 0x2F, 0)
		return append([]byte{'M', 'T', 'r', 'k', 0, 0, 0, byte(len(events))}, events...)
	}
	mid := []byte{'M', 'T', 'h', 'd', 0, 0, 0, 6, 0, 1, 0, 2, byte(res >> 8), byte(res)}
	mid = append(mid, track("tempo")...)
	mid = append(mid, track("BEAT", 0, 8*res, 16*res)...)

	got, err := ReadMidi(mid, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{0, 8 * res, 16 * res}; !slices.Equal(got.BarLines, want) {
		t.Fatalf("BarLines = %v, want %v", got.BarLines, want)
	}
}
