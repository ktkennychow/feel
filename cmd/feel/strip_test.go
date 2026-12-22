package main

import "testing"

func TestStripFitsAndFillsTheSheet(t *testing.T) {
	for _, tc := range []struct{ n, w, h, cols int }{
		{8, 2560, 1440, 2},
		{8, 804, 1748, 4},
		{2, 1000, 1000, 2},
	} {
		cols, pw, ph := stripLayout(tc.n, tc.w, tc.h)
		rows := (tc.n + cols - 1) / cols
		w, h := cols*(pw+stripGap)-stripGap, rows*(ph+stripLabel+stripGap)-stripGap
		if cols != tc.cols || w > stripEdge || h > stripEdge || pw > tc.w {
			t.Errorf("%d pictures of %dx%d: %d columns of %dx%d in %dx%d, want %d columns", tc.n, tc.w, tc.h, cols, pw, ph, w, h, tc.cols)
		}
	}
}
