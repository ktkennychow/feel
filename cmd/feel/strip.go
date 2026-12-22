package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"net/http"
	"net/url"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

const (
	stripEdge  = 1568 // longest edge of a film strip
	stripGap   = 8
	stripLabel = 16 // height of the line with a picture's time
)

// stripLayout places n pictures shaped w by h. It picks the number of columns
// that makes the pictures largest, and never makes them larger than they are.
func stripLayout(n, w, h int) (cols, pw, ph int) {
	best := 0.0
	for c := 1; c <= n; c++ {
		rows := (n + c - 1) / c
		k := min(1,
			float64(stripEdge-(c-1)*stripGap)/float64(c*w),
			float64(stripEdge-rows*stripLabel-(rows-1)*stripGap)/float64(rows*h))
		if k > best {
			best, cols = k, c
		}
	}
	return cols, int(float64(w) * best), int(float64(h) * best)
}

// filmStrip starts a film strip of the open clip, made of n pictures from tick
// from to tick to. The query may leave any of them out. The clip is moved to
// each tick in turn and then put back. The picture is in out once the answer
// is 200. It must be called from the lab's Update.
func (l *lab) filmStrip(ctx context.Context, q url.Values, out *[]byte) (<-chan result, error) {
	c := l.clip()
	if c == nil {
		return nil, errors.New("open a clip first")
	}
	length := c.End - c.Start
	num := func(name string, def, lo, hi int) (int, error) {
		if !q.Has(name) {
			return def, nil
		}
		v, err := strconv.Atoi(q.Get(name))
		if err != nil || v < lo || v > hi {
			return 0, fmt.Errorf("%s must be a number from %d to %d", name, lo, hi)
		}
		return v, nil
	}
	n, err := num("n", 8, 2, 24)
	if err != nil {
		return nil, err
	}
	from, err := num("from", 0, 0, length)
	if err != nil {
		return nil, err
	}
	to, err := num("to", length, from, length)
	if err != nil {
		return nil, err
	}
	tick := func(i int) int { return from + int(math.Round(float64(i*(to-from))/float64(n-1))) }

	gen, run, pos := l.gen, l.run, l.seek
	if pos < 0 {
		pos = 0
		if l.active != nil {
			pos = max(0, l.active.pos-c.Start)
		}
	}
	restored := false
	restore := func() {
		if !restored && l.clip() == c {
			l.seek, l.run, restored = pos, run, true
		}
	}

	var sheet *ebiten.Image
	var cols, pw, ph, i int
	synced := l.synced()
	done := func() (int, string) {
		switch {
		case l.gen != gen:
			return http.StatusInternalServerError, "the clip was opened again while the strip was made"
		case l.seek >= 0 || !synced():
			return 0, ""
		case i == n:
			*out = picture(sheet)
			return http.StatusOK, ""
		}
		g := l.active
		g.draw()
		g.fresh = false
		size := g.img.Bounds().Size()
		if sheet == nil {
			cols, pw, ph = stripLayout(n, size.X, size.Y)
			rows := (n + cols - 1) / cols
			sheet = ebiten.NewImage(cols*(pw+stripGap)-stripGap, rows*(ph+stripLabel+stripGap)-stripGap)
			sheet.Fill(color.Gray{0x60})
		}
		x, y := i%cols*(pw+stripGap), i/cols*(ph+stripLabel+stripGap)
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		op.GeoM.Scale(float64(pw)/float64(size.X), float64(ph)/float64(size.Y))
		op.GeoM.Translate(float64(x), float64(y))
		sheet.DrawImage(g.img, op)
		// White text on black reads the same next to any game.
		sheet.SubImage(image.Rect(x, y+ph, x+pw, y+ph+stripLabel)).(*ebiten.Image).Fill(color.Black)
		ebitenutil.DebugPrintAt(sheet, fmt.Sprintf("%.2f s", float64(tick(i))/float64(l.tps())), x+4, y+ph)
		if i++; i < n {
			l.seek = tick(i)
		} else {
			restore()
		}
		return 0, ""
	}

	l.run, l.seek = false, tick(0)
	return l.wait(ctx, waiter{done: done, end: func() {
		restore()
		if sheet != nil {
			sheet.Deallocate()
		}
	}}), nil
}
