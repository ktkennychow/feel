package main

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/color"
	"maps"
	"math"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/ktkennychow/feel/internal/wire"
)

const (
	compared = 960              // width of the copy that pictures are compared on
	clear    = 16               // how much a color must move for a pixel to count
	together = 6                // values tried before the pictures are read back
	replays  = 12 * time.Second // the most spent on replays for one spot
)

// found is a value that the picture at a spot depends on.
type found struct {
	Key   string     `json:"key"`
	Value []float64  `json:"value"`
	Share float64    `json:"share"` // of the picture that it changes, from 0 to 1
	Box   [4]float64 `json:"box"`   // x, y, w, h of what it changes
	How   string     `json:"how"`   // "draw" or "replay"
	Where string     `json:"where"`
}

type pointedElement struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// pointing is what the lab knows about one spot in a picture.
type pointing struct {
	X       float64         `json:"x"`
	Y       float64         `json:"y"`
	Tick    int             `json:"tick"`
	Element *pointedElement `json:"element,omitempty"`
	Values  []found         `json:"values"`
	Done    bool            `json:"done"`
	Message string          `json:"message,omitempty"`

	on     string     // the element asked for, instead of x and y
	ring   [2]float64 // the spot in pixels of the picture, once placed
	placed bool
	mw, mh int
	masks  map[string][]bool // what each value changes, in mw by mh pixels
	glow   *ebiten.Image
	job    *job
}

// nudge changes a value enough to show in the picture.
func nudge(k wire.Knob, value []float64) []float64 {
	v := slices.Clone(value)
	switch k.Kind {
	case "color":
		for i := range 3 {
			if v[i] < 128 {
				v[i] += 90
			} else {
				v[i] -= 90
			}
		}
	case "curve":
		for i := range v {
			if v[i] < 0.5 {
				v[i] += 0.3
			} else {
				v[i] -= 0.3
			}
		}
	default:
		lo, hi := 0.0, v[0]*2
		if len(k.Limits) == 2 {
			lo, hi = k.Limits[0], k.Limits[1]
		} else if v[0] == 0 {
			hi = 8
		}
		if v[0]-lo < hi-v[0] {
			v[0] += (hi - lo) / 4
		} else {
			v[0] -= (hi - lo) / 4
		}
	}
	return fit(k, v)
}

// differ marks the pixels of two pictures that are clearly apart and are not
// noise, and counts them. noise may be nil.
func differ(a, b []byte, noise []bool) (mask []bool, n int) {
	mask = make([]bool, len(a)/4)
	for i := range mask {
		if noise != nil && noise[i] {
			continue
		}
		for c := i * 4; c < i*4+4; c++ {
			if d := int(a[c]) - int(b[c]); d > clear || -d > clear {
				mask[i] = true
				n++
				break
			}
		}
	}
	return mask, n
}

// area is a part of a picture, from one corner to the other. A spot is an area
// without a size.
type area struct{ x0, y0, x1, y1 float64 }

// measure returns the box around what a mask of width w marks, and whether it
// marks a pixel within r of the area.
func measure(mask []bool, w int, a area, r float64) (box image.Rectangle, near bool) {
	for i, on := range mask {
		if !on {
			continue
		}
		px, py := i%w, i/w
		box = box.Union(image.Rect(px, py, px+1, py+1))
		x, y := float64(px)+0.5, float64(py)+0.5
		near = near || math.Hypot(max(a.x0-x, x-a.x1, 0), max(a.y0-y, y-a.y1, 0)) <= r
	}
	return box, near
}

