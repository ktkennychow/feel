package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/exp/vmhost"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/ktkennychow/feel/internal/values"
)

// size is a screen the lab can imitate, in the points a game sees.
type size struct {
	Name  string     `json:"name"`
	W     int        `json:"w"`
	H     int        `json:"h"`
	Touch bool       `json:"touch"`
	Edges [4]float64 `json:"-"` // safe area: top, bottom, left, right
}

var sizes = []size{
	{Name: "Desktop", W: 1280, H: 720},
	{Name: "iPhone upright", W: 402, H: 874, Touch: true, Edges: [4]float64{62, 34, 0, 0}},
	{Name: "iPhone sideways", W: 874, H: 402, Touch: true, Edges: [4]float64{0, 21, 62, 62}},
	{Name: "iPad upright", W: 768, H: 1024, Touch: true, Edges: [4]float64{0, 20, 0, 0}},
	{Name: "iPad sideways", W: 1024, H: 768, Touch: true, Edges: [4]float64{0, 20, 0, 0}},
}

// moment is something that happened while playing, which can become a clip.
type moment struct {
	Name string `json:"name"`
	Tick int    `json:"tick"`
}

const (
	playing = -1 // lab.cur while the person plays the game

	// Games may change state while drawing, so these last ticks before a clip
	// are drawn too, or what the clip starts with could differ from play.
	drawnBefore = 30

	rest = 20 // ticks to wait on the last picture before the clip repeats
)

type lab struct {
	pkg, dir, bin        string
	valuesPath, clipPath string

	actx    *audio.Context
	cmds    chan func()
	spawned chan started

	// Tuned values, by key. before holds those of the last commit.
	knobs      []knob
	tuned      map[string]values.Value
	before     map[string]values.Value
	showBefore bool
	onDisk     string
	dirtyAt    time.Time
	checkedAt  time.Time

	clips   []*clip
	cur     int // index in clips, or playing
	size    int
	run     bool
	speed   float64
	message string
	closing bool

	active, warm *guest
	gen          int
	spawning     bool
	acc          float64
	waited       int
	seek         int // tick to jump to, or -1

	rec     []event
	typed   []event // presses asked for by the page, still to happen
	cursorX float64
	cursorY float64
	moments []moment
	marks   []moment
	missing string
	ticks   int            // ticks watched since the clip was opened
	used    map[string]int // in how many of them each value was used
	pace    pace

	shot chan []byte
	want bool
}

type started struct {
	g   *guest
	gen int
	err error
}

// pace counts pictures that came late, to notice when the lab itself stutters.
type pace struct {
	Frames int     `json:"frames"`
	Late   int     `json:"late"`
	Worst  float64 `json:"worst_ms"`
	last   time.Time
}

func (p *pace) mark() {
	now := time.Now()
	if gap := now.Sub(p.last); !p.last.IsZero() {
		p.Frames++
		if gap > 25*time.Millisecond {
			p.Late++
		}
		p.Worst = max(p.Worst, math.Round(gap.Seconds()*1e4)/10)
	}
	p.last = now
}

func (l *lab) clip() *clip {
	if l.cur == playing {
		return nil
	}
	return l.clips[l.cur]
}

// open starts the clip with index i, or a new game to play.
func (l *lab) open(i int) {
	l.cur, l.gen, l.seek, l.waited, l.acc = i, l.gen+1, -1, 0, 0
	l.rec, l.typed, l.moments, l.marks, l.missing = nil, nil, nil, nil, ""
	l.run, l.ticks, l.used, l.pace = true, 0, map[string]int{}, pace{}
	l.retire(&l.active)
	l.retire(&l.warm)
	l.spawning = false
	l.fitWindow()
}

func (l *lab) fitWindow() {
	s := sizes[l.size]
	_, mh := ebiten.Monitor().Size()
	k := 1.0
	if mh > 0 {
		k = min(1, float64(mh)*0.86/float64(s.H))
	}
	ebiten.SetWindowSize(int(float64(s.W)*k), int(float64(s.H)*k))
}

func (l *lab) retire(g **guest) {
	if *g == nil {
		return
	}
	(*g).stop()
	if (*g).img != nil {
		(*g).img.Deallocate()
	}
	*g = nil
}

func (l *lab) numbers() map[string][]float64 {
	from := l.tuned
	if l.showBefore {
		from = l.before
	}
	m := make(map[string][]float64, len(from))
	for k, v := range from {
		m[k] = v.Nums
	}
	return m
}

func (l *lab) push() {
	for _, g := range []*guest{l.active, l.warm} {
		if g != nil {
			g.tell(map[string]any{"set": l.numbers()})
		}
	}
}

