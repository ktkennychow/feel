//go:build ebitenginevmguest

package feel

import "testing"

func TestAnotherDefaultIsReportedToTheLab(t *testing.T) {
	active = true
	defer func() { active = false }()
	read := func(def float64) []float64 {
		Num("test.radius", def)
		if k := collect().Knobs; len(k) == 1 {
			return k[0].Def
		}
		return nil
	}
	read(13)
	if got := read(8); len(got) != 1 || got[0] != 8 {
		t.Fatalf("a new default was reported as %v, want [8]", got)
	}
	if got := read(8); got != nil {
		t.Fatalf("the same default was reported again: %v", got)
	}
	// The ticks of a test do not move, so this is a second default in one tick.
	if got := read(13); got != nil {
		t.Fatalf("a game with several defaults in one tick was reported again: %v", got)
	}
}