// search returns the job that finds the values behind the spot of p, in the
// replay that s describes, and adds them to p as it finds them.
func (l *lab) search(s subject, p *pointing) func(*job) error {
	values := s.values[0]
	return func(j *job) (err error) {
		var g *guest
		var sheet *ebiten.Image // small copies of pictures, one below the other
		defer func() {
			l.retire(&g)
			if sheet != nil {
				sheet.Deallocate()
			}
		}()
		// fresh replaces the scout with one that played these values from the start.
		fresh := func(values map[string][]float64) error {
			l.retire(&g)
			if g, err = j.scout(s.size, values); err != nil {
				return err
			}
			return j.toward(g, &s.clip, s.clip.Start+p.Tick)
		}
		// take draws the tick the scout is at into place i of the sheet.
		take := func(i int) error {
			if err := j.draw(g); err != nil {
				return err
			}
			b := g.img.Bounds()
			if sheet == nil {
				p.mw = min(compared, b.Dx())
				p.mh = b.Dy() * p.mw / b.Dx()
				sheet = ebiten.NewImage(p.mw, p.mh*(together+1))
			}
			op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendCopy}
			op.GeoM.Scale(float64(p.mw)/float64(b.Dx()), float64(p.mh)/float64(b.Dy()))
			op.GeoM.Translate(0, float64(i*p.mh))
			sheet.DrawImage(g.img, op)
			return nil
		}
		// read brings the first n pictures back. It waits for the GPU once, so it
		// costs about the same for many as for one.
		read := func(n int) (pictures [][]byte, err error) {
			// Reading waits for the GPU. After a frame it has less left to do.
			if err := j.rest(); err != nil {
				return nil, err
			}
			size := 4 * p.mw * p.mh
			pix := make([]byte, n*size)
			sheet.SubImage(image.Rect(0, 0, p.mw, n*p.mh)).(*ebiten.Image).ReadPixels(pix)
			for i := range n {
				pictures = append(pictures, pix[i*size:(i+1)*size])
			}
			return pictures, j.rest() // comparing them takes a while too
		}

		if err := fresh(values); err != nil {
			return err
		}
		began := time.Now()
		for i := range 2 {
			if err := take(i); err != nil {
				return err
			}
		}
		first, err := read(2)
		if err != nil {
			return err
		}
		base := first[0]
		noise, noisy := differ(base, first[1], nil)
		// The game reports new values a little after it reads them.
		if err := j.wait(g, func() bool { return time.Since(began) > 60*time.Millisecond }); err != nil {
			return err
		}
		if err := j.look(g); err != nil {
			return err
		}

		b := g.img.Bounds()
		k, ox, oy := g.screen.place(float64(b.Dx()), float64(b.Dy()))
		elements := g.screen.Elements
		var spot wire.Element // in the coordinates the game draws in
		margin := 2.0         // points around a spot, so that a thin line is easy to hit
		if p.on != "" {
			i := slices.IndexFunc(elements, func(e wire.Element) bool { return e.ID == p.on })
			if i < 0 {
				return badRequest{g.screen.missing(p.on)}
			}
			// All of an element is meant, and not what is next to it.
			e := elements[i]
			spot, margin = e, 0
			p.X, p.Y, p.Element = e.X+e.W/2, e.Y+e.H/2, &pointedElement{e.ID, e.Label}
		} else {
			spot.X, spot.Y = p.X, p.Y
			for _, e := range elements {
				if p.X >= e.X && p.X < e.X+e.W && p.Y >= e.Y && p.Y < e.Y+e.H {
					p.Element = &pointedElement{e.ID, e.Label}
				}
			}
		}
		p.ring, p.placed = [2]float64{ox + p.X*k, oy + p.Y*k}, true
		if noisy > len(noise)/5 {
			p.Message = "This game draws the same moment differently each time, so the lab cannot tell which value a spot uses."
			return nil
		}

		m := float64(p.mw) / float64(b.Dx()) // from pixels of the picture to the copy's
		where := area{(ox + spot.X*k) * m, (oy + spot.Y*k) * m, (ox + (spot.X+spot.W)*k) * m, (oy + (spot.Y+spot.H)*k) * m}
		current := func(k wire.Knob) []float64 {
			if v, ok := values[k.Key]; ok && len(v) == len(k.Def) {
				return v
			}
			return k.Def
		}
		with := func(k wire.Knob) map[string][]float64 {
			other := maps.Clone(values)
			other[k.Key] = nudge(k, current(k))
			return other
		}
		moves := func(picture []byte) bool {
			mask, _ := differ(base, picture, noise)
			_, near := measure(mask, p.mw, where, margin*float64(p.mw)/g.w)
			return near
		}
		record := func(knob wire.Knob, picture []byte, how string) {
			mask, n := differ(base, picture, noise)
			if n == 0 {
				return
			}
			p.masks[knob.Key] = mask
			box, near := measure(mask, p.mw, where, margin*float64(p.mw)/g.w)
			if !near {
				return
			}
			game := func(v int, off float64) float64 { return math.Round((float64(v)/m-off)/k*10) / 10 }
			x, y := game(box.Min.X, ox), game(box.Min.Y, oy)
			p.Values = append(p.Values, found{
				Key: knob.Key, Value: current(knob), Share: math.Round(float64(n)/float64(len(mask))*1e4) / 1e4,
				Box: [4]float64{x, y, game(box.Max.X, ox) - x, game(box.Max.Y, oy) - y}, How: how, Where: rel(knob.Where),
			})
			// The smallest area says the most about the spot.
			slices.SortStableFunc(p.Values, func(a, b found) int { return cmp.Compare(a.Share, b.Share) })
		}
		try := func(i int, values map[string][]float64) error {
			g.tell(wire.FromLab{Set: values})
			if err := j.look(g); err != nil {
				return err
			}
			return take(i)
		}

		// Colors are the quick and likely answers, so they come first.
		knobs := slices.Clone(g.knobs)
		slices.SortStableFunc(knobs, func(a, b wire.Knob) int { return cmp.Compare(a.Kind, b.Kind) })
		for i, alone := 0, 0; i < len(knobs); {
			n := min(together, len(knobs)-i)
			if i < alone {
				n = 1
			}
			for t, knob := range knobs[i : i+n] {
				if err := try(t, with(knob)); err != nil {
					return err
				}
			}
			if err := try(n, values); err != nil {
				return err
			}
			pictures, err := read(n + 1)
			if err != nil {
				return err
			}
			// A value may leave a trace in the game, such as a movement that
			// ended. The pictures after it cannot be trusted.
			_, trace := differ(base, pictures[n], noise)
			if trace == 0 || n == 1 {
				for t, knob := range knobs[i : i+n] {
					record(knob, pictures[t], "draw")
				}
				i += n
			} else {
				alone = i + n // find the one that did it
			}
			if trace > 0 {
				if err := fresh(values); err != nil {
					return err
				}
			}
		}

		// Some values are only read in Update, so only a whole replay shows them.
		later := slices.DeleteFunc(slices.Clone(knobs), func(k wire.Knob) bool { return k.Kind == "color" || p.masks[k.Key] != nil })
		start := time.Now()
		left := 0 // values there was no time for
		// replay tries values together, and splits them only when they move the
		// spot. Most sounds are cleared in one replay that way.
		var replay func(knobs []wire.Knob) error
		replay = func(knobs []wire.Knob) error {
			if len(knobs) == 0 {
				return nil
			}
			if time.Since(start) > replays {
				left += len(knobs)
				return nil
			}
			other := maps.Clone(values)
			for _, k := range knobs {
				other[k.Key] = nudge(k, current(k))
			}
			if err := fresh(other); err != nil {
				return err
			}
			if err := take(0); err != nil {
				return err
			}
			pictures, err := read(1)
			if err != nil {
				return err
			}
			if len(knobs) == 1 {
				record(knobs[0], pictures[0], "replay")
				return nil
			}
			if !moves(pictures[0]) {
				return nil
			}
			half := len(knobs) / 2
			if err := replay(knobs[:half]); err != nil {
				return err
			}
			return replay(knobs[half:])
		}
		for _, group := range replayOrder(later) {
			if err := replay(group); err != nil {
				return err
			}
		}
		if left > 0 {
			p.Message = fmt.Sprintf("It ran out of time before it could check %d values that may matter only in movement.", left)
		}
		return nil
	}
}

