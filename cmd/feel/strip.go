package main

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"

	"github.com/ktkennychow/feel/internal/wire"
)

const (
	stripEdge  = 1568 // longest edge of a film strip
	stripGap   = 8
	stripLabel = 16 // height of the line with a picture's time
)

// stripLayout places n pictures shaped w by h for each of rows versions. With
// one version it picks the number of columns that makes the pictures largest.
// It never makes them larger than they are.
func stripLayout(n, rows, w, h int) (cols, pw, ph int) {
	first := 1
	if rows > 1 {
		first = n
	}
	best := 0.0
	for c := first; c <= n; c++ {
		r := rows
		if rows == 1 {
			r = (n + c - 1) / c
		}
		k := min(1,
			float64(stripEdge-(c-1)*stripGap)/float64(c*w),
			float64(stripEdge-r*stripLabel-(r-1)*stripGap)/float64(r*h))
		if k > best {
			best, cols = k, c
		}
	}
	return cols, int(float64(w) * best), int(float64(h) * best)
}

// cropRect returns the part of a picture of iw by ih pixels that what names:
// "x,y,w,h" as the game draws, or an element with a margin around it.
func cropRect(s screen, iw, ih int, what string) (image.Rectangle, error) {
	var r [4]float64
	if parts := strings.Split(what, ","); len(parts) == 4 {
		for i, p := range parts {
			v, err := strconv.ParseFloat(p, 64)
			if err != nil {
				return image.Rectangle{}, errors.New("crop is x,y,w,h or the id of an element")
			}
			r[i] = v
		}
	} else if i := slices.IndexFunc(s.Elements, func(e wire.Element) bool { return e.ID == what }); i >= 0 {
		e := s.Elements[i]
		r = [4]float64{e.X - e.W/4, e.Y - e.H/4, e.W * 1.5, e.H * 1.5}
	} else {
		return image.Rectangle{}, notOnScreen(what)
	}
	k, ox, oy := s.place(float64(iw), float64(ih))
	at := func(v, off float64) int { return int(math.Round(off + v*k)) }
	out := image.Rect(at(r[0], ox), at(r[1], oy), at(r[0]+r[2], ox), at(r[1]+r[3], oy)).Intersect(image.Rect(0, 0, iw, ih))
	if r[2] <= 0 || r[3] <= 0 || out.Empty() {
		return out, errors.New("the crop is outside the picture")
	}
	return out, nil
}

// intParam reads a number from a query, from lo to hi.
func intParam(q url.Values, name string, def, lo, hi int) (int, error) {
	if !q.Has(name) {
		return def, nil
	}
	v, err := strconv.Atoi(q.Get(name))
	if err != nil || v < lo || v > hi {
		return 0, fmt.Errorf("%s must be a number from %d to %d", name, lo, hi)
	}
	return v, nil
}

// subject is the replay that a picture or a question is about.
type subject struct {
	clip   clip
	n      int // index of the clip
	size   size
	names  []string // of the versions
	values []map[string][]float64
}

// subject reads clip, size and version from a query. What it leaves out is as
// on screen. It must be called from the lab's Update.
func (l *lab) subject(q url.Values) (s subject, err error) {
	if !q.Has("clip") && l.cur == playing {
		return s, errors.New("open a clip first, or say which with clip")
	}
	if s.n, err = intParam(q, "clip", l.cur, 0, len(l.clips)-1); err != nil {
		return s, err
	}
	i, err := intParam(q, "size", l.size, 0, len(sizes)-1)
	if err != nil {
		return s, err
	}
	s.clip, s.size = *l.clips[s.n], sizes[i]
	for _, id := range strings.Split(cmp.Or(q.Get("version"), l.showing, "yours"), ",") {
		name := id
		if v := l.version(id); v != nil {
			name = v.ID + ": " + v.Name
		} else if id != "yours" && id != "before" {
			return s, fmt.Errorf(`there is no version %q: use "yours", "before" or the id of a version`, id)
		}
		s.names, s.values = append(s.names, name), append(s.values, l.numbers(id))
	}
	return s, nil
}

// filmStrip reads the query of a film strip and returns the job that draws it
// into out. It must be called from the lab's Update.
func (l *lab) filmStrip(q url.Values, out **image.RGBA) (func(*job) error, error) {
	s, err := l.subject(q)
	if err != nil {
		return nil, err
	}
	rows, columns := len(s.values), 24
	if rows > 1 {
		columns = 8
	}
	if rows > 6 {
		return nil, errors.New("a strip shows at most 6 versions")
	}
	length, tps := s.clip.End-s.clip.Start, l.tps()
	n, err := intParam(q, "n", 8, 1, columns)
	if err != nil {
		return nil, err
	}
	from, err := intParam(q, "from", 0, 0, length)
	if err != nil {
		return nil, err
	}
	to, err := intParam(q, "to", length, from, length)
	if err != nil {
		return nil, err
	}
	what := q.Get("crop")

	return func(j *job) error {
		var sheet *ebiten.Image
		defer func() {
			if sheet != nil {
				sheet.Deallocate()
			}
		}()
		var part image.Rectangle
		var cols, pw, ph int
		row := func(r int) error {
			g, err := j.scout(s.size, s.values[r])
			if err != nil {
				return err
			}
			defer j.l.retire(&g)
			for i := range n {
				tick := from + int(math.Round(float64(i*(to-from))/float64(max(1, n-1))))
				if err := j.toward(g, &s.clip, s.clip.Start+tick); err != nil {
					return err
				}
				if sheet == nil {
					part = g.img.Bounds()
					if what != "" {
						if err := j.look(g); err != nil {
							return err
						}
						if part, err = cropRect(g.screen, part.Dx(), part.Dy(), what); err != nil {
							return badRequest{err}
						}
					}
					cols, pw, ph = stripLayout(n, rows, part.Dx(), part.Dy())
					lines := max(rows, (n+cols-1)/cols)
					sheet = ebiten.NewImage(cols*(pw+stripGap)-stripGap, lines*(ph+stripLabel+stripGap)-stripGap)
					sheet.Fill(color.Gray{0x60})
				}
				x, y := i%cols*(pw+stripGap), (r+i/cols)*(ph+stripLabel+stripGap)
				op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
				op.GeoM.Scale(float64(pw)/float64(part.Dx()), float64(ph)/float64(part.Dy()))
				op.GeoM.Translate(float64(x), float64(y))
				sheet.DrawImage(g.img.SubImage(part).(*ebiten.Image), op)
				// White text on black reads the same next to any game.
				line := sheet.SubImage(image.Rect(x, y+ph, x+pw, y+ph+stripLabel)).(*ebiten.Image)
				line.Fill(color.Black)
				label := fmt.Sprintf("%.2f s", float64(tick)/float64(tps))
				if rows > 1 && i == 0 {
					label += "  " + s.names[r]
				}
				ebitenutil.DebugPrintAt(line, label, x+4, y+ph)
			}
			return nil
		}
		for r := range rows {
			if err := row(r); err != nil {
				return err
			}
		}
		// Reading waits for the GPU. After a frame it has less left to do.
		if err := j.rest(); err != nil {
			return err
		}
		*out = pixels(sheet)
		return nil
	}, nil
}
