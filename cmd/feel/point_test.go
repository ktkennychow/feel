package main

import (
	"image"
	"reflect"
	"slices"
	"testing"

	"github.com/ktkennychow/feel/internal/wire"
)

func TestDifferLeavesOutNoiseAndMeasureFindsWhatIsNearTheSpot(t *testing.T) {
	const w = 10
	a, b := make([]byte, 4*w*w), make([]byte, 4*w*w)
	noise := make([]bool, w*w)
	b[4*(3*w+4)] = 200 // a change at 4,3
	b[4*(8*w+8)] = 200 // noise at 8,8
	b[4*(1*w+1)] = 5   // too little to count
	noise[8*w+8] = true
	mask, n := differ(a, b, noise)
	box, near := measure(mask, w, area{6, 3.5, 6, 3.5}, 2)
	if n != 1 || box != image.Rect(4, 3, 5, 4) || !near {
		t.Errorf("%d pixels in %v, near %v", n, box, near)
	}
	if _, near := measure(mask, w, area{7, 7, 9, 9}, 0); near {
		t.Error("noise counted as near the spot")
	}
}

func TestNudgeMovesAValueWithinItsLimits(t *testing.T) {
	for _, tc := range []struct {
		knob        wire.Knob
		value, want []float64
	}{
		{wire.Knob{Kind: "number", Limits: []float64{0, 80}}, []float64{70}, []float64{50}},
		{wire.Knob{Kind: "number"}, []float64{0}, []float64{2}},
		{wire.Knob{Kind: "color"}, []float64{200, 10, 128, 255}, []float64{110, 100, 38, 255}},
	} {
		if got := nudge(tc.knob, tc.value); !slices.Equal(got, tc.want) {
			t.Errorf("%s %v became %v, want %v", tc.knob.Kind, tc.value, got, tc.want)
		}
	}
}

// Replays can run out of time, so what one replay can rule out goes first.
func TestPlainNumbersAreReplayedFirstAndTimesAlone(t *testing.T) {
	var got [][]string
	for _, group := range replayOrder([]wire.Knob{{Key: "size", Unit: "px"}, {Key: "time", Unit: "s"}, {Key: "allMotion.time"}, {Key: "curve"}}) {
		var keys []string
		for _, k := range group {
			keys = append(keys, k.Key)
		}
		got = append(got, keys)
	}
	if want := [][]string{{"allMotion.time", "curve"}, {"time"}, {"size"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("replayed %v, want %v", got, want)
	}
}