// replayOrder groups the values that only a replay can check, in the order to
// try them. Curves and plain numbers go first and together, so that one replay
// rules them all out when none matters. A time or a size gets a replay of its
// own: allMotion.time stretches every time, and the two changed together
// nearly cancel out.
func replayOrder(knobs []wire.Knob) [][]wire.Knob {
	var plain, times, sizes []wire.Knob
	for _, k := range knobs {
		switch k.Unit {
		case "":
			plain = append(plain, k)
		case "s":
			times = append(times, k)
		default:
			sizes = append(sizes, k)
		}
	}
	groups := [][]wire.Knob{plain}
	for _, k := range append(times, sizes...) {
		groups = append(groups, []wire.Knob{k})
	}
	return groups
}

// at reads the query of a question about a spot and returns the job that
// answers it into p. It must be called from the lab's Update.
func (l *lab) at(q url.Values, p *pointing) (func(*job) error, error) {
	s, err := l.subject(q)
	if err != nil {
		return nil, err
	}
	if len(s.values) != 1 {
		return nil, errors.New("ask about one version at a time")
	}
	length, now := s.clip.End-s.clip.Start, 0
	if s.n == l.cur && l.active != nil {
		now = min(max(l.active.pos-s.clip.Start, 0), length)
	}
	if p.Tick, err = intParam(q, "tick", now, 0, length); err != nil {
		return nil, err
	}
	if p.on = q.Get("element"); p.on == "" {
		var err2 error
		p.X, err = strconv.ParseFloat(q.Get("x"), 64)
		p.Y, err2 = strconv.ParseFloat(q.Get("y"), 64)
		if err != nil || err2 != nil {
			return nil, errors.New("say where: x and y, or element")
		}
	}
	p.Values, p.masks = []found{}, map[string][]bool{}
	return l.search(s, p), nil
}