// hire starts the game for the next replay, so that a loop never has to wait.
func (l *lab) hire() {
	if l.warm != nil || l.spawning || (l.active != nil && l.cur == playing) {
		return
	}
	l.spawning = true
	gen, bin, dir := l.gen, l.bin, l.dir
	first := map[string]any{"set": l.numbers(), "looping": l.cur != playing, "edges": sizes[l.size].Edges}
	go func() {
		g, err := startGuest(bin, dir, first)
		if err != nil {
			time.Sleep(time.Second)
		}
		l.spawned <- started{g, gen, err}
	}()
}

func (l *lab) welcome() {
	select {
	case s := <-l.spawned:
		if s.gen != l.gen {
			if s.g != nil {
				s.g.stop()
			}
			return
		}
		l.spawning = false
		if s.err != nil {
			l.message = s.err.Error()
			return
		}
		g, sz, k := s.g, sizes[l.size], ebiten.Monitor().DeviceScaleFactor()
		g.w, g.h, g.touch = float64(sz.W), float64(sz.H), sz.Touch
		g.img = ebiten.NewImage(int(g.w*k), int(g.h*k))
		if err := g.sess.SetOutsideScreen(g.img); err != nil {
			l.message = err.Error()
		}
		// Values may have changed while the game was starting.
		g.tell(map[string]any{"set": l.numbers()})
		l.warm = g
	default:
	}
}

func (l *lab) hear(g *guest) {
	for _, m := range g.receive() {
		for _, k := range m.Knobs {
			if !slices.ContainsFunc(l.knobs, func(o knob) bool { return o.Key == k.Key }) {
				l.knobs = append(l.knobs, k)
			}
		}
		if m.Split > 0 {
			g.split = m.Split
		}
		g.clock = g.clock || m.Clock
		if m.Screen != nil {
			g.screen, g.looking, g.looked = *m.Screen, false, true
		}
		if g != l.active {
			continue
		}
		l.ticks += m.Ticks
		for k, n := range m.Used {
			l.used[k] += n
		}
		for _, a := range m.Actions {
			if l.cur == playing {
				l.happened(a.Name, a.Tick)
			} else if at := a.Tick - l.clip().Start; !g.slowed && at >= 0 && !slices.Contains(l.marks, moment{a.Name, at}) {
				l.marks = append(l.marks, moment{a.Name, at})
			}
		}
	}
}

func (l *lab) happened(name string, tick int) {
	l.moments = append(l.moments, moment{name, tick})
	l.moments = l.moments[max(0, len(l.moments)-12):]
}

func (l *lab) miss(id string) { l.missing = id }

// ready moves the waiting game toward the clip's first tick. It never blocks
// for long, so the replay on screen keeps its pace.
func (l *lab) ready() bool {
	g := l.warm
	if g == nil {
		return false
	}
	c := l.clip()
	if c == nil {
		return true
	}
	for until := time.Now().Add(2 * time.Millisecond); ; {
		l.hear(g)
		wait := false
		switch {
		case g.drawing:
			wait = !g.sess.CompositeFrame()
			g.drawing = wait
		case g.pos >= c.Start:
			if g.sess.PendingTicks() == 0 {
				return true
			}
			wait = true
		case g.sess.PendingTicks() > 60:
			wait = true
		case g.next < len(c.Events) && c.Events[g.next].Tick <= g.pos && c.Events[g.next].On != "" && !g.looked && g.drawn != g.pos:
			// Elements may be reported from Draw, so draw before looking.
			g.sess.AdvanceFrame()
			g.drawing, g.drawn = true, g.pos
		case !g.feed(c.Events, l.miss):
			wait = true
		default:
			g.tick()
			if c.Start-g.pos < drawnBefore {
				g.sess.AdvanceFrame()
				g.drawing, g.drawn = true, g.pos
			}
		}
		if wait {
			if time.Now().After(until) {
				return false
			}
			time.Sleep(100 * time.Microsecond)
		}
	}
}

func (l *lab) swap() {
	l.retire(&l.active)
	l.active, l.warm = l.warm, nil
	// Sounds from before the clip should not play in it.
	l.active.sess.AdvanceTicks(0)
	l.active.streams = nil
	l.active.tell(map[string]any{"watch": true})
	l.waited, l.acc = 0, 0
}

// cut asks the game to cut ticks into n parts for slow motion. It reports
// false until the game has agreed, so that no tick has the wrong length.
func (g *guest) cut(n int) bool {
	if g.sub == 0 && g.asked != n {
		g.asked = n
		g.tell(map[string]any{"split": n})
	}
	return g.split == g.asked
}

