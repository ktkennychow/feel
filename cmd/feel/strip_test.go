package main

import (
	"image"
	"testing"

	"github.com/ktkennychow/feel/internal/wire"
)

func TestStripFitsAndFillsTheSheet(t *testing.T) {
	for _, tc := range []struct{ n, versions, w, h, cols int }{
		{8, 1, 2560, 1440, 2},
		{8, 1, 804, 1748, 4},
		{2, 1, 1000, 1000, 2},
		{8, 3, 2560, 1440, 8},
		{1, 1, 100, 100, 1},
	} {
		cols, pw, ph := stripLayout(tc.n, tc.versions, tc.w, tc.h)
		rows := max(tc.versions, (tc.n+cols-1)/cols)
		w, h := cols*(pw+stripGap)-stripGap, rows*(ph+stripLabel+stripGap)-stripGap
		if cols != tc.cols || w > stripEdge || h > stripEdge || pw > tc.w {
			t.Errorf("%d pictures of %dx%d: %d columns of %dx%d in %dx%d, want %d columns", tc.n, tc.w, tc.h, cols, pw, ph, w, h, tc.cols)
		}
	}
}

func TestCropIsInTheGamesCoordinates(t *testing.T) {
	s := screen{W: 100, H: 100, Elements: []wire.Element{{ID: "a", X: 40, Y: 40, W: 8, H: 8}}}
	for what, want := range map[string]image.Rectangle{
		"10,10,20,30": image.Rect(120, 20, 160, 80), // the game is in the middle of a wider picture
		"a":           image.Rect(176, 76, 200, 100),
		"90,90,50,50": image.Rect(280, 180, 380, 200),
	} {
		if got, err := cropRect(s, 400, 200, what); got != want || err != nil {
			t.Errorf("%s is %v, %v, want %v", what, got, err, want)
		}
	}
	if _, err := cropRect(s, 400, 200, "500,0,1,1"); err == nil {
		t.Error("a crop outside the picture was accepted")
	}
}