// pointAt pauses the open clip and looks for the values behind a spot of it,
// in place of any spot before. The spot is on, or else the element id.
func (l *lab) pointAt(by string, on []float64, id string) {
	l.unpoint()
	c := l.clip()
	tick := l.seek
	if tick < 0 {
		tick = min(max(l.active.pos-c.Start, 0), c.End-c.Start)
	}
	l.pause()
	p := &pointing{Tick: tick, on: id, Values: []found{}, masks: map[string][]bool{}}
	if on != nil {
		p.X, p.Y, p.on = on[0], on[1], ""
		if s := l.active.screen; s.W > 0 {
			b := l.active.img.Bounds()
			k, ox, oy := s.place(float64(b.Dx()), float64(b.Dy()))
			p.ring, p.placed = [2]float64{ox + p.X*k, oy + p.Y*k}, true
		}
	}
	s := subject{clip: *c, n: l.cur, size: sizes[l.size], values: []map[string][]float64{l.numbers(l.showing)}}
	p.job = l.start(l.ctx, l.search(s, p), func(err error) {
		if l.point != p {
			return
		}
		p.Done = true
		if err != nil {
			p.Message = err.Error()
			return
		}
		keys := []string{}
		for _, f := range p.Values {
			keys = append(keys, f.Key)
		}
		e := entry{By: by, Do: "point", Clip: s.clip.Name, Tick: &p.Tick, On: []float64{p.X, p.Y}, Keys: keys}
		if p.Element != nil {
			e.Element = p.Element.ID
		}
		l.logged(e)
	})
	l.point = p
	// The person does not wait behind a job that is already running.
	l.jobs = slices.Insert(l.jobs, 0, p.job)
}

func (l *lab) unpoint() {
	if p := l.point; p != nil {
		p.job.cancel()
		if p.glow != nil {
			p.glow.Deallocate()
		}
		l.point = nil
	}
}

// glow tints what the value key changes, as the last spot's search saw it.
func (l *lab) glow(key string) error {
	p := l.point
	if key != "" && (p == nil || p.masks[key] == nil) {
		return fmt.Errorf("no pixels are known for %q: point at something that uses it first", key)
	}
	if p == nil {
		return nil
	}
	if p.glow != nil {
		p.glow.Deallocate()
		p.glow = nil
	}
	if key == "" {
		return nil
	}
	pix := make([]byte, 4*p.mw*p.mh)
	for i, on := range p.masks[key] {
		if on {
			copy(pix[i*4:], []byte{115, 30, 90, 115})
		}
	}
	p.glow = ebiten.NewImage(p.mw, p.mh)
	p.glow.WritePixels(pix)
	return nil
}

// mark draws what only the lab's window shows: the glow and the spot.
func (l *lab) mark(screen *ebiten.Image) {
	p := l.point
	if p == nil {
		return
	}
	k, ox, oy := l.view(screen.Bounds().Dx(), screen.Bounds().Dy())
	if p.glow != nil {
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		s := float64(l.active.img.Bounds().Dx()) / float64(p.mw)
		op.GeoM.Scale(s*k, s*k)
		op.GeoM.Translate(ox, oy)
		screen.DrawImage(p.glow, op)
	}
	if p.placed {
		x, y, s := float32(ox+p.ring[0]*k), float32(oy+p.ring[1]*k), float32(ebiten.Monitor().DeviceScaleFactor())
		vector.StrokeCircle(screen, x, y, 9*s, 4*s, color.RGBA{0, 0, 0, 120}, true)
		vector.StrokeCircle(screen, x, y, 9*s, 2*s, color.White, true)
	}
}