// play runs one tick of the clip and draws it. It reports false when the game
// is not ready for it yet.
func (l *lab) play(c *clip) bool {
	g := l.active
	for until := time.Now().Add(8 * time.Millisecond); !g.feed(c.Events, l.miss); l.hear(g) {
		if time.Now().After(until) {
			return false
		}
		time.Sleep(50 * time.Microsecond)
	}
	g.tick()
	g.draw()
	return true
}

func (l *lab) Update() error {
	for len(l.cmds) > 0 {
		(<-l.cmds)()
	}
	if l.closing {
		l.retire(&l.active)
		l.retire(&l.warm)
		return ebiten.Termination
	}
	l.sync()
	l.hire()
	l.welcome()
	if l.warm != nil && l.warm.sess.Err() != nil {
		l.message = "The game stopped: " + l.warm.sess.Err().Error()
		l.retire(&l.warm)
	}
	ready := l.ready()
	if l.active == nil {
		if !ready {
			return nil
		}
		l.swap()
		ready = false
	}
	g := l.active
	l.hear(g)
	if err := g.sess.Err(); err != nil {
		l.message = "The game stopped: " + err.Error()
		if errors.Is(err, ebiten.Termination) {
			l.message = "The game closed itself"
		}
		l.open(l.cur)
		return nil
	}

	c := l.clip()
	silent := !l.run
	switch {
	case c == nil:
		silent = false
		l.record()
		g.tick()
		g.draw()
		g.look()
		l.pace.mark()
	case l.seek >= 0:
		silent = true
		target := c.Start + l.seek
		if target < g.pos || (target == g.pos && g.sub > 0) {
			if !ready {
				break
			}
			l.swap()
			g = l.active
		}
		for g.pos < target && g.cut(1) && l.play(c) {
		}
		if g.pos == target && g.sub == 0 {
			l.seek = -1
		}
	case l.run && g.pos >= c.End:
		if l.waited++; l.waited > rest && ready {
			l.swap()
		}
		l.pace.mark()
	case l.run:
		n, step := 1, l.speed*float64(l.tps())/float64(ebiten.DefaultTPS)
		if l.speed < 1 && g.clock {
			n = int(math.Round(1 / l.speed))
			step *= float64(n)
		}
		if g.cut(n) {
			for l.acc += step; l.acc >= 1 && g.pos < c.End; l.acc-- {
				if !l.play(c) {
					break
				}
			}
		}
		l.pace.mark()
	}
	l.sound(silent)
	g.sess.AdvanceFrame()
	return nil
}

func (l *lab) tps() int {
	if l.active != nil && l.active.sess.RequestedTPS() > 0 {
		return l.active.sess.RequestedTPS()
	}
	return ebiten.DefaultTPS
}

// view returns how the game's picture sits in the lab's window.
func (l *lab) view(sw, sh int) (k, ox, oy float64) {
	b := l.active.img.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	k = min(float64(sw)/w, float64(sh)/h)
	return k, (float64(sw) - w*k) / 2, (float64(sh) - h*k) / 2
}

// record passes the person's input to the game and keeps it for replays.
func (l *lab) record() {
	g := l.active
	add := func(e event, x, y float64) {
		e.Tick = g.pos
		g.send(e, x, y)
		l.rec = append(l.rec, e)
	}
	cx, cy := ebiten.CursorPosition()
	k, ox, oy := l.view(ebiten.ScreenSize())
	k *= ebiten.Monitor().DeviceScaleFactor()
	x, y := (float64(cx)-ox)/k, (float64(cy)-oy)/k
	for len(l.typed) > 0 && l.typed[0].Tick <= g.pos {
		e := l.typed[0]
		l.typed = l.typed[1:]
		ex, ey, ok := g.screen.find(e, g.w, g.h)
		if e.Kind == "move" && !ok {
			l.message = fmt.Sprintf("%q is not on this screen", e.On)
			l.typed = nil
			break
		}
		if e.Kind == "down" {
			l.happened(g.screen.label(e.On), g.pos)
			e.On = ""
		}
		add(e, ex, ey)
	}
	if x != l.cursorX || y != l.cursorY {
		l.cursorX, l.cursorY = x, y
		// While something is dragged it follows the pointer, so its own
		// position says nothing about where the pointer goes.
		e := event{Kind: "move", X: x / g.w, Y: y / g.h}
		if !g.held {
			e = g.screen.locate(x, y, g.w, g.h)
		}
		add(e, x, y)
	}
	for b := ebiten.MouseButton(0); b <= ebiten.MouseButtonMax; b++ {
		if inpututil.IsMouseButtonJustPressed(b) {
			name := "Press"
			if on := g.screen.locate(x, y, g.w, g.h).On; on != "" {
				name = g.screen.label(on)
			}
			l.happened(name, g.pos)
			add(event{Kind: "down", Button: b}, 0, 0)
		}
		if inpututil.IsMouseButtonJustReleased(b) {
			add(event{Kind: "up", Button: b}, 0, 0)
		}
	}
	if wx, wy := ebiten.Wheel(); wx != 0 || wy != 0 {
		add(event{Kind: "wheel", X: wx, Y: wy}, 0, 0)
	}
	for _, key := range inpututil.AppendJustPressedKeys(nil) {
		l.happened("Key "+key.String(), g.pos)
		add(event{Kind: "key", Code: int(key)}, 0, 0)
	}
	for _, key := range inpututil.AppendJustReleasedKeys(nil) {
		add(event{Kind: "keyup", Code: int(key)}, 0, 0)
	}
	for _, r := range ebiten.AppendInputChars(nil) {
		add(event{Kind: "rune", Code: int(r)}, 0, 0)
	}
}

// sound plays what the game plays.
func (l *lab) sound(silent bool) {
	g := l.active
	g.streams = slices.DeleteFunc(g.streams, (*vmhost.GuestAudioStream).IsClosed)
	for s, p := range g.players {
		if s.IsClosed() || !p.IsPlaying() {
			_ = p.Close()
			delete(g.players, s)
			continue
		}
		p.SetVolume(min(1, s.Volume()))
	}
	for _, s := range g.streams {
		if silent || g.players[s] != nil || !s.IsPlaying() {
			continue
		}
		if l.actx == nil {
			// The first sound decides the rate, since a program can have only one.
			l.actx = audio.NewContext(g.sess.AudioSampleRate())
		}
		if g.sess.AudioSampleRate() != l.actx.SampleRate() {
			continue
		}
		p, err := l.actx.NewPlayerF32(s)
		if err != nil {
			l.message = err.Error()
			continue
		}
		p.SetBufferSize(time.Second / 20)
		p.SetVolume(min(1, s.Volume()))
		p.Play()
		g.players[s] = p
	}
}

func (l *lab) Draw(screen *ebiten.Image) {
	if l.active == nil {
		return
	}
	l.active.sess.CompositeFrame()
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	k, ox, oy := l.view(screen.Bounds().Dx(), screen.Bounds().Dy())
	op.GeoM.Scale(k, k)
	op.GeoM.Translate(ox, oy)
	screen.DrawImage(l.active.img, op)
	if l.want {
		l.want = false
		l.shot <- picture(l.active.img)
	}
}

func (l *lab) Layout(w, h int) (int, int) {
	s := ebiten.Monitor().DeviceScaleFactor()
	return int(float64(w) * s), int(float64(h) * s)
}

// sync keeps feel.json and the lab the same, in both directions.
func (l *lab) sync() {
	now := time.Now()
	if !l.dirtyAt.IsZero() {
		if now.Sub(l.dirtyAt) < 300*time.Millisecond {
			return
		}
		l.dirtyAt = time.Time{}
		b := values.Format(l.tuned)
		if err := os.WriteFile(l.valuesPath, b, 0o644); err != nil {
			l.message = err.Error()
			return
		}
		l.onDisk = string(b)
		return
	}
	if now.Sub(l.checkedAt) < time.Second {
		return
	}
	l.checkedAt = now
	b, err := os.ReadFile(l.valuesPath)
	if err != nil || string(b) == l.onDisk {
		return
	}
	l.onDisk = string(b)
	tuned, err := values.Parse(b)
	if err != nil {
		l.message = err.Error()
		return
	}
	l.tuned = tuned
	l.push()
}

func (l *lab) saveClips() {
	if err := os.WriteFile(l.clipPath, formatClips(l.clips), 0o644); err != nil {
		l.message = err.Error()
	}
}

// keep turns part of what was just played into a clip and opens it.
func (l *lab) keep(name string, start, end int) {
	if l.cur != playing || l.active == nil {
		return
	}
	l.clips = append(l.clips, newClip(uniqueName(l.clips, name), sizes[l.size].Name, l.rec, start, end))
	l.saveClips()
	l.open(len(l.clips) - 1)
}

// press presses an element of the game as if the person had.
func (l *lab) press(id string) {
	at := l.active.pos + 1
	if n := len(l.typed); n > 0 {
		at = l.typed[n-1].Tick + 4
	}
	l.typed = append(l.typed,
		event{Tick: at, Kind: "move", On: id, X: 0.5, Y: 0.5},
		event{Tick: at + 1, Kind: "down", On: id},
		event{Tick: at + 5, Kind: "up"})
}

func (l *lab) knob(key string) (knob, error) {
	for _, k := range l.knobs {
		if k.Key == key {
			return k, nil
		}
	}
	return knob{}, fmt.Errorf("no value is called %q", key)
}
